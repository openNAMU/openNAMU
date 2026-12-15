package route

import "opennamu/route/tool"

// Api_register_post_result는 회원가입 결과다. Next는 후속 화면이다.
type Api_register_post_result struct {
	Response tool.Api_status `json:"response"`
	Next     string          `json:"next,omitempty"`
}

// Api_register_post runs the registration flow: captcha, validation, invite
// check, then either the email/approval continuation or account creation.
func Api_register_post(config tool.Config, id string, password string, password_check string, captcha string, invite string) (Api_register_post_result, *tool.Api_error) {
	return_data := Api_register_post_result{}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return return_data, tool.Api_error_general("recaptcha")
	}
	if error_name := User_register_validate(db, config, id, password, password_check); error_name != "" {
		return return_data, tool.Api_error_general(error_name)
	}

	owner_auth := tool.Check_permission(db, "user_manage", config.IP)
	error_name, invite_hash := User_register_invite(db, config, invite)
	if error_name != "" {
		return return_data, tool.Api_error_general(error_name)
	}

	email_required := !owner_auth && User_other(db, "email_have") != ""
	approval_required := !owner_auth && User_other(db, "requires_approval") != ""
	if email_required {
		config.Session.Set("reg_id", id)
		config.Session.Set("reg_pw", password)
		config.Session.Set("reg_invite", invite_hash)
		if err := config.Session.Save(); err != nil {
			return return_data, tool.Api_error_general("session save error")
		}
		return Api_register_post_result{Response: tool.Api_status_ok, Next: "email"}, nil
	}
	if approval_required {
		config.Session.Set("submit_id", id)
		config.Session.Set("submit_pw", password)
		config.Session.Set("submit_invite", invite_hash)
		config.Session.Delete("submit_email")
		if err := config.Session.Save(); err != nil {
			return return_data, tool.Api_error_general("session save error")
		}
		return Api_register_post_result{Response: tool.Api_status_ok, Next: "submit"}, nil
	}

	var api_err *tool.Api_error
	if owner_auth {
		api_err = Api_add_user(config, id, password, "", "")
	} else {
		api_err = Api_add_user_invite(config, id, password, "", "", invite_hash)
	}
	if api_err != nil {
		if api_err.Code == "invite error" {
			return return_data, tool.Api_error_general("invite error")
		}
		return return_data, tool.Api_error_general("register error")
	}

	return Api_register_post_result{Response: tool.Api_status_ok, Next: "login"}, nil
}

// Api_register_access_result는 회원가입 화면 접근 가능 여부다.
type Api_register_access_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

// Api_register_access reports why registration is not available for the
// requester. An empty Data means allowed.
func Api_register_access(config tool.Config) Api_register_access_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return Api_register_access_result{Response: tool.Api_status_ok, Data: User_register_access(db, config)}
}
