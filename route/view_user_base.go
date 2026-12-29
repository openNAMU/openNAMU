package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func User_value(db *sql.DB, id string, name string) string {
	return tool.Get_user_set_data(db, id, name)
}

func User_form_page(db *sql.DB, config tool.Config, title string, body string) string {
	return tool.Get_template(db, config, title, body, []any{}, [][]any{{"user", tool.Get_language(db, "return", true)}}, map[string]string{})
}

func User_auth(db *sql.DB, config tool.Config) bool {
	return !tool.IP_or_user(config.IP)
}
func View_user_safe(config tool.Config, user_name string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	is_self := user_name == ""
	if is_self {
		user_name = config.IP
	}

	body := `<h2>` + tool.Get_language(db, "state", true) + `</h2><div id="opennamu_get_user_info">` + tool.HTML_escape(user_name) + `</div>`
	if is_self {
		alarm_count := tool.Get_user_notice_unread_count(db, config.IP)
		alarm_text := tool.Get_language(db, "alarm", true)
		if tool.Str_to_int(alarm_count) > 0 {
			alarm_text += " (" + tool.HTML_escape(alarm_count) + ")"
		}

		login_menu := `<li><a href="/logout">` + tool.Get_language(db, "logout", true) + `</a></li><li><a href="/change">` + tool.Get_language(db, "user_setting", true) + `</a></li>`
		tool_menu := `<li><a href="/alarm">` + alarm_text + `</a></li>`
		if tool.IP_or_user(config.IP) {
			login_menu = `<li><a href="/login">` + tool.Get_language(db, "login", true) + `</a></li><li><a href="/register">` + tool.Get_language(db, "register", true) + `</a></li><li><a href="/change">` + tool.Get_language(db, "user_setting", true) + `</a></li><li><a href="/login/find">` + tool.Get_language(db, "password_search", true) + `</a></li>`
			tool_menu += `<li><a href="/w/` + tool.Url_parser("user:"+config.IP) + `">` + tool.Get_language(db, "user_document", true) + `</a></li>`
		} else {
			tool_menu += `<li><a href="/watch_list">` + tool.Get_language(db, "watchlist", true) + `</a></li><li><a href="/star_doc">` + tool.Get_language(db, "star_doc", true) + `</a></li><li><a href="/challenge">` + tool.Get_language(db, "challenge_and_level_manage", true) + `</a></li><li><a href="/acl/user:` + tool.Url_parser(config.IP) + `">` + tool.Get_language(db, "user_document_acl", true) + `</a></li>`
			tool_menu += `<li><a href="/bbs_watch_list">` + tool.Get_language(db, "bbs_watchlist", true) + `</a></li>`
			tool_menu += `<li><a href="/bbs_bookmark_list">` + tool.Get_language(db, "bbs_post_bookmark_list", true) + `</a></li>`
			tool_menu += `<li><a href="/bbs_board_watch_list">` + tool.Get_language(db, "bbs_board_watch_list", true) + `</a></li>`
			tool_menu += `<li><a href="/bbs_tag_watch_list">` + tool.Get_language(db, "bbs_tag_watch_list", true) + `</a></li>`
			tool_menu += `<li><a href="/store">` + tool.Get_language(db, "store", true) + `</a></li>`
		}
		body += `<h2>` + tool.Get_language(db, "login", true) + `</h2><ul>` + login_menu + `</ul><h2>` + tool.Get_language(db, "tool", true) + `</h2><ul>` + tool_menu + `</ul>`
	}

	body += `<h2>` + tool.Get_language(db, "other", true) + `</h2><ul>` +
		`<li><a href="/record/` + tool.Url_parser(user_name) + `">` + tool.Get_language(db, "edit_record", true) + `</a></li>` +
		`<li><a href="/record/bbs/` + tool.Url_parser(user_name) + `">` + tool.Get_language(db, "bbs_record", true) + `</a></li>` +
		`<li><a href="/record/bbs_comment/` + tool.Url_parser(user_name) + `">` + tool.Get_language(db, "bbs_comment_record", true) + `</a></li>` +
		`<li><a href="/count/` + tool.Url_parser(user_name) + `">` + tool.Get_language(db, "count", true) + `</a></li></ul>`

	if tool.Check_permission(db, "give", config.IP) {
		auth_name := tool.Get_language(db, "authorize", true)
		user_auth := tool.Get_user_auth(db, user_name)
		if tool.Auth_group_name_ban(user_auth) {
			auth_name = tool.Get_language(db, "auth_release", true)
		}
		body += `<h2>` + tool.Get_language(db, "admin", true) + `</h2><ul><li><a href="/auth/give/` + tool.Url_parser(user_name) + `">` + auth_name + `</a></li><li><a href="/list/user/check_submit/` + tool.Url_parser(user_name) + `">` + tool.Get_language(db, "check", true) + `</a></li></ul>`
	}
	if tool.Check_permission(db, "alarm_send", config.IP) && user_name != config.IP && !tool.IP_or_user(user_name) && tool.Get_user_set_exists(db, user_name, "pw") {
		body += "<hr class=\"main_hr\"><ul><li><a href=\"/alarm_user/" + tool.Url_parser(user_name) + "/send\">" + tool.Get_language(db, "alarm_send", true) + "</a></li></ul>"
	}

	return User_form_page(db, config, tool.Get_language(db, "user_tool", true), body)
}
