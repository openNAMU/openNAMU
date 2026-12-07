package route

import "opennamu/route/tool"

// Api_user_revert_counts summarizes why documents would be skipped.
type Api_user_revert_counts struct {
	Conflict int
	Deleted  int
	Acl      int
	Hidden   int
	Created  int
	Same     int
}

// Api_user_revert_preview_result is a read-only list of bulk revert targets.
type Api_user_revert_preview_result struct {
	Rows    []User_revert_row
	Total   int
	More    bool
	Since   string
	Until   string
	Revert  int
	Skipped int
	Counts  Api_user_revert_counts
}

// Api_user_revert_preview lists the documents a bulk revert would touch. It
// writes nothing, and callers must confirm the target before running.
func Api_user_revert_preview(config tool.Config, options User_revert_options) (Api_user_revert_preview_result, *tool.Api_error) {
	return_data := Api_user_revert_preview_result{Since: options.Since, Until: options.Until}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_manage", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}
	if api_err := User_revert_options_validate(options, false); api_err != nil {
		return return_data, api_err
	}

	scan, api_err := User_revert_scan(db, config, options, user_revert_preview_limit)
	if api_err != nil {
		return return_data, api_err
	}

	return_data.Rows = scan.Rows
	return_data.Total = scan.Total
	return_data.More = scan.More
	for _, row := range scan.Rows {
		switch row.Reason {
		case "":
			return_data.Revert++
		case "conflict":
			return_data.Counts.Conflict++
			return_data.Skipped++
		case "deleted":
			return_data.Counts.Deleted++
			return_data.Skipped++
		case "acl", "acl stop":
			return_data.Counts.Acl++
			return_data.Skipped++
		case "hidden":
			return_data.Counts.Hidden++
			return_data.Skipped++
		case "created":
			return_data.Counts.Created++
			return_data.Skipped++
		case "same":
			return_data.Counts.Same++
			return_data.Skipped++
		}
	}

	return return_data, nil
}
