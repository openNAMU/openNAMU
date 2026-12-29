package route

import (
	"net/url"
	"opennamu/route/tool"
)

func View_login_2fa(config tool.Config, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	login_id, _ := config.Session.Get("login_id").(string)
	if login_id == "" {
		return tool.Get_redirect("/login")
	}
	if User_value(db, login_id, "2fa") == "email" {
		return tool.Get_redirect("/login/2fa/email")
	}
	if values != nil {
		if !tool.Captcha_check(db, config.Session, config.IP, tool.Captcha_response(values.Get("g-recaptcha"), values.Get("g-recaptcha-response"), values.Get("h-captcha-response"), values.Get("cf-turnstile-response"), values.Get("altcha"))) {
			return tool.Get_error_page(db, config, "recaptcha")
		}
		if !tool.Get_auth_info(db, config.IP)["login_available"] || !tool.Get_auth_info(db, login_id)["login_available"] {
			return tool.Get_error_page(db, config, "ban")
		}
		stored := User_value(db, login_id, "2fa_pw")
		encode := User_value(db, login_id, "2fa_pw_encode")
		if encode == "" {
			encode = tool.Get_user_encode(db, login_id)
		}
		if stored == "" || stored != tool.Password_encode(db, values.Get("pw"), encode) {
			return tool.Get_error_page(db, config, "password error")
		}
		if err := tool.Rotate_session(config.Session); err != nil {
			return tool.Get_error_page(db, config, "error")
		}
		Api_record_user_agent_post(config, login_id)
		config.Session.Set("id", login_id)
		if err := config.Session.Save(); err != nil {
			return tool.Get_error_page(db, config, "error")
		}
		return tool.Get_redirect("/user")
	}
	body := `<form method="post"><div><label for="two_factor_password">` + tool.Get_language(db, "2fa_password", true) + `</label> <input id="two_factor_password" type="password" name="pw"></div><hr class="main_hr">` + tool.Get_captcha_ui(db, config) + `<div><button type="submit">` + tool.Get_language(db, "login", true) + `</button></div>` + tool.Get_http_warning(db) + `</form>`
	return User_form_page(db, config, tool.Get_language(db, "2fa", true), body)
}
