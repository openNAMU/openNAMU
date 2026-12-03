package route

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

var view_w_image_regex = regexp.MustCompile(`(?is)<img\b[^>]*\bsrc\s*=\s*"([^"]+)"`)

func View_w_get_first_image(data string) string {
	match := view_w_image_regex.FindStringSubmatch(data)
	if len(match) < 2 {
		return ""
	}

	return tool.HTML_unescape(match[1])
}

func View_w(c *gin.Context, config tool.Config, doc_name string, view_type string) (string, int) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	do_type := view_type

	Document_page_view_increment(db, doc_name)

	var render_data string
	status := http.StatusOK
	raw_data := ""
	length_doc := ""
	description := ""
	og_image := ""

	raw_data_api := Api_w_raw(config, doc_name, "", "")
	raw_response, _ := raw_data_api["response"].(string)
	if raw_response != "ok" {
		error_setting := "error_404"
		error_language := "document_404_error"
		status = http.StatusNotFound
		if raw_response == "require auth" {
			error_setting = "error_401"
			error_language = "authority_error"
			status = http.StatusUnauthorized
		}

		error_data := tool.Get_setting_value(db, error_setting, "", "")
		if error_data == "" {
			error_data = tool.Get_language(db, error_language, true)
		}
		render_data = "<h2>" + tool.Get_language(db, "error", true) + "</h2><ul><li>" + error_data + "</li></ul>"
	} else {
		if do_type != "from" {
			redirect_target, redirect_anchor := View_w_redirect_target(db, doc_name)
			if redirect_target != "" {
				View_w_add_recent_document(config, doc_name)
				return tool.Get_redirect("/w_from/" + tool.Url_parser(redirect_target) + redirect_anchor), http.StatusOK
			}
		}

		raw_data, _ = raw_data_api["data"].(string)
		render_data_api := Api_w_render(config, doc_name, raw_data, "normal", "")
		render_data, _ = render_data_api["data"].(string)
		og_image = View_w_get_first_image(render_data)
		if strings.HasPrefix(og_image, "/") {
			domain := tool.Get_domain(db, true)
			if domain == "http://" || domain == "https://" {
				protocol := "http"
				if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
					protocol = "https"
				}
				domain = protocol + "://" + c.Request.Host
			}
			if domain != "" && domain != "http://" && domain != "https://" {
				og_image = strings.TrimRight(domain, "/") + og_image
			}
		} else if !strings.HasPrefix(og_image, "http://") && !strings.HasPrefix(og_image, "https://") {
			og_image = ""
		}
		length_doc = strconv.Itoa(tool.Get_len(raw_data))
		description = tool.Get_slice(strings.ReplaceAll(strings.ReplaceAll(raw_data, "\r", ""), "\n", " "), 0, 200)
	}

	if do_type == "from" {
		recent_documents := View_w_recent_documents(config)
		render_data = View_w_redirect_trace(db, doc_name, recent_documents) + render_data
	}
	recent_documents := View_w_add_recent_document(config, doc_name)
	render_data = View_w_trace(db, config, recent_documents) + render_data
	document_type := ""
	if strings.HasPrefix(doc_name, "user:") {
		document_type = "special"
		render_data = View_w_user_data(db, config, doc_name) + render_data
	} else if strings.HasPrefix(doc_name, "category:") {
		document_type = "special"
		render_data += View_w_category_data(db, config, doc_name)
	} else if strings.HasPrefix(doc_name, "file:") {
		document_type = "special"
		if status == http.StatusOK {
			render_data = View_w_file_data(db, doc_name) + render_data
		}
	} else {
		if _, exists := tool.Get_back_link(db, doc_name, "include"); exists {
			document_type = "include"
		}
		if _, exists := tool.Get_back_title(db, doc_name, "redirect"); exists {
			document_type = "redirect"
		}
	}
	if status == http.StatusOK && !strings.HasPrefix(doc_name, "category:") {
		render_data = View_w_merge_category_data(db, config, doc_name, render_data)
	}

	last_edit := tool.Get_document_setting_value(db, doc_name, "last_edit", "")

	if document_type == "" && last_edit != "" {
		warning_days := tool.Get_setting_value(db, "outdated_doc_warning_date", "", "")
		warning_days_int := tool.Str_to_int(warning_days)
		if warning_days_int > 0 {
			last_edit_time, parse_error := time.Parse("2006-01-02 15:04:05", last_edit)
			if parse_error == nil && time.Now().After(last_edit_time.AddDate(0, 0, warning_days_int)) {
				warning_text := tool.Get_setting_value(db, "outdated_doc_warning", "", "")
				if warning_text == "" {
					warning_text = tool.Get_language(db, "old_page_warning", true)
				}
				render_data = warning_text + `<hr class="main_hr">` + render_data
			}
		}
	}

	body := tool.Get_setting_value(db, "body", "", "")
	render_data = Setting_render_markup_with_requester(db, body, Setting_markup_value(db, "body"), config.IP) + render_data

	// 사용할 수 없는 YouTube 영상이 있으면 본문 뒤에 알린다.
	if status == http.StatusOK {
		video_api := Api_w_video_check(config, doc_name)
		if video_response, ok := video_api["response"].(string); ok && video_response == "ok" {
			if video_ids, ok := video_api["data"].([]string); ok && len(video_ids) > 0 {
				render_data += View_w_video_check_html(db, video_ids)
			}
		}
	}

	// §3 related documents render after body and before bottom_body (category was merged earlier at line 116).
	if status == http.StatusOK && Related_document_enabled(db) {
		related_api := Api_w_related(config, doc_name, raw_data)
		if related_response, ok := related_api["response"].(string); ok && related_response == "ok" {
			if related_names, ok := related_api["data"].([]string); ok && len(related_names) > 0 {
				render_data += View_related_documents_html(db, config, doc_name, related_names)
			}
		}
	}

	bottom_body := tool.Get_setting_value(db, "bottom_body", "", "")
	render_data += Setting_render_markup_with_requester(db, bottom_body, Setting_markup_value(db, "bottom_body"), config.IP)

	document_top := tool.Get_document_setting_value(db, doc_name, "document_top", "")
	document_top_markup_value := tool.Get_document_setting_value(db, doc_name, "document_top_markup", "")
	document_top_markup := Setting_markup_normalize(document_top_markup_value)
	render_data = Setting_render_markup_with_requester(db, document_top, document_top_markup, config.IP) + render_data

	history_color := 0
	if status == http.StatusNotFound {
		if tool.Get_history_exists(db, doc_name) {
			history_color = 1
		}
	}
	acl_color := 0
	if tool.Get_acl_exists(db, doc_name) {
		acl_color = 1
	}
	menu_acl := 0
	if tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		menu_acl = 1
	}

	watch_list := 0
	menu := [][]any{
		{"edit/" + tool.Url_parser(doc_name), tool.Get_language(db, "edit", true), menu_acl},
		{"topic/" + tool.Url_parser(doc_name), tool.Get_language(db, "thread_bbs", true), 1},
		{"history/" + tool.Url_parser(doc_name), tool.Get_language(db, "history", true), history_color},
		{"xref/" + tool.Url_parser(doc_name), tool.Get_language(db, "backlink", true)},
		{"acl/" + tool.Url_parser(doc_name), tool.Get_language(db, "setting", true), acl_color},
	}
	if status == http.StatusOK && tool.Check_permission(db, "alarm_send", config.IP) {
		menu = append(menu, []any{"alarm_document/" + tool.Url_parser(doc_name), tool.Get_language(db, "alarm_send_contributors", true), 1})
	}
	if status == http.StatusNotFound {
		menu[0][1] = tool.Get_language(db, "create", true)
	}
	if do_type == "from" {
		menu = append(menu, []any{"w/" + tool.Url_parser(doc_name), tool.Get_language(db, "pass", true)})
	}
	if strings.HasPrefix(doc_name, "user:") && !strings.Contains(strings.TrimPrefix(doc_name, "user:"), "/") {
		menu = append(menu, []any{"w/" + tool.Url_parser(doc_name+"/"+tool.Get_date()), tool.Get_language(db, "today_doc", true)})
	}
	if strings.HasPrefix(doc_name, "file:") {
		menu = append(menu, []any{"delete_file/" + tool.Url_parser(doc_name), tool.Get_language(db, "file_delete", true)})
		if tool.Check_acl(db, doc_name, "", "document_move", config.IP) {
			menu = append(menu, []any{"rename_file/" + tool.Url_parser(doc_name), tool.Get_language(db, "file_rename", true)})
		}
		file_name := strings.TrimPrefix(doc_name, "file:")
		if dot_index := strings.LastIndex(file_name, "."); dot_index > 0 {
			file_name = file_name[:dot_index]
		}
		menu = append(menu, []any{"upload/" + tool.Url_parser(file_name), tool.Get_language(db, "file_replace", true)})
	}
	if slash_index := strings.LastIndex(doc_name, "/"); slash_index > 0 {
		menu = append(menu, []any{"w/" + tool.Url_parser(doc_name[:slash_index]), tool.Get_language(db, "upper", true)})
	}
	if View_w_child_exists(db, doc_name) {
		menu = append(menu, []any{"down/" + tool.Url_parser(doc_name), tool.Get_language(db, "sub", true)})
	}
	if !tool.IP_or_user(config.IP) {
		if tool.Get_user_set_data_match(db, config.IP, "star_doc", doc_name) {
			watch_list = 2
		} else {
			watch_list = 1
		}
		star_text := "☆"
		if watch_list == 2 {
			star_text = "★"
		}
		menu = append(menu, []any{"star_doc_from/" + tool.Url_parser(doc_name), star_text + " " + tool.Get_language(db, "star_doc", true), watch_list - 1})
	}
	if tool.Check_permission(db, "doc_watch_list_view", config.IP) {
		menu = append(menu, []any{"doc_watch_list/1/" + tool.Url_parser(doc_name), tool.Get_language(db, "watch_user_list", true)})
	}

	enable_comment := tool.Get_setting(db, "enable_comment", "")
	if status == http.StatusOK && len(enable_comment) > 0 && enable_comment[0][0] != "" {
		comment_api := Api_w_comment(config, doc_name)
		comment_code, _ := comment_api["data"].(string)
		comment_data := View_bbs_in_w_comment(db, config, "0", comment_code, "", 1)
		if comment_data != "" {
			render_data += `<div class="opennamu_clearfix"></div>` + comment_data
		}
	}

	view_count := Document_page_view_read(db, doc_name)

	out := tool.Get_template(
		db,
		config,
		doc_name,
		render_data,
		[]any{"", last_edit, watch_list, description, view_count},
		menu,
		map[string]string{
			"path":       c.Request.URL.Path,
			"length_doc": length_doc,
			"og_image":   og_image,
		},
	)

	return out, status
}
