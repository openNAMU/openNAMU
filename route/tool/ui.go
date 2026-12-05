package tool

import (
	"crypto/sha256"
	"database/sql"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/flosch/pongo2/v6"
	"github.com/gin-contrib/sessions"
)

// template_parse_mutex serializes pongo2.FromString calls only: creating a
// template mutates shared pongo2.DefaultSet state (firstTemplateCreated)
// without internal synchronization, so concurrent page renders race on it.
// Template execution (Execute) stays parallel.
var template_parse_mutex sync.Mutex

// template_cache keeps parsed skin templates: parsing a 15KB skin takes about
// 300µs, while hashing it for the key takes about 10µs. The key is the content
// hash, so an edited skin is reparsed on the next render without any explicit
// invalidation. Execution stays parallel, so the template value is shared.
var template_cache_mutex sync.RWMutex
var template_cache = map[[sha256.Size]byte]*pongo2.Template{}

const template_cache_max = 16

func Get_parsed_template(template_data []byte) (*pongo2.Template, error) {
	cache_key := sha256.Sum256(template_data)

	template_cache_mutex.RLock()
	cached, exists := template_cache[cache_key]
	template_cache_mutex.RUnlock()
	if exists {
		return cached, nil
	}

	// Creating a template mutates shared pongo2 state, so parsing is serialized.
	template_parse_mutex.Lock()
	defer template_parse_mutex.Unlock()

	template_cache_mutex.RLock()
	cached, exists = template_cache[cache_key]
	template_cache_mutex.RUnlock()
	if exists {
		return cached, nil
	}

	tpl, err := pongo2.FromString(string(template_data))
	if err != nil {
		return nil, err
	}

	template_cache_mutex.Lock()
	if len(template_cache) >= template_cache_max {
		template_cache = map[[sha256.Size]byte]*pongo2.Template{}
	}
	template_cache[cache_key] = tpl
	template_cache_mutex.Unlock()

	return tpl, nil
}

func Get_skin_route(skin_name string, route string) string {
	return filepath.ToSlash(filepath.Join(skin_name, route))
}

func Get_use_skin_name(db *sql.DB, ip string) string {
	return Get_use_skin_name_session(db, ip, nil)
}

func Get_template_set(skin_name string) map[string]string {
	data, err := Read_view_file(Get_skin_route(skin_name, "set.json"))
	if err == nil {
		set_json := map[string]string{}
		if err := json.Unmarshal(data, &set_json); err != nil {
			return map[string]string{}
		}

		return set_json
	}

	return map[string]string{}
}

func Get_use_skin_name_session(db *sql.DB, ip string, session sessions.Session) string {
	skin_list := Get_skin_list("ringo", true)
	skin := skin_list[0]

	user_skin_name := ""
	if !IP_or_user(ip) {
		QueryRow_DB(
			db,
			"select data from user_set where name = \"skin\" and id = ?",
			[]any{&user_skin_name},
			ip,
		)
	} else if session != nil {
		user_skin_name, _ = session.Get("skin").(string)
	}

	if user_skin_name == "default" {
		user_skin_name = ""
	}

	if user_skin_name == "" {
		QueryRow_DB(
			db,
			"select data from other where name = \"skin\"",
			[]any{&user_skin_name},
		)
	}

	if user_skin_name == "default" {
		user_skin_name = ""
	}

	if user_skin_name != "" && Arr_in_str(skin_list, user_skin_name) {
		skin = user_skin_name
	}

	return skin
}

