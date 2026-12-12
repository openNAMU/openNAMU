package tool

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"html"
	"html/template"
	"log"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

var standalone_mode = true

var load_ip_select = "default"

func Sha224(data string) string {
	hasher := sha256.New224()
	hasher.Write([]byte(data))
	hash_byte := hasher.Sum(nil)
	hash_str := hex.EncodeToString(hash_byte)

	return hash_str
}

func Base64_encode(data string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(data))
}

func Get_base64_decode(data string) (string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(data)
	if err != nil {
		decoded, err = base64.StdEncoding.DecodeString(data)
	}
	return string(decoded), err
}

func Url_parser(data string) string {
	return url.PathEscape(data)
}

func HTML_escape(data string) string {
	return template.HTMLEscapeString(data)
}

func HTML_unescape(data string) string {
	return html.UnescapeString(data)
}

// return true if data is in arr
func Arr_in_str(arr []string, data string) bool {
	for _, v := range arr {
		if v == data {
			return true
		}
	}

	return false
}

func Get_time() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func Get_date() string {
	return time.Now().Format("2006-01-02")
}

func Get_month() string {
	return time.Now().Format("2006-01")
}

func Get_ip_select(db *sql.DB) {
	setting := ""
	QueryRow_DB(
		db,
		`select data from other where name = "load_ip_select"`,
		[]any{&setting},
	)

	setting = strings.TrimSpace(setting)
	if setting == "" {
		setting = "default"
	}

	load_ip_select = setting
}

func Get_IP(c *gin.Context) string {
	// A verified bot key (API paths only) establishes the key owner as the
	// requester, so every permission check runs as that user.
	if bot_user, exists := c.Get(Bot_identity_context_key); exists {
		if bot_user_data, ok := bot_user.(string); ok && bot_user_data != "" {
			return bot_user_data
		}
	}

	// An authenticated session always keeps its own identity; the connection
	// peer is irrelevant. This preserves the existing behaviour exactly.
	user_id, ok := Get_session(c).Get("id").(string)
	if ok && user_id != "" {
		return user_id
	}

	mode := strings.TrimSpace(load_ip_select)

	// Parse the immediate TCP peer ("host:port") into a canonical address.
	peer, peer_ok := parse_remote_addr(c.Request.RemoteAddr)

	if !peer_ok {
		// Fail closed: a malformed connection must not become ::1/127.0.0.1 or
		// any registered identity.
		log.Printf("[IP TRUST] Get_IP: unparseable peer %q; failing closed to %q",
			c.Request.RemoteAddr, Invalid_remote_address)
		return Invalid_remote_address
	}

	if strings.EqualFold(mode, "REMOTE_ADDR") {
		// Always the connection peer. Forwarding headers are ignored.
		return peer.String()
	}

	// Header modes (default / X-Real-IP / CF-Connecting-IP / ...): a forwarded
	// header is only honoured when the peer is a configured trusted proxy.
	if is_trusted_peer(peer) {
		for _, header_name := range selected_header_names(mode) {
			if addr, ok := read_single_ip_header(c, header_name); ok {
				return addr.String()
			}
		}
	}

	// Not trusted, header missing, or malformed -> the connection peer.
	return peer.String()
}

func Get_Cookies(c *gin.Context) string {
	return c.Request.Header.Get("Cookie")
}

func Get_document_setting(db *sql.DB, doc_name string, set_name string, doc_rev string) [][]string {
	var rows *sql.Rows
	if doc_rev != "" {
		rows = Query_DB(
			db,
			"select set_data, doc_rev from data_set where doc_name = ? and doc_rev = ? and set_name = ?",
			doc_name, doc_rev, set_name,
		)
	} else {
		rows = Query_DB(
			db,
			"select set_data, doc_rev from data_set where doc_name = ? and set_name = ?",
			doc_name, set_name,
		)
	}
	defer rows.Close()

	data_list := [][]string{}

	for rows.Next() {
		var set_data string
		var doc_rev string

		err := rows.Scan(&set_data, &doc_rev)
		if err != nil {
			panic(err)
		}

		data_list = append(data_list, []string{set_data, doc_rev})
	}

	return data_list
}

