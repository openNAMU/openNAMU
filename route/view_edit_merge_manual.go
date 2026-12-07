package route

import (
	"opennamu/route/tool"
)

// View_edit_merge_manual opens the normal editor with the merge preview text
// loaded, so the user can edit it manually before saving.
func View_edit_merge_manual(config tool.Config, doc_name string, data string, send string, merge_note string) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}
	if !tool.Do_title_length_check(db, doc_name, "document") {
		return tool.Get_error_page(db, config, "title length")
	}

	if merge_note != "" {
		if send != "" {
			send += " (" + merge_note + ")"
		} else {
			send = "(" + merge_note + ")"
		}
	}

	return View_edit_page(db, config, doc_name, "", data, send, "", "")
}