func Get_template(db *sql.DB, config Config, name string, data string, other []any, menu [][]any, option map[string]string) string {
	skin_name := Get_use_skin_name_session(db, config.IP, config.Session)
	data = Replace_user_info_ui(db, config, data)

	template_set := Get_template_set(skin_name)
	for k, v := range template_set {
		data = strings.ReplaceAll(data, k, v)
	}

	menu_func := func(menu [][]any) any {
		if len(menu) == 0 {
			return 0
		} else {
			return menu
		}
	}
	menu_func_result := menu_func(menu)

	if len(other) < 1 {
		other = append(other, 0)
	}

	if len(other) < 2 {
		other = append(other, 0)
	}

	for k := range other {
		switch v := other[k].(type) {
		case nil:
			other[k] = 0
		case float64:
			other[k] = int(v)
		case int64:
			other[k] = int(v)
		case int:
			other[k] = v
		case string:
			if v == "" {
				other[k] = 0
			} else {
				other[k] = v
			}
		default:
			other[k] = 0
		}
	}

	imp_1 := Get_wiki_set(db, config.IP, config.Session, config.Cookies)
	imp_2 := Get_wiki_custom(db, config.IP, config.Session, config.Cookies)
	template_cookies := config.Cookies
	cookie_data := Get_cookie_header(template_cookies)
	if _, exists := cookie_data["main_css_darkmode"]; !exists && config.Session != nil {
		if dark_mode, ok := config.Session.Get("main_css_darkmode").(string); ok && dark_mode != "" {
			template_cookies += "; main_css_darkmode=" + dark_mode
		}
	}
	imp_3 := Get_wiki_css(other, template_cookies)

	if len(imp_3) < 8 {
		imp_3 = append(imp_3, 0)
	}

	added_menu := []string{}
	switch imp_1[7].(type) {
	case []string:
		added_menu = imp_1[7].([]string)
	default:
		added_menu = []string{"", "", ""}
	}

	if len(added_menu) < 3 {
		for i := len(added_menu); i < 3; i++ {
			added_menu = append(added_menu, "")
		}
	}

	imp_1[7] = added_menu

	path := ""
	if option["path"] != "" {
		path = option["path"]
	}

	doc_length := ""
	if _, ok := option["length_doc"]; ok {
		doc_length = option["length_doc"]
	}

	if name != "" {
		if main_head, ok := imp_3[3].(string); ok {
			imp_3[3] = main_head + `<meta property="og:title" content="` + HTML_escape(name) + `">`
		}
	}

	if description, ok := imp_3[6].(string); ok && description != "" {
		if main_head, ok := imp_3[3].(string); ok {
			imp_3[3] = main_head + `<meta property="og:description" content="` + HTML_escape(description) + `">`
		}
	}

	if og_image := option["og_image"]; og_image != "" {
		if main_head, ok := imp_3[3].(string); ok {
			imp_3[3] = main_head + `<meta property="og:image" content="` + HTML_escape(og_image) + `">`
		}
	}

	if main_head, ok := imp_3[3].(string); ok {
		imp_3[3] = main_head + `<link rel="alternate" type="application/rss+xml" title="Recent changes" href="/rss/recent">`
	}

	context := pongo2.Context{
		"imp": []any{
			name,
			imp_1,
			imp_2,
			imp_3,
		},
		"data": `<div class="opennamu_main">` + data + `</div>`,
		"menu": menu_func_result,

		"title": name,

		"wiki_name":      imp_1[0],
		"license":        imp_1[1],
		"wiki_logo":      imp_1[4],
		"global_head":    imp_1[5],
		"add_menu":       imp_1[6],
		"template_var_1": added_menu[0],
		"template_var_2": added_menu[1],
		"template_var_3": added_menu[2],

		"user_login":       imp_2[2],
		"user_head":        imp_2[3],
		"user_email":       imp_2[4],
		"user_name":        imp_2[5],
		"user_is_admin":    imp_2[6],
		"user_is_ban":      imp_2[7],
		"user_alarm_count": imp_2[8],
		"user_auth":        imp_2[9],
		"user_ip":          imp_2[10],
		"user_discuss":     imp_2[11],
		"user_path":        path,
		"user_level":       imp_2[13],

		"sub_title":       imp_3[0],
		"last_edit":       imp_3[1],
		"main_head":       imp_3[3],
		"star_doc":        imp_3[4],
		"main_head_dark":  imp_3[5],
		"description_doc": imp_3[6],
		"view_count":      imp_3[7],
		"length_doc":      doc_length,
	}

	template_data, err := Read_view_file(Get_skin_route(skin_name, "index.html"))
	if err != nil {
		panic(err)
	}

	tpl, err := Get_parsed_template(template_data)
	if err != nil {
		panic(err)
	}

	out, err := tpl.Execute(context)
	if err != nil {
		panic(err)
	}

	return out
}

const redirect_marker = "<!--opennamu_redirect:"

func Get_redirect(target string) string {
	return redirect_marker + strconv.Quote(target) + "-->"
}

