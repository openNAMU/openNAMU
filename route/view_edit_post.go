package route

import (
	"opennamu/route/tool"
)

func View_edit_post(config tool.Config, doc_name string, data string, send string, agree string, captcha string, expected_revision string, merge_note string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return tool.Get_error_page(db, config, "recaptcha")
	}

	if tool.Edit_request_pending_exists(db, doc_name) {
		return tool.Get_redirect("/edit_request_from/" + tool.Url_parser(doc_name))
	}

	current_rev := tool.Get_document_revision(db, doc_name)
	can_edit := tool.Check_acl(db, doc_name, "", "document_edit", config.IP)
	can_make := current_rev == "0" && tool.Check_acl(db, doc_name, "", "document_make_acl", config.IP)

	if !can_edit && !can_make {
		if !tool.Check_permission(db, "edit_request", config.IP) {
			return tool.Get_error_page(db, config, "auth")
		}
		if api_err := Api_edit_request_create(config, doc_name, data, send, agree, expected_revision); api_err != nil {
			switch api_err.Status {
			case tool.Api_status_require_auth:
				return tool.Get_error_page(db, config, "auth")
			}
			switch api_err.Code {
			case "already requested":
				return tool.Get_error_page(db, config, "edit_request_already")
			case "edit request pending":
				return tool.Get_redirect("/edit_request_from/" + tool.Url_parser(doc_name))
			}
			return tool.Get_error_page(db, config, api_err.Code)
		}
		return tool.Get_redirect("/edit_request_from/" + tool.Url_parser(doc_name))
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