func Get_setting(db *sql.DB, set_name string, data_coverage string) [][]string {
	var rows *sql.Rows
	if data_coverage != "" {
		rows = Query_DB(
			db,
			"select data, coverage from other where name = ? and coverage = ?",
			set_name, data_coverage,
		)
	} else {
		rows = Query_DB(
			db,
			"select data, coverage from other where name = ?",
			set_name,
		)
	}
	defer rows.Close()

	data_list := [][]string{}

	for rows.Next() {
		var set_data string
		var set_coverage string

		err := rows.Scan(&set_data, &set_coverage)
		if err != nil {
			panic(err)
		}

		data_list = append(data_list, []string{set_data, set_coverage})
	}

	return data_list
}

func Get_skin_list(data string, default_flag bool) []string {
	entries, err := List_view_dir("")
	if err != nil {
		return nil
	}

	var skin_list []string

	if default_flag {
		skin_list = append(skin_list, "default")
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		skin_list = append(skin_list, entry.Name())
	}

	var skin_return_data []string

	for _, skin_data := range skin_list {
		if skin_data != "main_css" {
			if skin_data == data {
				skin_return_data = append([]string{skin_data}, skin_return_data...)
			} else {
				skin_return_data = append(skin_return_data, skin_data)
			}
		}
	}

	return skin_return_data
}

func Get_domain(db *sql.DB, full_string bool) string {
	domain := ""
	sys_host := ""

	if full_string {
		http_select := ""
		QueryRow_DB(
			db,
			"select data from other where name = 'http_select'",
			[]any{&http_select},
		)

		if http_select == "" {
			http_select = "http"
		}

		domain = http_select + "://"

		db_domain := ""
		QueryRow_DB(
			db,
			"select data from other where name = 'domain'",
			[]any{&db_domain},
		)

		if db_domain != "" {
			domain += db_domain
		} else {
			domain += sys_host
		}
	} else {
		db_domain := ""
		QueryRow_DB(
			db,
			"select data from other where name = 'domain'",
			[]any{&db_domain},
		)

		if db_domain != "" {
			domain = db_domain
		} else {
			domain = sys_host
		}
	}

	return domain
}

func Get_wiki_custom(db *sql.DB, ip string, session sessions.Session, cookies string) []any {
	skin_name := "_" + Get_use_skin_name_session(db, ip, session)

	// 이름 사용자는 권한 정보와 인증 그룹 이름을 한 번에 구해 아래 검사에 함께 쓰고,
	// IP 사용자는 기존처럼 그룹 이름만 조회한다.
	auth_info := map[string]bool{}
	user_auth := ""
	if !IP_or_user(ip) {
		auth_info, user_auth = Get_auth_info_and_name(db, ip)
	} else {
		user_auth = Get_user_auth(db, ip)
	}

	user_icon := 1
	user_name := ip
	user_head := ""
	user_email := ""
	user_admin := "0"
	user_acl_list := []string{}
	user_notice_count := "0"

	if !IP_or_user(ip) {
		user_head_main := ""
		if value, ok := session.Get("head").(string); ok {
			user_head_main = value
		} else {
			QueryRow_DB(db, "select data from user_set where id = ? and name = ?", []any{&user_head_main}, ip, "custom_css")
			if user_head_main == "" {
				QueryRow_DB(db, "select data from user_set where id = ? and name = ?", []any{&user_head_main}, ip, "head")
			}
		}

		user_head_skin := ""
		if value, ok := session.Get("head" + skin_name).(string); ok {
			user_head_skin = value
		} else {
			QueryRow_DB(db, "select data from user_set where id = ? and name = ?", []any{&user_head_skin}, ip, "custom_css"+skin_name)
		}

		user_head += user_head_main + user_head_skin

		QueryRow_DB(
			db,
			"select data from user_set where name = 'email' and id = ?",
			[]any{&user_email},
			ip,
		)

		if auth_info["treat_as_admin"] {
			user_admin = "1"

			acl_name := Get_user_auth(db, ip)
			user_acl_list = Get_auth_permission_list(db, acl_name)
		}

		var user_notice_count_int int

		QueryRow_DB(
			db,
			"select count(*) from user_notice where name = ? and readme = ''",
			[]any{&user_notice_count_int},
			ip,
		)

		user_notice_count = strconv.Itoa(user_notice_count_int)
	} else {
		user_icon = 0
		user_name = Get_language(db, "user", true)
		user_email = ""
		user_acl_list = []string{}
		user_notice_count = "0"
		user_head, _ = session.Get("head").(string)
		user_head_skin, _ := session.Get("head" + skin_name).(string)
		user_head += user_head_skin
	}

	user_ban := "0"
	if Auth_group_name_ban(user_auth) {
		user_ban = "1"
	}

	var title string

	user_topic := "0"
	user_topic_check := QueryRow_DB(
		db,
		"select set_code from bbs_data document_data where document_data.set_id = '-1' and document_data.set_name = 'document' and document_data.set_data = ? limit 1",
		[]any{&title},
		"user:"+ip,
	)
	if user_topic_check {
		user_topic = "1"
	}

	return []any{
		"",
		"",
		user_icon,
		user_head,
		user_email,
		user_name,
		user_admin,
		user_ban,
		user_notice_count,
		func(user_acl_list []string) any {
			if len(user_acl_list) == 0 {
				return "0"
			} else {
				return user_acl_list
			}
		}(user_acl_list),
		ip,
		user_topic,
		"",
		Get_level(db, ip),
	}
}

