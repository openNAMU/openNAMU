package route

import (
	"opennamu/route/tool"
)

func View_edit_post(config tool.Config, doc_name string, data string, send string, agree string, captcha string, expected_revision string, merge_note string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return tool.Get_error_page(db, config, "recaptcha")
	}

	result, api_err := Api_edit_post_with_merge(config, doc_name, data, send, agree, expected_revision, merge_note)
	if api_err != nil {
		return tool.Get_error_page(db, config, api_err.Code)
	}

	if result.Saved {
		return tool.Get_redirect("/w/" + tool.Url_parser(doc_name))
	}
	if result.Merged {
		return View_edit_merge(db, config, doc_name, result, send)
	}
	return View_edit_conflict(db, config, doc_name, result, send)
}