func Api_post_redirect(db *sql.DB, config Config, api_data map[string]any, redirect string) string {
	response, _ := api_data["response"].(string)
	if response == "require auth" {
		return Get_error_page(db, config, "auth")
	}
	if response != "ok" {
		return Get_error_page(db, config, "error")
	}
	return Get_redirect(redirect)
}

// Api_post_redirect_error는 타입이 있는 API 결과를 사용하는 View용 변환기다.
func Api_post_redirect_error(db *sql.DB, config Config, api_err *Api_error, redirect string) string {
	if api_err == nil {
		return Get_redirect(redirect)
	}
	if api_err.Status == Api_status_require_auth {
		return Get_error_page(db, config, "auth")
	}

	return Get_error_page(db, config, "error")
}

func Get_redirect_target(data string) (string, bool) {
	if !strings.HasPrefix(data, redirect_marker) {
		return "", false
	}

	data = strings.TrimPrefix(data, redirect_marker)
	end := strings.Index(data, "-->")
	if end < 0 {
		return "", false
	}

	target, err := strconv.Unquote(data[:end])
	return target, err == nil
}

func Cache_v() string {
	return ".cache_v296"
}

func Get_wiki_css(data []any, cookies string) []any {
	for len(data) < 4 {
		data = append(data, "")
	}

	data_css := ""
	data_css_dark := ""

	data_css_ver := Cache_v()

	// Cache Control
	data_css += `<meta http-equiv="Cache-Control" content="max-age=31536000">`

	// External JS
	data_css += `<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.38/dist/katex.min.js" integrity="sha384-H6s1ZrH2CKpFpqR680poRdStIRJGXty7fSkxAcIfxwl9iu6A4BOPtTk7vQ58Ovio" crossorigin="anonymous"></script>`
	data_css += `<script defer src="https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.8.0/highlight.min.js" integrity="sha512-rdhY3cbXURo13l/WU9VlaRyaIYeJ/KBakckXIvJNAQde8DgpOmE+eZf7ha4vdqVjTtwQt69bD2wH2LXob/LB7Q==" crossorigin="anonymous" referrerpolicy="no-referrer"></script>`
	data_css += `<script defer src="https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.8.0/languages/x86asm.min.js" integrity="sha512-HeAchnWb+wLjUb2njWKqEXNTDlcd1QcyOVxb+Mc9X0bWY0U5yNHiY5hTRUt/0twG8NEZn60P3jttqBvla/i2gA==" crossorigin="anonymous" referrerpolicy="no-referrer"></script>`
	data_css += `<script defer src="https://cdnjs.cloudflare.com/ajax/libs/highlightjs-line-numbers.js/2.8.0/highlightjs-line-numbers.min.js"></script>`
	data_css += `<script defer src="https://platform.twitter.com/widgets.js" charset="utf-8"></script>`
	data_css += `<script defer src="https://code.iconify.design/3/3.1.1/iconify.min.js"></script>`

	// Func JS
	data_css += `<script defer src="/views/main_css/js/func/func.js` + data_css_ver + `"></script>`
	data_css += `<script defer src="/views/main_css/js/func/shortcut.js` + data_css_ver + `"></script>`
	data_css += `<script defer src="/views/main_css/js/func/editor.js` + data_css_ver + `"></script>`

	// Main CSS
	data_css += `<link rel="stylesheet" href="/views/main_css/css/main.css` + data_css_ver + `">`

	// External CSS
	data_css += `<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/katex@0.16.38/dist/katex.min.css" integrity="sha384-/L6i+LN3dyoaK2jYG5ZLh5u13cjdsPDcFOSNJeFBFa/KgVXR5kOfTdiN3ft1uMAq" crossorigin="anonymous">`
	data_css += `<link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.8.0/styles/default.min.css" integrity="sha512-hasIneQUHlh06VNBe7f6ZcHmeRTLIaQWFd43YriJ0UND19bvYRauxthDg8E4eVNPm9bRUhr5JGeqH7FRFXQu5g==" crossorigin="anonymous" referrerpolicy="no-referrer" />`
	data_css += `<link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/monaco-editor/0.56.0/min/vs/editor/editor.main.min.css" integrity="sha512-cVxx6lu+ezXIqsdxOJI9fgTfJ6BXNBrWb1nVGrVCEnq3TT8ldhLWOvfglyqDxAuB4bGnH/zeCsKBT7c9U1OrjQ==" crossorigin="anonymous" referrerpolicy="no-referrer" />`

	cookie_map := Get_cookie_header(cookies)
	if cookie_map["main_css_darkmode"] == "1" {
		// Main CSS
		data_css_dark += `<link rel="stylesheet" href="/views/main_css/css/sub/dark.css` + data_css_ver + `">`

		// External CSS
		data_css_dark += `<link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.8.0/styles/dark.min.css" integrity="sha512-bfLTSZK4qMP/TWeS1XJAR/VDX0Uhe84nN5YmpKk5x8lMkV0D+LwbuxaJMYTPIV13FzEv4CUOhHoc+xZBDgG9QA==" crossorigin="anonymous" referrerpolicy="no-referrer" />`
	}

	end := 2
	if end > len(data) {
		end = len(data)
	}

	new_data := append([]any{}, data[:end]...)
	new_data = append(new_data, "", data_css)

	if len(data) >= 3 {
		new_data = append(new_data, data[2])
	}

	new_data = append(new_data, data_css_dark)

	if len(data) >= 3 {
		new_data = append(new_data, data[3:]...)
	}

	return new_data
}