// Get_other_rows reads several other rows with one query. The key is
// name + NUL + coverage, and the first row of a duplicated key wins, matching
// the single row reads this replaces.
func Get_other_rows(db *sql.DB, name_list []string, coverage_list []string) map[string]string {
	if len(name_list) == 0 || len(coverage_list) == 0 {
		return map[string]string{}
	}

	query := "select name, coverage, data from other where name in (" +
		strings.TrimSuffix(strings.Repeat("?, ", len(name_list)), ", ") +
		") and coverage in (" +
		strings.TrimSuffix(strings.Repeat("?, ", len(coverage_list)), ", ") + ")"

	values := make([]any, 0, len(name_list)+len(coverage_list))
	for _, name := range name_list {
		values = append(values, name)
	}
	for _, coverage := range coverage_list {
		values = append(values, coverage)
	}

	rows := Query_DB(db, query, values...)
	defer rows.Close()

	data_map := map[string]string{}
	for rows.Next() {
		var name string
		var coverage string
		var data string
		if err := rows.Scan(&name, &coverage, &data); err != nil {
			panic(err)
		}

		key := name + "\x00" + coverage
		if _, exists := data_map[key]; !exists {
			data_map[key] = data
		}
	}

	return data_map
}

// Get_other_first_rows reads the first other row per name without a coverage
// condition, matching the single row reads it replaces.
func Get_other_first_rows(db *sql.DB, name_list []string) map[string]string {
	if len(name_list) == 0 {
		return map[string]string{}
	}

	query := "select name, data from other where name in (" +
		strings.TrimSuffix(strings.Repeat("?, ", len(name_list)), ", ") + ")"

	values := make([]any, 0, len(name_list))
	for _, name := range name_list {
		values = append(values, name)
	}

	rows := Query_DB(db, query, values...)
	defer rows.Close()

	data_map := map[string]string{}
	for rows.Next() {
		var name string
		var data string
		if err := rows.Scan(&name, &data); err != nil {
			panic(err)
		}

		if _, exists := data_map[name]; !exists {
			data_map[name] = data
		}
	}

	return data_map
}

