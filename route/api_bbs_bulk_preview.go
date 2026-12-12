package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

// Bbs_bulk_row is one post of the bulk preview.
type Bbs_bulk_row struct {
	Code      string
	Title     string
	New_title string
	Prefix    string
	Pinned    bool
	Blind     bool
	Exists    bool
	Reason    string
	Move_code string
	Warnings  []string
	Document  string
}

// Bbs_bulk_preview_result is the read-only bulk preview.
type Bbs_bulk_preview_result struct {
	Rows      []Bbs_bulk_row
	Runnable  int
	Skipped   int
	Action    string
	Truncated bool
}

// Api_bbs_bulk_preview lists what the bulk action would change. It writes nothing.
func Api_bbs_bulk_preview(config tool.Config, options Bbs_bulk_options) (Bbs_bulk_preview_result, *tool.Api_error) {
	return_data := Bbs_bulk_preview_result{Rows: []Bbs_bulk_row{}, Action: options.Action}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if api_err := Bbs_bulk_permission_error(db, config, options.Action, options.Set_id); api_err != nil {
		return return_data, api_err
	}
	if api_err := Bbs_bulk_options_validate(db, options); api_err != nil {
		return return_data, api_err
	}

	codes := Bbs_bulk_selected_codes(db, options)
	if len(codes) > bbs_bulk_max_post {
		codes = codes[:bbs_bulk_max_post]
		return_data.Truncated = true
	}
	if options.SelectAll {
		total := 0
		tool.QueryRow_DB(
			db,
			"select count(*) from bbs_data where set_id = ? and set_name = 'title'",
			[]any{&total},
			options.Set_id,
		)
		if total > len(codes) {
			return_data.Truncated = true
		}
	}
	for _, code := range codes {
		return_data.Rows = append(return_data.Rows, Bbs_bulk_row_make(db, config, options, code))
	}
	if options.Action == "move" {
		return_data.Rows = Bbs_bulk_assign_move(db, config, options, return_data.Rows)
	}
	for _, row := range return_data.Rows {
		if row.Reason == "" {
			return_data.Runnable++
		} else {
			return_data.Skipped++
		}
	}

	return return_data, nil
}

// Bbs_bulk_permission_error checks the permission of one bulk action.
func Bbs_bulk_permission_error(db *sql.DB, config tool.Config, action string, set_id string) *tool.Api_error {
	switch action {
	case "move", "close", "open", "rename", "blind", "unblind":
		if !tool.Check_permission(db, "bbs_post_manage", config.IP) {
			return tool.Api_error_require_auth("")
		}
	case "pin", "unpin":
		if !tool.Check_permission(db, "bbs_pin", config.IP) {
			return tool.Api_error_require_auth("")
		}
	case "delete":
		allowed := tool.Check_permission(db, "bbs_delete", config.IP)
		if set_id == report_bbs_id && tool.Check_permission(db, "bbs_manage", config.IP) {
			allowed = true
		}
		if !allowed {
			return tool.Api_error_require_auth("")
		}
	default:
		return tool.Api_error_general("bbs bulk action")
	}

	return nil
}