func Get_list_ui(left string, right string, bottom string, class_name string) string {
	data_html := ""

	data_html += `<div class="` + class_name + `">`
	data_html += `<div class="opennamu_recent_change">`
	data_html += left

	data_html += `<div style="float: right;">`
	data_html += right
	data_html += `</div>`

	data_html += `<div style="clear: both;"></div>`

	if bottom != "" {
		data_html += `<hr class="main_hr">`
		data_html += bottom
	}

	data_html += "</div>"
	data_html += `<hr class="main_hr">`
	data_html += "</div>"

	return data_html
}

func Get_date_list_ui(date string, previous_date string) (string, string, string) {
	date_split := strings.SplitN(date, " ", 2)
	date_heading := ""
	date_text := date
	date_value := ""

	if len(date_split) > 0 {
		date_value = date_split[0]
	}
	if len(date_split) > 1 {
		date_text = date_split[1]
	}
	if date_value != "" && date_value != previous_date {
		date_heading = "<h2>" + HTML_escape(date_value) + "</h2>"
	}

	return date_heading, HTML_escape(date_text), date_value
}

// Get_error_page : auth, slow edit limit, edit filter (content), edit filter (send), send require, checkbox check require, overflow max length
func Get_error_page(db *sql.DB, config Config, error_name string) string {
	data := ""
	switch error_name {
	case "auth":
		data = Get_language(db, "authority_error", true)
	case "password error":
		data = Get_language(db, "password_error", true)
	case "password different":
		data = Get_language(db, "password_diffrent_error", true)
	case "empty password", "password empty":
		data = Get_language(db, "invalid_password_error", true)
	case "password same as id":
		data = Get_language(db, "password_same_as_id_error", true)
	case "register disabled":
		data = Get_language(db, "login_able_and_regsiter_disable", true)
	case "invite error":
		data = Get_language(db, "invite_error", true)
	case "password too short":
		password_length_limit := ""
		QueryRow_DB(
			db,
			`select data from other where name = 'password_min_length'`,
			[]any{&password_length_limit},
		)
		data = Get_language(db, "error_password_length_too_short", true) + " " + password_length_limit
	case "user name error":
		data = Get_language(db, "input_email_error", true)
	case "empty title", "empty data", "invalid data", "key error":
		data = Get_language(db, "input_email_error", true)
	case "alarm_send_invalid":
		data = Get_language(db, "alarm_send_invalid", true)
	case "permission denied":
		data = Get_language(db, "authority_error", true)
	case "error":
		data = Get_language(db, "error", true)
	case "ban":
		data = Get_language(db, "blocked", true)
	case "recaptcha", "recaptcha_error":
		if _, err := Captcha_config_resolve(db); err != nil {
			data = Get_language(db, "captcha_config_error", true)
		} else {
			data = Get_language(db, "recaptcha_error", true)
		}
	case "captcha configuration":
		data = Get_language(db, "captcha_config_error", true)
	case "not found":
		data = Get_language(db, "not_found_error", true)
	case "resource not found":
		data = Get_language(db, "not_found_error", true)
	case "email not found":
		data = Get_language(db, "email_error", true)
	case "email already exist":
		data = Get_language(db, "same_email_error", true)
	case "email error":
		data = Get_language(db, "email_send_error", true)
	case "unallowed file name":
		data = Get_language(db, "file_name_error", true)
	case "unallowed ext":
		data = Get_language(db, "file_extension_error", true) + ` <a href="/filter/extension_filter">(` + Get_language(db, "extension_filter_list", true) + `)</a>`
	case "file too large":
		file_max := "2"
		QueryRow_DB(db, `select data from other where name = 'upload'`, []any{&file_max})
		if file_max == "" {
			file_max = "2"
		}
		data = Get_language(db, "file_capacity_error", true) + file_max
	case "already exist":
		data = Get_language(db, "same_file_error", true)
	case "document history exist":
		data = Get_language(db, "document_history_exist_error", true)
	case "move error":
		data = Get_language(db, "move_error", true)
	case "invalid file":
		data = Get_language(db, "file_exist_error", true)
	case "file rename error":
		data = Get_language(db, "file_rename_error", true)
	case "slow edit limit":
		data = Get_language(db, "fast_edit_error", true)
	case "daily limit":
		data = Get_language(db, "daily_limit_error", true)
	case "edit time":
		data = Get_language(db, "edit_time_error", true)
	case "edit filter (content)":
		data = Get_language(db, "edit_filter_error", true) + " (content)"
	case "edit filter (send)":
		data = Get_language(db, "edit_filter_error", true) + " (send)"
	case "edit filter (title)":
		data = Get_language(db, "edit_filter_error", true) + " (title)"
	case "send require":
		data = Get_language(db, "error_edit_send_request", true)
	case "checkbox check require":
		data = Get_language(db, "copyright_disagreed", true)
	case "sitemap domain require":
		data = Get_language(db, "sitemap_domain_require_error", true) + ` <a href="/setting/external">(` + Get_language(db, "ext_api_req_set", true) + `)</a>`
	case "overflow max length":
		data = Get_language(db, "document_content_max_length_error", true)
	case "bbs overflow max length":
		data = Get_language(db, "bbs_content_max_length_error", true)
	case "title length":
		data = Get_language(db, "error_title_length_too_long", true) + " " + Get_title_length_limit(db, "document")
	case "bbs title length":
		data = Get_language(db, "bbs_title_length_error", true)
	case "bbs tag length":
		data = Get_language(db, "bbs_tag_length_error", true)
	case "comment_closed":
		data = Get_language(db, "comment_closed", true)
	case "slow_mode":
		data = Get_language(db, "bbs_slow_mode_error", true)
	case "topic title length":
		data = Get_language(db, "error_title_length_too_long", true) + " " + Get_title_length_limit(db, "topic")
	case "edit conflict":
		data = Get_language(db, "exp_edit_conflict", true)
	default:
		data = Get_language(db, "inter_error", true)
	}

	return Get_template(
		db,
		config,
		Get_language(db, "error", true),
		`<h2>`+Get_language(db, "error", true)+`</h2>`+
			`<ul>`+
			`<li>`+data+`</li>`+
			`</ul>`,
		[]any{},
		[][]any{},
		map[string]string{},
	)
}

