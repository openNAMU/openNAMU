package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Move_bbs_index_update(db *sql.DB, doc_name string) {
	rows := tool.Query_DB(
		db,
		"select distinct set_id, set_code from bbs_data where (set_id = '0' and set_name = 'title' and set_data = ?) or (set_id = ? and set_name in ('document', 'tag') and set_data = ?)",
		doc_name,
		thread_bbs_id,
		doc_name,
	)

	set_list := [][2]string{}
	for rows.Next() {
		set_data := [2]string{}
		if rows.Scan(&set_data[0], &set_data[1]) == nil {
			set_list = append(set_list, set_data)
		}
	}
	rows.Close()

	for _, set_data := range set_list {
		tool.Search_bbs_index_update(db, set_data[0], set_data[1])
	}
}

// Api_edit_move_all_result는 문서 일괄 이동 결과다.
type Api_edit_move_all_result struct {
	Response    tool.Api_status `json:"response"`
	Moved_count int             `json:"data"`
}

func Api_edit_move_all_post(config tool.Config, source string, target string, match_type string, send string) (Api_edit_move_all_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_edit_move_all_result{}
	if !tool.Check_permission(db, "document_move_manage", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}
	documents := Move_all_documents(db, source, target, match_type)
	if len(documents) == 0 {
		return return_data, tool.Api_error_general("move error")
	}

	target_list := map[string]bool{}
	for _, document := range documents {
		if tool.Edit_request_pending_exists(db, document.old_name) || tool.Edit_request_pending_exists(db, document.new_name) {
			return return_data, tool.Api_error_general("edit request pending")
		}
		if !tool.Check_acl(db, document.old_name, "", "document_move", config.IP) || !tool.Check_acl(db, document.new_name, "", "document_move", config.IP) {
			return return_data, tool.Api_error_require_auth("")
		}
		if document.old_name == document.new_name || strings.ContainsAny(document.new_name, "\r\n") || tool.Get_len(document.new_name) > 256 {
			return return_data, tool.Api_error_general("invalid document")
		}
		if !tool.Do_title_length_check(db, document.new_name, "document") {
			return return_data, tool.Api_error_general("title length")
		}
		if target_list[document.new_name] {
			return return_data, tool.Api_error_general("document already exist")
		}
		target_list[document.new_name] = true

		target_exists, target_history_only := Move_document_exists(db, document.new_name)
		if target_exists {
			if target_history_only {
				return return_data, tool.Api_error_general("document history exist")
			}
			return return_data, tool.Api_error_general("document already exist")
		}
		if Move_document_settings_exists(db, document.new_name) {
			return return_data, tool.Api_error_general("move error")
		}
	}

	for index := range documents {
		documents[index].data = Move_data_value(db, documents[index].old_name)
	}

	date := tool.Get_time()
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		for _, document := range documents {
			Move_document_normal_data(tx, document.old_name, document.new_name)
			Move_topic_normal(tx, document.old_name, document.new_name)
			Move_data_set_normal(tx, document.old_name, document.new_name)
			type_check := "<a>" + tool.HTML_escape(document.old_name) + "</a> → <a>" + tool.HTML_escape(document.new_name) + "</a>"
			tool.Do_add_history(tx, document.new_name, document.data, date, config.IP, send, "0", "move", type_check)
		}
		return nil
	}); err != nil {
		return return_data, tool.Api_error_general("move error")
	}

	for _, document := range documents {
		tool.Search_index_sync(db, document.old_name)
		tool.Search_index_sync(db, document.new_name)
		Move_bbs_index_update(db, document.new_name)
	}
	_ = tool.Search_bbs_index_mark_rebuild()

	return_data.Response = tool.Api_status_ok
	return_data.Moved_count = len(documents)
	return return_data, nil
}
