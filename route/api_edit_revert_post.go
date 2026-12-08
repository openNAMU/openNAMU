package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

func Api_edit_revert_post(config tool.Config, doc_name string, rev string, send string, agree string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Do_edit_slow_check(db, config, "edit") {
		return tool.Api_error_general("slow edit limit")
	}

	return Edit_revert_apply_with_db(db, config, doc_name, rev, send, agree)
}

// Edit_revert_apply restores one document to a revision. Bulk operators that
// already authorized the request once use this instead of the per-document
// slow edit check.
func Edit_revert_apply(config tool.Config, doc_name string, rev string, send string, agree string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return Edit_revert_apply_with_db(db, config, doc_name, rev, send, agree)
}

func Edit_revert_apply_with_db(db *sql.DB, config tool.Config, doc_name string, rev string, send string, agree string) *tool.Api_error {
	if tool.Edit_request_pending_exists(db, doc_name) {
		return tool.Api_error_general("edit request pending")
	}

	data := ""
	hide := ""
	exist := tool.QueryRow_DB(
		db,
		"select data, hide from history where title = ? and id = ?",
		[]any{&data, &hide},
		doc_name,
		rev,
	)

	data = strings.ReplaceAll(data, "\r", "")
	data = tool.Do_edit_replace(db, data)
	if !exist {
		return tool.Api_error_not_exist("")
	} else if hide != "" && !tool.Check_permission(db, "hidel", config.IP) {
		return tool.Api_error_require_auth("")
	} else if !tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if error_name := Edit_post_content_validation_error(db, config, doc_name, data, send, agree); error_name != "" {
		return tool.Api_error_general(error_name)
	}

	// The revert (content commit) and its backlink index update are one critical
	// section. The common mutex keeps a concurrent edit from committing between
	// saving content and writing backlinks (no nested locking — holder owns all).
	backlink_mutex.Lock()
	defer backlink_mutex.Unlock()

	var old_data string
	old_exist := tool.QueryRow_DB(
		db,
		"select data from data where title = ?",
		[]any{&old_data},
		doc_name,
	)

	length := tool.Get_edit_length_diff(old_data, data)
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if old_exist {
			if _, err := tx.Exec(tool.DB_change("update data set data = ? where title = ?"), data, doc_name); err != nil {
				return err
			}
		} else if _, err := tx.Exec(tool.DB_change("insert into data (title, data) values (?, ?)"), doc_name, data); err != nil {
			return err
		}
		tool.Do_add_history(tx, doc_name, data, tool.Get_time(), config.IP, send, length, "revert", "r"+rev)
		return nil
	}); err != nil {
		panic(err)
	}
	tool.Search_index_sync(db, doc_name)

	markup.Get_render(db, doc_name, data, "backlink")

	return nil
}