// Bbs_bulk_assign_move computes target post numbers and move warnings.
func Bbs_bulk_assign_move(db *sql.DB, config tool.Config, options Bbs_bulk_options, rows []Bbs_bulk_row) []Bbs_bulk_row {
	next_code := 1
	last_code := "0"
	tool.QueryRow_DB(
		db,
		"select set_code from bbs_data where set_id = ? and set_name = 'title' order by set_code + 0 desc limit 1",
		[]any{&last_code},
		options.Move_to,
	)
	next_code = tool.Str_to_int(last_code) + 1

	source_type := Bbs_set_value(db, options.Set_id, "bbs_type")
	target_type := Bbs_set_value(db, options.Move_to, "bbs_type")
	target_prefix_list := Bbs_prefix_list(db, options.Move_to)
	target_documents := map[string]bool{}
	document_rows := tool.Query_DB(db, "select set_data from bbs_data where set_id = ? and set_name = 'document'", options.Move_to)
	if document_rows != nil {
		for document_rows.Next() {
			name := ""
			if err := document_rows.Scan(&name); err == nil {
				target_documents[name] = true
			}
		}
		document_rows.Close()
	}

	for index := range rows {
		row := &rows[index]
		if row.Reason != "" {
			continue
		}
		row.Move_code = strconv.Itoa(next_code)
		next_code++

		if source_type != target_type {
			row.Warnings = append(row.Warnings, "bbs bulk warn type")
		}
		if options.Set_id == report_bbs_id || options.Move_to == report_bbs_id ||
			options.Set_id == thread_bbs_id || options.Move_to == thread_bbs_id {
			row.Warnings = append(row.Warnings, "bbs bulk warn special")
		}

		document := ""
		tool.QueryRow_DB(
			db,
			"select set_data from bbs_data where set_name = 'document' and set_id = ? and set_code = ?",
			[]any{&document},
			options.Set_id,
			row.Code,
		)
		row.Document = document
		if document != "" {
			row.Warnings = append(row.Warnings, "bbs bulk warn document")
			if target_documents[document] {
				row.Warnings = append(row.Warnings, "bbs bulk warn document conflict")
			}
		}

		prefix := row.Prefix
		if prefix != "" && prefix != bbs_bulk_closed_prefix && !Bbs_bulk_prefix_allowed(target_prefix_list, prefix) {
			row.Warnings = append(row.Warnings, "bbs bulk warn prefix")
		}
		if !tool.Check_acl(db, options.Move_to, "", "bbs_edit", config.IP) {
			row.Warnings = append(row.Warnings, "bbs bulk warn target acl")
		}

		// 경고가 있으면 bbs_manage 권한 + 경고 확인 체크가 필요하다.
		if len(row.Warnings) > 0 && (!tool.Check_permission(db, "bbs_manage", config.IP) || !options.Ack) {
			row.Reason = "warning"
		}
	}

	return rows
}

// Bbs_bulk_prefix_allowed reports whether prefix exists in a board prefix list.
func Bbs_bulk_prefix_allowed(prefix_list []string, prefix string) bool {
	for _, item := range prefix_list {
		if strings.TrimSpace(item) == prefix {
			return true
		}
	}

	return false
}

// Bbs_bulk_row_make evaluates one post without changing it.
func Bbs_bulk_row_make(db *sql.DB, config tool.Config, options Bbs_bulk_options, code string) Bbs_bulk_row {
	row := Bbs_bulk_row{Code: code}

	title := ""
	if !tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		options.Set_id,
		code,
	) {
		row.Reason = "not exist"
		return row
	}
	row.Exists = true
	row.Title = title
	row.New_title = Bbs_bulk_replace_title(title, options)

	prefix := ""
	tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = 'prefix' and set_id = ? and set_code = ?",
		[]any{&prefix},
		options.Set_id,
		code,
	)
	row.Prefix = prefix
	row.Pinned = Bbs_bulk_value_exists(db, options.Set_id, code, "pinned")
	row.Blind = Bbs_bulk_value_exists(db, options.Set_id, code, "blind")

	switch options.Action {
	case "close":
		if prefix == bbs_bulk_closed_prefix {
			row.Reason = "already"
		}
	case "open":
		if prefix != bbs_bulk_closed_prefix {
			row.Reason = "already"
		}
	case "pin":
		if row.Pinned {
			row.Reason = "already"
		}
	case "unpin":
		if !row.Pinned {
			row.Reason = "already"
		}
	case "blind":
		if row.Blind {
			row.Reason = "already"
		}
	case "unblind":
		if !row.Blind {
			row.Reason = "already"
		}
	case "rename":
		if strings.TrimSpace(row.New_title) == "" {
			row.Reason = "empty title"
		} else if !tool.Do_edit_filter(db, config, row.New_title, row.New_title) {
			row.Reason = "filter"
		} else if row.New_title == title {
			row.Reason = "already"
		}
	}

	return row
}

// Bbs_bulk_value_exists reports whether a flag row (pinned/blind) is set.
func Bbs_bulk_value_exists(db *sql.DB, set_id string, code string, name string) bool {
	value := ""
	exists := tool.QueryRow_DB(
		db,
		"select set_data from bbs_data where set_name = ? and set_id = ? and set_code = ?",
		[]any{&value},
		name,
		set_id,
		code,
	)

	return exists && value == "O"
}
