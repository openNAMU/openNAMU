package route

import (
	"strconv"

	"opennamu/route/tool"
)

const user_revert_preview_limit = 200

// Api_user_revert_run_row is one executed or skipped document.
type Api_user_revert_run_row struct {
	Title      string
	Target_rev string
	Reason     string
}

// Api_user_revert_result is the summary of one bulk revert batch.
type Api_user_revert_result struct {
	Reverted  []string
	Skipped   []Api_user_revert_run_row
	Failed    []Api_user_revert_run_row
	Processed int
	Done      int
	Total     int
	More      bool
	Cursor    string
	Stopped   bool
}

// Api_user_revert_post reverts the documents of one batch. Large targets are
// executed batch by batch through Cursor instead of one long request.
func Api_user_revert_post(config tool.Config, options User_revert_options) (Api_user_revert_result, *tool.Api_error) {
	return_data := Api_user_revert_result{Reverted: []string{}, Skipped: []Api_user_revert_run_row{}, Failed: []Api_user_revert_run_row{}}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_manage", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}
	if api_err := User_revert_options_validate(options, true); api_err != nil {
		return return_data, api_err
	}

	want := options.BatchSize
	if options.MaxDocs > 0 {
		remaining := options.MaxDocs - options.Done
		if remaining <= 0 {
			return_data.More = false
			return return_data, nil
		}
		if want > remaining {
			want = remaining
		}
	}
	scan, api_err := User_revert_scan(db, config, options, want, true)
	if api_err != nil {
		return return_data, api_err
	}

	return_data.Total = scan.Total
	return_data.More = scan.More
	return_data.Cursor = scan.Cursor
	for _, row := range scan.Rows {
		if row.Reason == "acl stop" {
			return_data.Stopped = true
			return_data.More = false
			break
		}
		if row.Reason != "" {
			return_data.Skipped = append(return_data.Skipped, Api_user_revert_run_row{Title: row.Title, Target_rev: row.Target_rev, Reason: row.Reason})
			continue
		}

		revert_err := Edit_revert_apply_with_db(db, config, row.Title, row.Target_rev, options.Send, "y")
		if revert_err != nil {
			return_data.Failed = append(return_data.Failed, Api_user_revert_run_row{Title: row.Title, Target_rev: row.Target_rev, Reason: revert_err.Error()})
			continue
		}
		return_data.Reverted = append(return_data.Reverted, row.Title)
		return_data.Processed++
	}

	return_data.Done = options.Done + len(scan.Rows)

	if len(return_data.Reverted) > 0 {
		tool.Do_insert_auth_history(db, config.IP, "user revert "+options.User+" ("+strconv.Itoa(len(return_data.Reverted))+")")
	}

	return return_data, nil
}
