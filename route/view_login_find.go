package route

import (
	"net/url"

	"opennamu/route/tool"
)

func View_login_find(config tool.Config, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if values != nil {
		captcha := tool.Captcha_response(values.Get("g-recaptcha"), values.Get("g-recaptcha-response"), values.Get("h-captcha-response"), values.Get("cf-turnstile-response"), values.Get("altcha"))
		if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
			return tool.Get_error_page(db, config, "recaptcha")
		}
		key := values.Get("key")
		if key != "" {
			user_id, user_exists := tool.Get_user_set_id(db, "random_key", key)
			if user_exists {
				config.Session.Set("reset_id", user_id)
				tool.Session_pending_key_stamp(config.Session, "reset_time")
				_ = config.Session.Save()
				return tool.Get_redirect("/login/find/key")
			}
		}
		return tool.Get_error_page(db, config, "not found")
	}
	body := `<ul><li><a href="/login/find/email">` + tool.Get_language(db, "email", true) + `</a></li></ul><hr class="main_hr"><form method="post"><div><label for="reset_key">` + tool.Get_language(db, "key", true) + `</label> <input id="reset_key" name="key"></div><hr class="main_hr">` + tool.Get_captcha_ui(db, config) + `<div><button type="submit">` + tool.Get_language(db, "next", true) + `</button></div></form>`
	return User_form_page(db, config, tool.Get_language(db, "password_search", true), body)
}
