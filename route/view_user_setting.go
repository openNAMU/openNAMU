package route

import (
	"database/sql"
	"net/url"

	"opennamu/route/tool"
)

func View_user_setting(config tool.Config, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	language_list := User_language_list(db)
	skin_options := func(current string) string {
		if current == "" {
			current = "default"
		}
		skin_list := tool.Get_skin_list(current, true)
		if !tool.Arr_in_str(skin_list, current) {
			skin_list = append([]string{current}, skin_list...)
		}
		options := ""
		for _, skin := range skin_list {
			options += User_option(user_choice{skin, skin}, current)
		}
		return options
	}
	language_options := func(current string) string {
		if current == "" {
			current = "default"
		}
		options := ""
		for _, language := range language_list {
			options += User_option(language, current)
		}
		return options
	}

	if tool.IP_or_user(config.IP) {
		if values != nil {
			if values.Has("skin") {
				skin := values.Get("skin")
				if tool.Arr_in_str(tool.Get_skin_list("", true), skin) {
					config.Session.Set("skin", skin)
				}
			}
			if values.Has("lang") {
				for _, language := range language_list {
					if language.value == values.Get("lang") {
						config.Session.Set("lang", language.value)
						break
					}
				}
			}
			_ = config.Session.Save()
			return tool.Get_redirect("/change")
		}

		current_skin, _ := config.Session.Get("skin").(string)
		current_language, _ := config.Session.Get("lang").(string)
		body := `<form method="post"><div id="opennamu_get_user_info">` + tool.HTML_escape(config.IP) + `</div><hr class="main_hr"><h2>` + tool.Get_language(db, "main", true) + `</h2>`
		body += `<label for="skin">` + tool.Get_language(db, "skin", true) + `</label><hr class="main_hr"><select id="skin" name="skin">` + skin_options(current_skin) + `</select><hr class="main_hr">`
		body += `<a href="/change/skin_set">(` + tool.Get_language(db, "skin_set", true) + `)</a> <a href="/change/skin_set/main">(` + tool.Get_language(db, "main_skin_set", true) + `)</a><hr class="main_hr">`
		body += `<label for="lang">` + tool.Get_language(db, "language", true) + `</label><hr class="main_hr"><select id="lang" name="lang">` + language_options(current_language) + `</select><hr class="main_hr"><button type="submit">` + tool.Get_language(db, "save", true) + `</button>` + tool.Get_http_warning(db) + `</form>`
		return User_form_page(db, config, tool.Get_language(db, "user_setting", true), body)
	}

	if values != nil {
		api_data := Api_user_setting_post(config, values)
		if api_data != nil && api_data.Status == tool.Api_status_require_auth {
			return tool.Get_error_page(db, config, "auth")
		}
		if api_data != nil {
			error_name := api_data.Code
			if error_name == "" {
				error_name = "error"
			}
			return tool.Get_error_page(db, config, error_name)
		}
		return tool.Get_redirect("/change")
	}
	current_online_status := User_value(db, config.IP, "online_status")
	if current_online_status != "on" {
		current_online_status = ""
	}

	current_skin := User_value(db, config.IP, "skin")
	current_language := User_value(db, config.IP, "lang")
	current_title := User_value(db, config.IP, "user_title")
	profile_image := User_value(db, config.IP, "profile_image")
	user_name := User_value(db, config.IP, "user_name")
	if user_name == "" {
		user_name = config.IP
	}
	email := User_value(db, config.IP, "email")
	if email == "" {
		email = "-"
	}
	random_key := User_value(db, config.IP, "random_key")
	if random_key == "" {
		random_key = "-"
	}
	twofa := User_value(db, config.IP, "2fa")
	twofa_password := "2fa_password"
	if User_value(db, config.IP, "2fa_pw") != "" {
		twofa_password = "2fa_password_change"
	}
	online_status_options := User_option(user_choice{"", tool.Get_language(db, "online_status_private", true)}, current_online_status)
	online_status_options += User_option(user_choice{"on", tool.Get_language(db, "online_status_public", true)}, current_online_status)

	title_options := ""
	for _, choice := range User_title_list(db, config.IP) {
		title_options += User_option(choice, current_title)
	}
	twofa_options := User_option(user_choice{"", tool.Get_language(db, "off", true)}, twofa)
	twofa_options += User_option(user_choice{"on", tool.Get_language(db, "password", true)}, twofa)
	twofa_options += User_option(user_choice{"email", tool.Get_language(db, "email", true)}, twofa)
	body := `<form method="post"><div id="opennamu_get_user_info">` + tool.HTML_escape(config.IP) + `</div><hr class="main_hr">`
	body += `<div><a href="/change/pw">(` + tool.Get_language(db, "password_change", true) + `)</a> <a href="/bot_key">(` + tool.Get_language(db, "bot_key", true) + `)</a></div><hr class="main_hr">`
	body += `<div><span>` + tool.Get_language(db, "email", true) + ` : ` + tool.HTML_escape(email) + `</span></div><hr class="main_hr"><div><a href="/change/email">(` + tool.Get_language(db, "email_change", true) + `)</a></div><hr class="main_hr"><div><a href="/change/email/delete">(` + tool.Get_language(db, "email_delete", true) + `)</a></div><hr class="main_hr">`
	body += `<div><span>` + tool.Get_language(db, "password_instead_key", true) + ` : ` + tool.HTML_escape(random_key) + `</span></div><hr class="main_hr"><div><a href="/change/key">(` + tool.Get_language(db, "key_change", true) + `)</a></div><hr class="main_hr"><div><a href="/change/key/delete">(` + tool.Get_language(db, "key_delete", true) + `)</a></div><hr class="main_hr"><h2>` + tool.Get_language(db, "main", true) + `</h2>`
	body += `<div><a href="/change/head">(` + tool.Get_language(db, "user_head", false) + `)</a></div><hr class="main_hr"><div><a href="/change/top_menu">(` + tool.Get_language(db, "user_added_menu", true) + `)</a></div><hr class="main_hr"><label for="skin">` + tool.Get_language(db, "skin", true) + `</label><hr class="main_hr"><div><select id="skin" name="skin">` + skin_options(current_skin) + `</select></div><hr class="main_hr">`
	body += `<div><a href="/change/skin_set">(` + tool.Get_language(db, "skin_set", true) + `)</a></div><hr class="main_hr"><div><a href="/change/skin_set/main">(` + tool.Get_language(db, "main_skin_set", true) + `)</a></div><hr class="main_hr"><label for="lang">` + tool.Get_language(db, "language", true) + `</label><hr class="main_hr"><div><select id="lang" name="lang">` + language_options(current_language) + `</select></div><hr class="main_hr"><label for="user_title">` + tool.Get_language(db, "user_title", true) + `</label><hr class="main_hr"><div><select id="user_title" name="user_title">` + title_options + `</select></div><hr class="main_hr"><h2><label for="2fa">` + tool.Get_language(db, "2fa", true) + `</label></h2><div><select id="2fa" name="2fa">` + twofa_options + `</select></div><hr class="main_hr"><div><label for="2fa_pw">` + tool.Get_language(db, twofa_password, true) + `</label><input id="2fa_pw" type="password" name="2fa_pw"></div><hr class="main_hr"><h2>` + tool.Get_language(db, "main_user_name", true) + `</h2><div><a href="/change/user_name">(` + tool.Get_language(db, "change_user_name", true) + `)</a></div><hr class="main_hr">`
	body += `<h2><label for="profile_image">` + tool.Get_language(db, "profile_image", true) + `</label></h2><div><input id="profile_image" name="profile_image" value="` + tool.HTML_escape(profile_image) + `" placeholder="file_name.png"></div><div>` + tool.Get_language(db, "profile_image_help", true) + `</div><hr class="main_hr">`
	body += `<label for="online_status">` + tool.Get_language(db, "online_status", true) + `</label><hr class="main_hr"><div><select id="online_status" name="online_status">` + online_status_options + `</select></div><hr class="main_hr">`
	body += `<div>` + tool.Get_language(db, "user_name", true) + ` : ` + tool.HTML_escape(user_name) + `</div><hr class="main_hr"><h2><label for="sub_user_name">` + tool.Get_language(db, "sub_user_name", true) + `</label></h2><div><input id="sub_user_name" name="sub_user_name" value="` + tool.HTML_escape(User_value(db, config.IP, "sub_user_name")) + `"></div><hr class="main_hr"><div><button type="submit">` + tool.Get_language(db, "save", true) + `</button></div>` + tool.Get_http_warning(db) + `</form>`
	oauth_html := ""
	for _, provider := range Oauth_provider_ids() {
		linked_login := User_value(db, config.IP, "oauth_"+provider+"_login")
		if !Oauth_provider_configured(db, provider) && linked_login == "" {
			continue
		}
		provider_name := tool.Get_language(db, "oauth_provider_"+provider, true)
		oauth_html += `<h3>` + provider_name + `</h3>`
		if linked_login != "" {
			oauth_html += `<div>` + tool.Get_language(db, "oauth_linked", true) + ` : ` + tool.HTML_escape(linked_login) + `</div><hr class="main_hr">`
			oauth_html += `<form method="post" action="/login/` + provider + `/unlink"><button type="submit">` + provider_name + ` ` + tool.Get_language(db, "oauth_unlink", true) + `</button></form>`
		} else {
			oauth_html += `<div>` + tool.Get_language(db, "oauth_status_not_linked", true) + `</div><hr class="main_hr"><a href="/login/` + provider + `/link">` + provider_name + ` ` + tool.Get_language(db, "oauth_link", true) + `</a>`
		}
	}
	if oauth_html != "" {
		body += `<h2>` + tool.Get_language(db, "oauth", true) + `</h2>` + oauth_html
	}
	return User_form_page(db, config, tool.Get_language(db, "user_setting", true), body)
}

