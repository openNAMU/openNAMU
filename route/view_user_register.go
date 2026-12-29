package route

import (
	"database/sql"
	"opennamu/route/tool"
)

func User_register_access(db *sql.DB, config tool.Config) string {
	owner_auth := tool.Check_permission(db, "user_manage", config.IP)
	if !owner_auth && !tool.IP_or_user(config.IP) {
		return "login user"
	}
	if !owner_auth && User_other(db, "reg") == "on" {
		return "register disabled"
	}
	if !tool.Get_auth_info(db, config.IP)["register_available"] {
		return "ban"
	}
	return ""
}

func User_register_validate(db *sql.DB, config tool.Config, id string, password string, password_check string) string {
	if error_name := User_register_access(db, config); error_name != "" {
		return error_name
	}
	if password != password_check {
		return "password error"
	}
	if password == "" {
		return "empty password"
	}
	if id == password {
		return "password same as id"
	}
	password_length_limit := tool.Get_setting_value(db, "password_min_length", "", "0")
	if tool.Get_len(password) < tool.Str_to_int(password_length_limit) {
		return "password too short"
	}
	if !tool.Get_user_name_check(db, id) {
		return "user name error"
	}
	return ""
}

func User_register_invite(db *sql.DB, config tool.Config, invite string) (string, string) {
	if !tool.Invite_required(db) || tool.Check_permission(db, "user_manage", config.IP) {
		return "", ""
	}

	invite_hash := tool.Invite_hash(invite)
	if !tool.Invite_valid(db, invite_hash) {
		return "invite error", ""
	}

	return "", invite_hash
}

func View_user_register_post(config tool.Config, id string, password string, password_check string, captcha string, invite string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	result, api_err := Api_register_post(config, id, password, password_check, captcha, invite)
	if api_err != nil {
		return tool.Get_error_page(db, config, api_err.Code)
	}

	switch result.Next {
	case "email":
		return tool.Get_redirect("/register/email")
	case "submit":
		return tool.Get_redirect("/register/submit")
	}

	return tool.Get_redirect("/login")
}

func User_other(db *sql.DB, name string) string {
	return tool.Get_setting_value(db, name, "", "")
}
