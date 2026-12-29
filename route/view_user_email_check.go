package route

import (
	"net/url"
	"opennamu/route/tool"
)

func View_user_email_check(config tool.Config, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if values == nil && !User_auth(db, config) {
		return tool.Get_redirect("/login")
	}
	key, _ := config.Session.Get("c_key").(string)
	email, _ := config.Session.Get("c_email").(string)
	if key == "" || email == "" {
		return tool.Get_redirect("/change/email")
	}
	if tool.Session_pending_key_expired(config.Session, "c_key_time") {
		config.Session.Delete("c_key")
		config.Session.Delete("c_email")
		config.Session.Delete("c_key_time")
		_ = config.Session.Save()
		return tool.Get_redirect("/change/email")
	}
	if values != nil {
		api_data := Api_user_email_check_post(config, key, email, values.Get("key"))
		if api_data != nil && api_data.Status == tool.Api_status_require_auth {
			return tool.Get_redirect("/login")
		}
		if api_data != nil {
			return tool.Get_error_page(db, config, "key error")
		}
		config.Session.Delete("c_key")
		config.Session.Delete("c_email")
		config.Session.Delete("c_key_time")
		_ = config.Session.Save()
		return tool.Get_redirect("/change")
	}
	instruction := User_other(db, "check_key_text")
	body := ""
	if instruction != "" {
		body += tool.HTML_escape(instruction) + `<hr class="main_hr">`
	}
	body += `<form method="post"><input id="user_email_key" aria-label="` + tool.Get_language(db, "key", true) + `" placeholder="` + tool.Get_language(db, "key", true) + `" name="key" type="text"><hr class="main_hr"><button type="submit">` + tool.Get_language(db, "save", true) + `</button></form>`
	return User_form_page(db, config, tool.Get_language(db, "check_key", true), body)
}
