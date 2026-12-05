package route

import "opennamu/route/tool"

// Api_login_register_result는 회원가입 검증 결과다.
type Api_login_register_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
	Ban_type string          `json:"ban_type,omitempty"`
}

func Api_login_register(config tool.Config, id string, password string, password_check string) Api_login_register_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_login_register_result{}
	error_name := User_register_validate(db, config, id, password, password_check)
	if error_name != "" {
		return_data.Response = tool.Api_status_error
		return_data.Data = error_name
		if error_name == "ban" {
			return_data.Ban_type = tool.Get_user_auth(db, config.IP)
		}
		return return_data
	}
	invite_error, _ := User_register_invite(db, config, "")
	if invite_error != "" {
		return_data.Response = tool.Api_status_error
		return_data.Data = invite_error
		return return_data
	}

	if api_err := Api_add_user(config, id, password, "", ""); api_err != nil {
		return_data.Response = tool.Api_status_error
		return_data.Data = api_err.Code
		return return_data
	}
	return_data.Response = tool.Api_status_ok

	return return_data
}