func Get_page_control(db *sql.DB, page int, count int, max_count int, url string, has_next ...bool) string {
	data_html := "<hr class=\"main_hr\">"

	if page > 1 {
		prev_page := page - 1
		before_url := HTML_escape(strings.ReplaceAll(url, "{}", strconv.Itoa(prev_page)))

		data_html += `<a href="` + before_url + `">(` + Get_language(db, "previous", true) + `)</a> `
	}

	next_page_exists := count == max_count
	if len(has_next) > 0 {
		next_page_exists = has_next[0]
	}

	if next_page_exists {
		prev_page := page + 1
		after_url := HTML_escape(strings.ReplaceAll(url, "{}", strconv.Itoa(prev_page)))

		data_html += `<a href="` + after_url + `">(` + Get_language(db, "next", true) + `)</a> `
	}

	return data_html
}

func Get_editor_ui(db *sql.DB, config Config, data string, do_type string, add_on string, doc_name string, help_override string, editor_top string) string {
	monaco_editor_top := ""
	help_text := ""

	switch do_type {
	case "edit":
		QueryRow_DB(
			db,
			`select data from other where name = "edit_help"`,
			[]any{&help_text},
		)
	case "bbs":
		QueryRow_DB(
			db,
			`select data from other where name = "bbs_help"`,
			[]any{&help_text},
		)
	case "bbs_comment":
		QueryRow_DB(
			db,
			`select data from other where name = "bbs_comment_help"`,
			[]any{&help_text},
		)
	default:
		QueryRow_DB(
			db,
			`select data from other where name = "topic_text"`,
			[]any{&help_text},
		)
	}

	if help_override != "" {
		help_text = help_override
	}

	if help_text == "" {
		help_text = Get_language(db, "default_edit_help", true)
	}

	editor_type := "edit"
	if do_type == "bbs_comment" || do_type == "thread" {
		editor_type = "thread"
	}

	monaco_editor_top += `
        <a href="javascript:opennamu_do_editor_temp_save();">(` + Get_language(db, "load_temp_save", true) + `)</a> <a href="javascript:opennamu_do_editor_temp_save_load();">(` + Get_language(db, "load_temp_save_load", true) + `)</a>
        <hr class="main_hr">
    `

	dark_mode := false

	editor_cookies := config.Cookies
	editor_cookie_data := Get_cookie_header(editor_cookies)
	if _, exists := editor_cookie_data["main_css_darkmode"]; !exists && config.Session != nil {
		if dark_mode, ok := config.Session.Get("main_css_darkmode").(string); ok && dark_mode != "" {
			editor_cookies += "; main_css_darkmode=" + dark_mode
		}
	}
	cookie_map := Get_cookie_header(editor_cookies)
	if cookie_map["main_css_darkmode"] == "1" {
		dark_mode = true
	}

	monaco_theme := ""
	if dark_mode {
		monaco_theme = "vs-dark"
	}

	monaco_setting := Get_main_skin_set(db, config, "main_css_monaco")
	if Is_mobile_user_agent(config.UserAgent) {
		mobile_setting := Get_main_skin_set(db, config, "main_css_monaco_mobile")
		if mobile_setting != "default" {
			monaco_setting = mobile_setting
		}
	}

	monaco_on := monaco_setting == "use"

	editor_display := []string{}
	for for_a := 0; for_a < 3; for_a++ {
		editor_display = append(editor_display, `style="display: none;"`)
	}

	select_a := ""
	select_b := ""

	if monaco_on {
		editor_display[1] = ""
		select_b = "selected"
	} else {
		editor_display[0] = ""
		select_a = "selected"
	}

	monaco_editor_top += `
        <div>
            <span class="__ON_SELECT_DIV__">
                <select class="__ON_SELECT__" onclick="do_sync_monaco_and_textarea();" id="opennamu_select_editor" onchange="opennamu_edit_turn_off_monaco();">
                    <option value="default" ` + select_a + `>` + Get_language(db, "default", true) + `</option>
                    <option value="monaco" ` + select_b + `>` + Get_language(db, "monaco_editor", true) + `</option>
                </select>
            </span>
        </div>
        <hr class="main_hr">
    `

	if editor_type == "edit" {
		monaco_editor_top += `<div>` + Get_markup_select_ui(db, config, doc_name, "", `id="opennamu_editor_markup" onclick="opennamu_do_sync_monaco_markup();"`, "") + `</div>`
	} else {
		monaco_editor_top += `<div>` + Get_markup_select_ui(db, config, doc_name, "", `id="opennamu_editor_markup" onclick="opennamu_do_sync_monaco_markup();"`, "disabled") + `</div>`
	}

	textarea_size := "opennamu_textarea_500"
	if editor_type != "edit" {
		textarea_size = "opennamu_textarea_100"
	}

	out_field := Get_captcha_ui(db, config) + Get_IP_warning_ui(db, config) + add_on
	preview_buttons := `<button class="__ON_BUTTON__" id="opennamu_preview_button" type="button" onclick="opennamu_do_editor_preview();">` + Get_language(db, "preview", true) + `</button>`
	preview_area := `<hr class="main_hr">
        <div id="opennamu_preview_area"></div>`
	save_button := `<button class="__ON_BUTTON__" id="opennamu_save_button" type="submit" onclick="do_stop_exit_release();">` + Get_language(db, "send", true) + `</button>`
	if do_type == "edit" {
		preview_buttons = `<button class="__ON_BUTTON__" type="submit" name="preview" value="normal" onclick="do_stop_exit_release(); do_sync_monaco_and_textarea();">` + Get_language(db, "preview_normal", true) + `</button> <button class="__ON_BUTTON__" type="submit" name="preview" value="dark" onclick="do_stop_exit_release(); do_sync_monaco_and_textarea();">` + Get_language(db, "preview_dark", true) + `</button>`
		preview_area = ""
	}
	action_ui := `<div>` + save_button + ` ` + preview_buttons + `</div>`

	return `
        <input type="hidden" id="opennamu_editor_doc_name" value="` + HTML_escape(doc_name) + `">
        <textarea class="__ON_TEXTAREA__" style="display: none;" id="opennamu_edit_origin" name="doc_data_org">` + HTML_escape(data) + `</textarea>
        <div>
            ` + monaco_editor_top + `
            <hr class="main_hr">
            ` + Get_editor_button_ui(db) + `
            <div id="opennamu_editor_user_button"></div>
        </div>

        ` + editor_top + `

        <hr class="main_hr">
        <div id="opennamu_monaco_editor" class="` + textarea_size + `" ` + editor_display[1] + `></div>
        <textarea id="opennamu_edit_textarea" class="` + textarea_size + ` __ON_TEXTAREA__" ` + editor_display[0] + ` name="content" placeholder="` + HTML_escape(help_text) + `">` + HTML_escape(data) + `</textarea>
        <hr class="main_hr">
        ` + out_field + `

        <script>
            window.addEventListener('DOMContentLoaded', function() {
                do_stop_exit();
                do_paste_image();
                do_monaco_init("` + monaco_theme + `");
                opennnamu_do_user_editor();
            });
        </script>

        ` + action_ui + `
        ` + preview_area + `
    `
}