func Get_wiki_set(db *sql.DB, ip string, session sessions.Session, cookies string) []any {
	skin_name := Get_use_skin_name_session(db, ip, session)
	data_list := []any{}

	cookie_map := Get_cookie_header(cookies)
	if _, exists := cookie_map["main_css_darkmode"]; !exists && session != nil {
		cookie_map["main_css_darkmode"], _ = session.Get("main_css_darkmode").(string)
	}

	// 설정 11건을 한 번에 읽는다(기존에는 이름별로 각각 조회).
	// coverage 조건이 없는 설정과 있는 설정을 나눠 기존 조회 의미를 그대로 유지한다.
	other_data := Get_other_first_rows(
		db,
		[]string{"name", "license", "top_menu", "template_var_1", "template_var_2", "template_var_3"},
	)
	other_coverage_data := Get_other_rows(
		db,
		[]string{"logo", "head"},
		[]string{"", skin_name, skin_name + "-cssdark"},
	)

	set_wiki_name := "Wiki"
	if value, exists := other_data["name"]; exists {
		set_wiki_name = value
	}

	set_license := other_data["license"]

	set_logo := other_coverage_data["logo\x00"+skin_name]
	if set_logo == "" {
		set_logo = other_coverage_data["logo\x00"]
	}
	if set_logo == "" {
		set_logo = set_wiki_name
	}

	set_head := other_coverage_data["head\x00"]
	set_head_skin := other_coverage_data["head\x00"+skin_name]

	set_head_dark := ""
	if cookie_map["main_css_darkmode"] == "1" {
		set_head_dark = other_coverage_data["head\x00"+skin_name+"-cssdark"]
	}

	set_top_menu := other_data["top_menu"]

	set_top_menu_user := ""
	QueryRow_DB(
		db,
		"select data from user_set where name = 'top_menu' and id = ?",
		[]any{&set_top_menu_user},
		ip,
	)

	set_top_menu = strings.ReplaceAll(set_top_menu, "\r", "")
	set_top_menu_user = strings.ReplaceAll(set_top_menu_user, "\r", "")

	set_top_menu_mix := ""
	if set_top_menu != "" && set_top_menu_user != "" {
		set_top_menu_mix = set_top_menu + "\n" + set_top_menu_user
	} else {
		set_top_menu_mix = set_top_menu + set_top_menu_user
	}

	set_top_menu_result := [][]string{}
	if set_top_menu_mix != "" {
		lst := strings.Split(set_top_menu_mix, "\n")
		if len(lst)%2 != 0 {
			lst = append(lst, "")
		}

		for i := 0; i < len(lst)-1; i += 2 {
			set_top_menu_result = append(set_top_menu_result, []string{lst[i], lst[i+1]})
		}
	}

	template_var := []any{}
	for for_a := 1; for_a < 4; for_a++ {
		template_var = append(template_var, other_data["template_var_"+strconv.Itoa(for_a)])
	}

	data_list = append(data_list, set_wiki_name)
	data_list = append(data_list, set_license)
	data_list = append(data_list, "")
	data_list = append(data_list, "")
	data_list = append(data_list, set_logo)
	data_list = append(data_list, set_head+set_head_skin+set_head_dark)

	if len(set_top_menu_result) > 0 {
		data_list = append(data_list, set_top_menu_result)
	} else {
		data_list = append(data_list, "")
	}

	data_list = append(data_list, template_var...)

	return data_list
}

func Get_cookie_header(cookie_header string) map[string]string {
	cookies := make(map[string]string)

	parts := strings.Split(cookie_header, ";")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) == 0 {
			continue
		}

		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			key := strings.TrimSpace(kv[0])
			value := strings.TrimSpace(kv[1])

			cookies[key] = value
		}
	}

	return cookies
}

type Config struct {
	IP        string
	Cookies   string
	UserAgent string
	Session   sessions.Session
}

func Deep_copy_config(src Config) Config {
	return Config{
		IP:        strings.Clone(src.IP),
		Cookies:   strings.Clone(src.Cookies),
		UserAgent: src.UserAgent,
		Session:   src.Session,
	}
}

func Choose(v string, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}

	return v
}