type user_choice struct {
	value string
	label string
}

func User_title_list(db *sql.DB, user_name string) []user_choice {
	choice_list := []user_choice{
		{tool.User_title_value_default, tool.Get_language(db, "default", true)},
		{tool.User_title_value_newbie, tool.User_title_value_newbie + " newbie"},
	}
	challenge_list := []struct {
		name  string
		value string
		label string
	}{
		{"challenge_first_contribute", tool.User_title_value_first_contribute, tool.User_title_value_first_contribute + " first_contribute"},
		{"challenge_tenth_contribute", tool.User_title_value_tenth_contribute, tool.User_title_value_tenth_contribute + " tenth_contribute"},
		{"challenge_hundredth_contribute", tool.User_title_value_hundredth_contribute, tool.User_title_value_hundredth_contribute + " hundredth_contribute"},
		{"challenge_thousandth_contribute", tool.User_title_value_thousandth_contribute, tool.User_title_value_thousandth_contribute + " thousandth_contribute"},
		{"challenge_first_discussion", tool.User_title_value_first_discussion, tool.User_title_value_first_discussion + " first_discussion"},
		{"challenge_tenth_discussion", tool.User_title_value_tenth_discussion, tool.User_title_value_tenth_discussion + " tenth_discussion"},
		{"challenge_hundredth_discussion", tool.User_title_value_hundredth_discussion, tool.User_title_value_hundredth_discussion + " hundredth_discussion"},
		{"challenge_thousandth_discussion", tool.User_title_value_thousandth_discussion, tool.User_title_value_thousandth_discussion + " thousandth_discussion"},
	}
	for _, challenge := range challenge_list {
		if User_value(db, user_name, challenge.name) != "" {
			choice_list = append(choice_list, user_choice{challenge.value, challenge.label})
		}
	}
	if User_value(db, user_name, "challenge_admin") != "" {
		choice_list = append(choice_list, user_choice{tool.User_title_value_before_admin, tool.User_title_value_before_admin + " before_admin"})
	}
	if tool.Check_permission(db, "treat_as_admin", user_name) {
		choice_list = append(choice_list, user_choice{tool.User_title_value_admin, tool.User_title_value_admin + " admin"})
	}
	if tool.Get_user_set_exists(db, user_name, "get_🥚") {
		choice_list = append(choice_list, user_choice{tool.User_title_value_easter_egg, tool.User_title_value_easter_egg + " easter_egg"})
	}
	for _, custom_title := range tool.Custom_title_eligible_list(db, user_name) {
		choice_list = append(choice_list, user_choice{custom_title.Label, custom_title.Label})
	}
	return choice_list
}

func User_language_list(db *sql.DB) []user_choice {
	choice_list := []user_choice{{"default", tool.Get_language(db, "default", true)}}
	set_list := tool.Get_init_set_list("language")
	if language_set, ok := set_list["language"]; ok {
		if language_list, ok := language_set["list"].([]string); ok {
			for _, language := range language_list {
				choice_list = append(choice_list, user_choice{language, language})
			}
		}
	}
	return choice_list
}

func User_option(choice user_choice, current string) string {
	selected := ""
	if choice.value == current {
		selected = ` selected="selected"`
	}
	return `<option value="` + tool.HTML_escape(choice.value) + `"` + selected + `>` + tool.HTML_escape(choice.label) + `</option>`
}
