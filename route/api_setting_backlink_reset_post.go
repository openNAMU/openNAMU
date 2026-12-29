package route

import (
	"database/sql"
	"sync"
	"time"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

var (
	rebuildStateLock sync.Mutex
	rebuildRunning   bool
)

type backlink_backup_row struct {
	link     string
	title    string
	row_type string
	data     string
}

type backlink_backup struct {
	rows        map[string][]backlink_backup_row
	link_counts map[string]string
}

func Try_start_rebuild() bool {
	rebuildStateLock.Lock()
	defer rebuildStateLock.Unlock()
	if rebuildRunning {
		return false
	}
	rebuildRunning = true
	return true
}

func Finish_rebuild() {
	rebuildStateLock.Lock()
	defer rebuildStateLock.Unlock()
	rebuildRunning = false
}

func Take_backlink_backup(db *sql.DB) (*backlink_backup, error) {
	backup := &backlink_backup{
		rows:        make(map[string][]backlink_backup_row),
		link_counts: make(map[string]string),
	}
	err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		candidates, err := tx.Query(tool.DB_change("select link, title, type, data from back where type != 'cat_manual'"))
		if err != nil {
			return err
		}
		defer candidates.Close()
		for candidates.Next() {
			var row backlink_backup_row
			if err := candidates.Scan(&row.link, &row.title, &row.row_type, &row.data); err != nil {
				return err
			}
			backup.rows[row.link] = append(backup.rows[row.link], row)
		}

		if err := candidates.Err(); err != nil {
			return err
		}

		lc_rows, err := tx.Query(tool.DB_change("select doc_name, set_data from data_set where set_name = 'link_count'"))
		if err != nil {
			return err
		}
		defer lc_rows.Close()
		for lc_rows.Next() {
			doc_name := ""
			set_data := ""
			if err := lc_rows.Scan(&doc_name, &set_data); err != nil {
				return err
			}
			backup.link_counts[doc_name] = set_data
		}

		if err := lc_rows.Err(); err != nil {
			return err
		}

		if _, err := tx.Exec(tool.DB_change("delete from back where type != 'cat_manual'")); err != nil {
			return err
		}
		_, err = tx.Exec(tool.DB_change("delete from data_set where set_name = 'link_count'"))
		return err
	})
	if err != nil {
		return nil, err
	}
	return backup, nil
}

func Restore_backlink_backup(db *sql.DB, doc_name string, backup *backlink_backup) error {
	return tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(tool.DB_change("delete from back where "+tool.Exact_binary_eq("link")+" and type != 'cat_manual'"), doc_name); err != nil {
			return err
		}
		if _, err := tx.Exec(tool.DB_change("delete from data_set where "+tool.Exact_binary_eq("doc_name")+" and set_name = 'link_count'"), doc_name); err != nil {
			return err
		}
		for _, row := range backup.rows[doc_name] {
			if _, err := tx.Exec(
				tool.DB_change("insert into back (link, title, type, data) values (?, ?, ?, ?)"),
				doc_name,
				row.title,
				row.row_type,
				row.data,
			); err != nil {
				return err
			}
		}
		if link_count, ok := backup.link_counts[doc_name]; ok {
			if _, err := tx.Exec(
				tool.DB_change("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', 'link_count', ?)"),
				doc_name,
				link_count,
			); err != nil {
				return err
			}
		}
		return nil
	})
}

type Api_setting_backlink_reset_result struct {
	Response       tool.Api_status `json:"response"`
	Document_total int             `json:"document_total"`
	Document_count int             `json:"document_count"`
	Error_count    int             `json:"error_count"`
}

func Api_setting_backlink_reset_post(config tool.Config) (Api_setting_backlink_reset_result, *tool.Api_error) {
	return Api_setting_backlink_reset_post_internal(config, "")
}

func Api_setting_backlink_reset_post_internal(config tool.Config, load string) (return_data Api_setting_backlink_reset_result, api_err *tool.Api_error) {

	defer func() {
		if recovered := recover(); recovered != nil {
			if tool.DB_busy_error(recovered) {
				return_data = Api_setting_backlink_reset_result{Response: tool.Api_status_error}
				api_err = tool.Api_error_general("busy")
				return
			}
			panic(recovered)
		}
	}()
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	return_data = Api_setting_backlink_reset_result{}
	if !tool.Check_permission(db, "setting_backlink", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	if !Try_start_rebuild() {
		return Api_setting_backlink_reset_result{Response: tool.Api_status_partial_failure}, nil
	}
	defer Finish_rebuild()

	backlink_mutex.Lock()
	defer backlink_mutex.Unlock()

	total_count := 0
	tool.Query_row_DB(db, "select count(*) from data", []any{&total_count})

	all_titles := []string{}
	page := 0
	for {
		rows := tool.Query_DB(db, "select title from data order by title limit ?, 50", page*50)
		title_list := []string{}
		for rows.Next() {
			doc_name := ""
			if err := rows.Scan(&doc_name); err != nil {
				rows.Close()
				return return_data, tool.Api_error_general("")
			}
			title_list = append(title_list, doc_name)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return return_data, tool.Api_error_general("")
		}
		rows.Close()

		all_titles = append(all_titles, title_list...)
		if len(title_list) < 50 {
			break
		}
		page++
	}

	backup, err := Take_backlink_backup(db)
	if err != nil {
		return return_data, tool.Api_error_general("")
	}

	document_count := 0
	error_count := 0
	failed_docs := []string{}
	delay := map[string]time.Duration{
		"normal": 10 * time.Millisecond,
		"slow":   100 * time.Millisecond,
	}[load]

	for _, doc_name := range all_titles {
		raw_data := Api_w_raw(config, doc_name, "", "")
		if raw_data.Response != tool.Api_status_ok || raw_data.Data == nil {
			error_count++
			failed_docs = append(failed_docs, doc_name)
			continue
		}
		document_data := raw_data.Data_string()
		parameter_data := map[string]any{}
		parameter_data["__opennamu_skin_set"] = Get_render_setting_parameter(db, config)
		markup.Get_render(db, doc_name, document_data, "backlink", parameter_data)
		document_count++
		if delay > 0 {
			time.Sleep(delay)
		}
	}

	backup_err := false

	for _, doc_name := range failed_docs {
		var exists int
		tool.Query_row_DB(db,
			"select count(*) from data where title = ?",
			[]any{&exists}, doc_name)
		if exists == 0 {
			continue
		}
		if err := Restore_backlink_backup(db, doc_name, backup); err != nil {
			backup_err = true
		}
	}

	if backup_err {
		return return_data, tool.Api_error_general("")
	} else if total_count == 0 {

		return_data.Response = tool.Api_status_ok
	} else if error_count == 0 {
		return_data.Response = tool.Api_status_ok
	} else if document_count == 0 {

		return_data.Response = tool.Api_status_failure
	} else {
		return_data.Response = tool.Api_status_partial_failure
	}
	return_data.Document_total = total_count
	return_data.Document_count = document_count
	return_data.Error_count = error_count

	return return_data, nil
}