func Get_markup_select_ui(db *sql.DB, config Config, doc_name string, markup string, add_on string, disable string) string {
	default_markup := ""
	QueryRow_DB(
		db,
		`select data from other where name = "markup"`,
		[]any{&default_markup},
	)

	markup_load := markup
	if markup == "" {
		QueryRow_DB(
			db,
			`select set_data from data_set where doc_name = ? and set_name = 'document_markup'`,
			[]any{&markup_load},
			doc_name,
		)
	}
	default_markup = Normalize_document_markup(default_markup)
	markup_load = Normalize_document_markup(markup_load)

	markup_list := []string{"normal"}
	markup_list = append(markup_list, Get_init_set_list("markup")["markup"]["list"].([]string)...)

	markup_html := ""
	for _, v := range markup_list {
		selected := ""
		if markup_load == v {
			selected = "selected"
		}

		value := v
		if v == "normal" {
			value = default_markup
		}

		markup_html += `<option value="` + HTML_escape(value) + `" ` + selected + `>` + v + `</option>`
	}

	markup_html = `
        <span class="__ON_SELECT_DIV__">
            <select class="__ON_SELECT__" name="document_markup" ` + disable + ` ` + add_on + `>` + markup_html + `</select>
        </span>
    `

	return markup_html
}

func Build_select(name string, values []string, selected string, empty_label string) string {
	data := `<select id="` + HTML_escape(name) + `" name="` + HTML_escape(name) + `">`
	for _, value := range values {
		choice := ""
		if value == selected {
			choice = ` selected`
		}
		label := value
		if value == "" {
			label = empty_label
		}
		data += `<option value="` + HTML_escape(value) + `"` + choice + `>` + HTML_escape(label) + `</option>`
	}
	return data + `</select>`
}

