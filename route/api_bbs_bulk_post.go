package route

import (
	"database/sql"
	"fmt"

	"opennamu/route/tool"
)

// Api_bbs_bulk_post_result is the outcome of one bulk run.
type Api_bbs_bulk_post_result struct {
	Action  string
	Changed []string
	Skipped []Bbs_bulk_row
	Deleted []string
}

// Api_bbs_bulk_post runs one bulk action on the selected posts in a single
// transaction, so a failure leaves every post untouched.
func Api_bbs_bulk_post(config tool.Config, options Bbs_bulk_options) (Api_bbs_bulk_post_result, *tool.Api_error) {
	return_data := Api_bbs_bulk_post_result{Action: options.Action, Changed: []string{}, Skipped: []Bbs_bulk_row{}, Deleted: []string{}}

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
	}

	rows := make([]Bbs_bulk_row, 0, len(codes))
	for _, code := range codes {
		rows = append(rows, Bbs_bulk_row_make(db, config, options, code))
	}
	if options.Action == "delete" && options.Confirm != Bbs_bulk_confirm_text(len(rows)) {
		return return_data, tool.Api_error_general("bbs bulk confirm")
	}

	date := tool.Get_time()
	if err := Bbs_board_write_transaction(db, options.Set_id, "", func(tx *sql.Tx) error {
		for _, row := range rows {
			if row.Reason != "" {
				continue
			}
			if err := Bbs_bulk_apply_row(tx, config, options, row, date); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		if err == bbs_board_missing_error {
			return return_data, tool.Api_error_not_exist("bbs")
		}
		return return_data, tool.Api_error_general(fmt.Sprintf("bbs bulk: %v", err))
	}

	for _, row := range rows {
		if row.Reason != "" {
			return_data.Skipped = append(return_data.Skipped, row)
			continue
		}
		if options.Action == "delete" {
			return_data.Deleted = append(return_data.Deleted, row.Code)
			tool.Search_bbs_index_update(db, options.Set_id, row.Code)
			continue
		}
		return_data.Changed = append(return_data.Changed, row.Code)
	}

	if len(return_data.Changed)+len(return_data.Deleted) > 0 {
		tool.Do_insert_auth_history(db, config.IP,
			"bbs bulk "+options.Action+" "+options.Set_id+" ("+Bbs_bulk_confirm_text(len(return_data.Changed)+len(return_data.Deleted))+")")
	}

	return return_data, nil
}

// Bbs_bulk_apply_row applies one prepared row inside the transaction.
func Bbs_bulk_apply_row(tx *sql.Tx, config tool.Config, options Bbs_bulk_options, row Bbs_bulk_row, date string) error {
	switch options.Action {
	case "close":
		if err := Bbs_bulk_set_value(tx, options.Set_id, row.Code, "prefix", bbs_bulk_closed_prefix); err != nil {
			return err
		}
	case "open":
		if _, err := tx.Exec(
			tool.DB_change("delete from bbs_data where set_name = 'prefix' and set_id = ? and set_code = ? and set_data = ?"),
			options.Set_id,
			row.Code,
			bbs_bulk_closed_prefix,
		); err != nil {
			return err
		}
	case "pin", "blind":
		if err := Bbs_bulk_set_value(tx, options.Set_id, row.Code, options.Action, "O"); err != nil {
			return err
		}
	case "unpin", "unblind":
		name := "pinned"
		if options.Action == "unblind" {
			name = "blind"
		}
		if _, err := tx.Exec(
			tool.DB_change("delete from bbs_data where set_name = ? and set_id = ? and set_code = ?"),
			name,
			options.Set_id,
			row.Code,
		); err != nil {
			return err
		}
	case "rename":
		if _, err := tx.Exec(
			tool.DB_change("update bbs_data set set_data = ? where set_name = 'title' and set_id = ? and set_code = ?"),
			row.New_title,
			options.Set_id,
			row.Code,
		); err != nil {
			return err
		}
	case "delete":
		if _, err := tx.Exec(
			tool.DB_change("delete from bbs_data where set_id = ? and set_code = ?"),
			options.Set_id,
			row.Code,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(
			tool.DB_change("delete from bbs_set where set_id = ? and set_code = ?"),
			options.Set_id,
			row.Code,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(
			tool.DB_change("delete from bbs_data where set_id = ? or set_id like ?"),
			options.Set_id+"-"+row.Code,
			options.Set_id+"-"+row.Code+"-%",
		); err != nil {
			return err
		}
		if _, err := tx.Exec(
			tool.DB_change("delete from user_set where name in ('bbs_watchlist', 'bbs_bookmark') and data = ?"),
			Bbs_watch_key(options.Set_id, row.Code),
		); err != nil {
			return err
		}
	}

	return nil
}

// Bbs_bulk_set_value replaces a single value row of one post.
func Bbs_bulk_set_value(tx *sql.Tx, set_id string, code string, name string, value string) error {
	if _, err := tx.Exec(
		tool.DB_change("delete from bbs_data where set_name = ? and set_id = ? and set_code = ?"),
		name,
		set_id,
		code,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		tool.DB_change("insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)"),
		name,
		code,
		set_id,
		value,
	); err != nil {
		return err
	}

	return nil
}
