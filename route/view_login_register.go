package route

import (
	"opennamu/route/tool"
)

func View_login_register(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if error_name := Api_register_access(config).Data; error_name != "" {
		return tool.Get_error_page(db, config, error_name)
	}

	contract := tool.Get_setting_value(db, "contract", "", "")

	if contract != "" {
		contract += `<hr class="main_hr">`
	}

	password_length_limit := tool.Get_setting_value(db, "password_min_length", "", "")

	if password_length_limit != "" {
		password_length_limit = " (" + tool.Get_language(db, "password_min_length", true) + " : " + password_length_limit + ")"
	}

	invite_input := `<hr class="main_hr">`
	if tool.Invite_required(db) && !tool.Check_permission(db, "user_manage", config.IP) {
		invite_input += `<input id="register_invite" aria-label="` + tool.Get_language(db, "invite", true) + `" class="__ON_INPUT__" placeholder="` + tool.Get_language(db, "invite", true) + `" name="invite" type="text"><hr class="main_hr">`
	}

	return tool.Get_template(
		db,
		config,
		tool.Get_language(db, "register", true),
		`<form method="post">
            `+contract+`

            <input id="register_id" aria-label="`+tool.Get_language(db, "id", true)+`" class="__ON_INPUT__" placeholder="`+tool.Get_language(db, "id", true)+`" name="id" type="text">
            <hr class="main_hr">

            <input id="register_password" aria-label="`+tool.Get_language(db, "password", true)+`" class="__ON_INPUT__" placeholder="`+tool.Get_language(db, "password", true)+`" name="password" type="password">`+password_length_limit+`
            <hr class="main_hr">

            <input id="register_password_check" aria-label="`+tool.Get_language(db, "password_confirm", true)+`" class="__ON_INPUT__" placeholder="`+tool.Get_language(db, "password_confirm", true)+`" name="password_check" type="password">
            `+invite_input+`

            `+tool.Get_captcha_ui(db, config)+`

            <button class="__ON_BUTTON__" type="submit">`+tool.Get_language(db, "save", true)+`</button>

            `+tool.Get_http_warning(db)+`
        </form>`,
		[]any{},
		[][]any{
			{"user", tool.Get_language(db, "return", true)},
		},
		map[string]string{},
	)
}