func Get_captcha_ui(db *sql.DB, config Config) string {
	if Check_acl(db, "", "", "recaptcha", config.IP) {
		return ""
	}

	captcha_config, err := Captcha_config_resolve(db)
	if err != nil {
		return `<p role="alert">` + Get_language(db, "captcha_config_error", true) + `</p><hr class="main_hr">`
	}

	pub_key := HTML_escape(captcha_config.public_key)
	switch captcha_config.Provider {
	case "":
		return ""
	case "altcha_low", "altcha_medium", "altcha_high":
		return `<script async defer type="module" src="https://cdn.jsdelivr.net/npm/altcha@3.2.2/dist/main/altcha.i18n.min.js"></script><altcha-widget challenge="/api/altcha/challenge"></altcha-widget><hr class="main_hr">`
	case "v2":
		return `<script defer src="https://www.google.com/recaptcha/api.js"></script><div class="g-recaptcha" data-sitekey="` + pub_key + `"></div><hr class="main_hr">`
	case "v3":
		public_key_js, _ := json.Marshal(captcha_config.public_key)
		return `<script defer src="https://www.google.com/recaptcha/api.js?render=` + url.QueryEscape(captcha_config.public_key) + `"></script>
			<input class="__ON_INPUT__" type="hidden" id="g-recaptcha" name="g-recaptcha">
			<script type="text/javascript">
				document.addEventListener('DOMContentLoaded', function () {
					grecaptcha.ready(function() {
						grecaptcha.execute(` + string(public_key_js) + `, {action: 'homepage'}).then(function(token) {
							document.getElementById('g-recaptcha').value = token;
						});
					});
				});
			</script>`
	case "cf":
		return `<script defer src="https://challenges.cloudflare.com/turnstile/v0/api.js?compat=recaptcha"></script><div class="g-recaptcha" data-sitekey="` + pub_key + `"></div><hr class="main_hr">`
	case "h":
		return `<script defer src="https://js.hcaptcha.com/1/api.js"></script><div class="h-captcha" data-sitekey="` + pub_key + `"></div><hr class="main_hr">`
	default:
		return `<p role="alert">` + Get_language(db, "captcha_config_error", true) + `</p><hr class="main_hr">`
	}
}