func File_exist_check(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func File_text_read(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	return string(raw)
}

func IN_mod_OUT_mod(data bool) {
	standalone_mode = data
}

func Str_to_int(data string) int {
	num, _ := strconv.Atoi(data)
	return num
}

func Get_except_document_name_SQL(col_title string) string {
	return col_title + ` not like 'file:%' and ` + col_title + ` not like 'category:%' and ` + col_title + ` not like 'user:%'`
}

func Get_document_type(doc_name string) string {
	if strings.HasPrefix(doc_name, "user:") {
		return "user"
	} else if strings.HasPrefix(doc_name, "file:") {
		return "file"
	} else if strings.HasPrefix(doc_name, "category:") {
		return "category"
	}

	return ""
}

func Get_except_set_id_SQL() string {
	return `1 = 1`
}

func Do_remove_spaces(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}

		return r
	}, s)
}

func Get_init_set_list(need string) map[string]map[string]any {
	init_set_list := map[string]map[string]any{
		"host": {
			"display": "Host",
			"require": "conv",
			"default": "0.0.0.0",
		},
		"port": {
			"display": "Port",
			"require": "conv",
			"default": "3000",
		},
		"golang_port": {
			"display": "Golang port",
			"require": "conv",
			"default": "3001",
		},
		"language": {
			"display": "Language",
			"require": "select",
			"default": "ko-KR",
			"list":    []string{"ko-KR", "en-US", "ja-JP"},
		},
		"markup": {
			"display": "Markup",
			"require": "select",
			"default": "namumark",
			"list":    []string{"namumark", "namumark_beta", "macromark", "markdown", "monimark", "raw", "plain"},
		},
		"encode": {
			"display": "Encryption method",
			"require": "select",
			"default": "sha3",
			"list":    []string{"sha3", "sha3-salt", "sha3-512", "sha3-512-salt"},
		},
	}

	if need == "" || need == "all" {
		return init_set_list
	}

	return map[string]map[string]any{
		need: init_set_list[need],
	}
}

func JS_escape(data string) string {
	data = strings.ReplaceAll(data, `\`, `\\`)

	data = strings.ReplaceAll(data, "\r", `\r`)
	data = strings.ReplaceAll(data, "\n", `\n`)
	data = strings.ReplaceAll(data, "\t", `\t`)

	data = strings.ReplaceAll(data, `'`, `\'`)
	data = strings.ReplaceAll(data, `"`, `\"`)

	data = strings.ReplaceAll(data, "\u2028", `\u2028`)
	data = strings.ReplaceAll(data, "\u2029", `\u2029`)

	return data
}

func Get_image_url(db *sql.DB) string {
	image_url := ""
	QueryRow_DB(
		db,
		`select data from other where name = "image_where"`,
		[]any{&image_url},
	)

	if image_url == "" {
		image_url = filepath.Join("data", "images")
	}

	return image_url
}

func Get_random_key(long int) string {
	const letters = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	result := make([]byte, long)

	letters_len := big.NewInt(int64(len(letters)))

	for i := 0; i < long; i++ {
		num, err := rand.Int(rand.Reader, letters_len)
		if err != nil {
			result[i] = letters[0]
			continue
		}

		result[i] = letters[num.Int64()]
	}

	return string(result)
}

func Get_http_warning(db *sql.DB) string {
	return `<div id="opennamu_http_warning_text" style="margin: 10px 0px 0px 0px;">` + Get_language(db, "http_warning", false) + `</div>`
}

func Get_len(data string) int {
	return utf8.RuneCountInString(data)
}

func Get_slice(data string, start int, end int) string {
	if start < 0 {
		start = 0
	}

	if end <= start {
		return ""
	}

	start_byte := -1
	rune_index := 0

	for byte_index := range data {
		if rune_index == start {
			start_byte = byte_index
		}

		if rune_index == end {
			return data[start_byte:byte_index]
		}

		rune_index += 1
	}

	if start_byte == -1 {
		return ""
	}

	return data[start_byte:]
}

// Bbs_page_normalize keeps a pagination argument in a sane range. Numbers from
// a URL can overflow Atoi and become negative; a negative offset then panics
// when slicing a page of rows.
func Bbs_page_normalize(page int) int {
	if page < 1 {
		return 1
	}
	if page > 1000000 {
		return 1000000
	}

	return page
}
