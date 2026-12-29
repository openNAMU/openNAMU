package route

import "opennamu/route/tool"

func View_bbs_edit_post(config tool.Config, set_id string, set_code string, comment_code string, title string, data string, prefix string, tags string, captcha string, document_data string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return tool.Get_error_page(db, config, "recaptcha")
	}

	document := ""
	if document_data != "" {
		decoded, err := tool.Get_base64_decode(document_data)
		if err != nil || set_id != thread_bbs_id || set_code != "" || comment_code != "" {
			return tool.Get_redirect("/bbs/main")
		}
		document = decoded
	}

	api_data := Api_bbs_w_edit_post(config, set_id, set_code, comment_code, title, data, prefix, tags, document)
	response := api_data.Response

	if response == tool.Api_status_ok {
		new_code := api_data.Data
		target := "/bbs/w/" + tool.Url_parser(set_id) + "/" + tool.Url_parser(new_code)
		if comment_code != "" {
			target += "#" + tool.Url_parser(comment_code)
		}

		return tool.Get_redirect(target)
	}

	if response == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}

	if response == tool.Api_status_not_exist {
		return tool.Get_redirect("/bbs/main")
	}

	error_name := api_data.Data
	if error_name == "empty data" {
		return tool.Get_redirect("/bbs/in/" + tool.Url_parser(set_id))
	}
	if error_name == "" {
		error_name = "error"
	}

	return tool.Get_error_page(db, config, error_name)
}