func Get_IP_warning_ui(db *sql.DB, config Config) string {
	text_data := ""

	if IP_or_user(config.IP) {
		text_db := ""

		QueryRow_DB(
			db,
			`select data from other where name = "no_login_warning"`,
			[]any{&text_db},
		)

		if text_db == "" {
			text_db = Get_language(db, "no_login_warning", true)
		}

		text_data = `<span>` + text_db + `</span><hr class="main_hr">`
	}

	return text_data
}

func Get_editor_button_ui(db *sql.DB) string {
	data_html := ""

	rows := Query_DB(
		db,
		`select html, plus from html_filter where kind = 'edit_top'`,
	)
	defer rows.Close()

	for rows.Next() {
		var html string
		var plus string

		err := rows.Scan(&html, &plus)
		if err != nil {
			panic(err)
		}

		data_html += `<a href="javascript:do_insert_data('` + JS_escape(plus) + `');">(` + HTML_escape(html) + `)</a> `
	}

	if data_html != "" {
		data_html += " "
	}

	data_html += `<a href="/filter/edit_top">(` + Get_language(db, "add", true) + `)</a><hr class="main_hr">`

	return data_html
}

func Get_edit_check_box_ui(db *sql.DB) string {
	cccb_text := ""

	QueryRow_DB(
		db,
		`select data from other where name = "copyright_checkbox_text"`,
		[]any{&cccb_text},
	)

	result := ""
	if cccb_text != "" {
		result = `
            <label class="__ON_CHECKLABEL__"><input class="__ON_CHECKBOX__" type="checkbox" name="copyright_agreement" value="yes" checked> ` + cccb_text + `</label>
            <hr class="main_hr">
        `
	}

	return result
}

func Get_edit_bottom_text_ui(db *sql.DB, do_type string) string {
	b_text := ""

	QueryRow_DB(
		db,
		`select data from other where name = "edit_bottom_text"`,
		[]any{&b_text},
	)

	db_data := ""

	switch do_type {
	case "edit":
		QueryRow_DB(
			db,
			`select data from other where name = "edit_only_bottom_text"`,
			[]any{&db_data},
		)
	case "move":
		QueryRow_DB(
			db,
			`select data from other where name = "move_bottom_text"`,
			[]any{&db_data},
		)
	case "delete":
		QueryRow_DB(
			db,
			`select data from other where name = "delete_bottom_text"`,
			[]any{&db_data},
		)
	default:
		QueryRow_DB(
			db,
			`select data from other where name = "revert_bottom_text"`,
			[]any{&db_data},
		)
	}

	result := ""
	if db_data != "" {
		result = db_data + `<hr class="main_hr">`
	} else if b_text != "" {
		result = b_text + `<hr class="main_hr">`
	}

	return result
}
