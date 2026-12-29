package route

import (
	"net/url"
	"opennamu/route/tool"
	"strings"
)

func View_user_email(config tool.Config, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if !User_auth(db, config) {
		return tool.Get_redirect("/login")
	}
	if values != nil {
		email := strings.TrimSpace(values.Get("email"))
		if !User_email_allowed(db, email) {
			return tool.Get_error_page(db, config, "email domain")
		}
		_, email_exists := tool.Get_user_set_id(db, "email", email)
		if email_exists {
			return tool.Get_error_page(db, config, "email already exist")
		}
		key := tool.Get_random_key(32)
		title := User_other(db, "email_title")
		if title == "" {
			title = tool.Get_language(db, "email", true) + " key"
		}
		body := User_other(db, "email_text")
		if strings.Contains(body, "{}") {
			body = strings.ReplaceAll(body, "{}", key)
		} else {
			if body != "" {
				body += "\n\n"
			}
			body += tool.Get_language(db, "key", true) + " : " + key
		}
		if err := tool.Send_email(db, config.IP, email, title, body); err != nil {
			return tool.Get_error_page(db, config, "email error")
		}
		config.Session.Set("c_key", key)
		config.Session.Set("c_email", email)
		tool.Session_pending_key_stamp(config.Session, "c_key_time")
		_ = config.Session.Save()
		return tool.Get_redirect("/change/email/check")
	}
	instruction := User_other(db, "email_insert_text")
	body := ""
	if instruction != "" {
		body += tool.HTML_escape(instruction) + `<hr class="main_hr">`
	}
	body += `<a href="/filter/email_filter">(` + tool.Get_language(db, "email_filter_list", true) + `)</a><hr class="main_hr"><form method="post"><input id="user_email" aria-label="` + tool.Get_language(db, "email", true) + `" placeholder="` + tool.Get_language(db, "email", true) + `" name="email" type="email"><hr class="main_hr"><button type="submit">` + tool.Get_language(db, "save", true) + `</button></form>`
	return User_form_page(db, config, tool.Get_language(db, "email", true), body)
}
