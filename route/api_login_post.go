package route

import "opennamu/route/tool"

// Api_login_post_result는 로그인 결과다. Next가 비어 있지 않으면 로그인은
// 성공했지만 2단계 인증 화면으로 이어져야 한다.
type Api_login_post_result struct {
	Response tool.Api_status `json:"response"`
	Next     string          `json:"next,omitempty"`
}

// Api_login_post validates the credentials and opens the session. The caller
// only decides how to render the result (redirect, error page or JSON).
func Api_login_post(config tool.Config, id string, password string, captcha string) (Api_login_post_result, *tool.Api_error) {
	return_data := Api_login_post_result{}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Get_auth_info(db, config.IP)["login_available"] {
		return return_data, tool.Api_error_general("ban")
	}
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return return_data, tool.Api_error_general("recaptcha")
	}
	if !tool.Password_check(db, id, password) {
		return return_data, tool.Api_error_general("password error")
	}
	if !tool.Get_auth_info(db, id)["login_available"] {
		return return_data, tool.Api_error_general("ban")
	}

	twofa := User_value(db, id, "2fa")
	if twofa != "" || User_value(db, id, "2fa_pw") != "" {
		config.Session.Delete("login_2fa_key")
		config.Session.Set("login_id", id)
		if err := config.Session.Save(); err != nil {
			return return_data, tool.Api_error_general("session save error")
		}
		return_data.Response = tool.Api_status_ok
		if twofa == "email" {
			return_data.Next = "2fa_email"
		} else {
			return_data.Next = "2fa"
		}
		return return_data, nil
	}

	config.Session.Set("id", id)
	if err := config.Session.Save(); err != nil {
		return return_data, tool.Api_error_general("session save error")
	}
	Api_record_user_agent_post(config, id)

	return Api_login_post_result{Response: tool.Api_status_ok}, nil
}
