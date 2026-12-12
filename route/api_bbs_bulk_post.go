package route

import (
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"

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
	if options.Action == "move" {
		rows = Bbs_bulk_assign_move(db, config, options, rows)
	}
	runnable := 0
	for _, row := range rows {
		if row.Reason == "" {
			runnable++
		}
	}
	if options.Action == "delete" && options.Confirm != Bbs_bulk_confirm_text(runnable) {
		return return_data, tool.Api_error_general("bbs bulk confirm")
	}

	date := tool.Get_time()
	apply_all := func(tx *sql.Tx) error {
		// 이동 번호는 잠금을 얻은 뒤에 계산해야 두 이동이 같은 번호를 고르지 않는다.
		if options.Action == "move" {
			Bbs_bulk_assign_move_codes_tx(tx, options, rows)
		}
		for _, row := range rows {
			if row.Reason != "" {
				continue
			}
			if err := Bbs_bulk_apply_row(tx, config, options, row, date); err != nil {
				return err
			}
		}
		return nil
	}
	lock_codes := make([]string, 0, len(rows))
	for _, row := range rows {
		lock_codes = append(lock_codes, row.Code)
	}
	if err := Bbs_bulk_run_transaction(db, options, lock_codes, apply_all); err != nil {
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
		if options.Action == "move" {
			tool.Search_bbs_index_update(db, options.Set_id, row.Code)
			tool.Search_bbs_index_update(db, options.Move_to, row.Move_code)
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
	case "move":
		if err := Bbs_bulk_move_apply(tx, options, row); err != nil {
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

// Bbs_bulk_assign_move_codes_tx assigns fresh target post numbers inside the
// transaction, so concurrent moves into the same board never reuse a number.
func Bbs_bulk_assign_move_codes_tx(tx *sql.Tx, options Bbs_bulk_options, rows []Bbs_bulk_row) {
	last_code := "0"
	tool.QueryRow_DB(
		tx,
		"select set_code from bbs_data where set_id = ? and set_name = 'title' order by set_code + 0 desc limit 1",
		[]any{&last_code},
		options.Move_to,
	)
	next_code := tool.Str_to_int(last_code) + 1

	for index := range rows {
		if rows[index].Reason != "" {
			continue
		}
		rows[index].Move_code = strconv.Itoa(next_code)
		next_code++
	}
}

// Bbs_bulk_run_transaction locks the affected boards in one transaction so a
// move is atomic. Both boards are locked in ascending id order to keep two
// opposite moves from deadlocking. SQLite cannot nest transactions, so the
// locks are taken inside a single transaction instead of nesting helpers.
func Bbs_bulk_run_transaction(db *sql.DB, options Bbs_bulk_options, codes []string, callback func(*sql.Tx) error) error {
	boards := []string{options.Set_id}
	if options.Action == "move" && options.Move_to != options.Set_id {
		boards = append(boards, options.Move_to)
	}
	sort.Strings(boards)

	lock_scopes := []string{}
	for _, board := range boards {
		lock_scopes = append(lock_scopes, "board:"+board)
	}
	// 이동은 글 단위 잠금도 잡아야 같은 글에 대한 댓글 작성과 경합하지 않는다.
	post_scopes := []string{}
	if options.Action == "move" {
		sorted_codes := append([]string{}, codes...)
		sort.Strings(sorted_codes)
		for _, code := range sorted_codes {
			post_scopes = append(post_scopes, "post:"+options.Set_id+":"+code)
		}
	}
	lock_scopes = append(lock_scopes, post_scopes...)

	if tool.Get_DB_type() == "mysql" {
		return Bbs_mysql_identifier_transaction(db, lock_scopes, func(tx *sql.Tx) error {
			if err := Bbs_ensure_boards_exist(tx, boards); err != nil {
				return err
			}
			return callback(tx)
		})
	}

	return tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		for _, board := range boards {
			if err := Bbs_local_board_write_lock(tx, board); err != nil {
				return err
			}
		}
		for _, code := range codes {
			// 이미 이동된 글은 기준 행이 없을 수 있으므로 무시하고 진행한다.
			_ = Bbs_local_post_write_lock(tx, options.Set_id, code, true)
		}
		if err := Bbs_ensure_boards_exist(tx, boards); err != nil {
			return err
		}
		return callback(tx)
	})
}

// Bbs_ensure_boards_exist verifies every affected board after locking.
func Bbs_ensure_boards_exist(tx *sql.Tx, boards []string) error {
	for _, board := range boards {
		if Bbs_is_special_board(board) {
			continue
		}
		var name string
		if !tool.QueryRow_DB(
			tx,
			"select set_data from bbs_set where set_id = ? and set_name = 'bbs_name'",
			[]any{&name},
			board,
		) {
			return bbs_board_missing_error
		}
	}

	return nil
}

// Bbs_bulk_move_apply moves one post (and its comments) to the target board and
// rewrites every reference that stores board/post ids.
func Bbs_bulk_move_apply(tx *sql.Tx, options Bbs_bulk_options, row Bbs_bulk_row) error {
	source_key := Bbs_watch_key(options.Set_id, row.Code)
	target_key := Bbs_watch_key(options.Move_to, row.Move_code)

	if _, err := tx.Exec(
		tool.DB_change("update bbs_data set set_id = ?, set_code = ? where set_id = ? and set_code = ?"),
		options.Move_to, row.Move_code, options.Set_id, row.Code,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		tool.DB_change("update bbs_data set set_id = ? where set_id = ?"),
		Bbs_watch_key(options.Move_to, row.Move_code), source_key,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		tool.DB_change("update bbs_set set set_id = ?, set_code = ? where set_id = ? and set_code = ?"),
		options.Move_to, row.Move_code, options.Set_id, row.Code,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		tool.DB_change("update user_set set data = ? where name in ('bbs_watchlist', 'bbs_bookmark') and data = ?"),
		target_key, source_key,
	); err != nil {
		return err
	}

	// 신고 경로(/bbs/w/<board>/<code>...)를 새 경로로 치환한다.
	old_path := "/bbs/w/" + tool.Url_parser(options.Set_id) + "/" + tool.Url_parser(row.Code)
	new_path := "/bbs/w/" + tool.Url_parser(options.Move_to) + "/" + tool.Url_parser(row.Move_code)
	if _, err := tx.Exec(
		tool.DB_change("update bbs_data set set_data = replace(set_data, ?, ?) where set_name = 'report_target' and set_data like ?"),
		old_path, new_path, old_path+"%",
	); err != nil {
		return err
	}

	// 문서 연결: 대상 게시판에 같은 문서 글이 있으면 연결을 해제한다.
	if row.Document != "" {
		conflict := false
		value := ""
		if tool.QueryRow_DB(
			tx,
			"select set_data from bbs_data where set_id = ? and set_name = 'document' and set_data = ? and set_code != ?",
			[]any{&value}, options.Move_to, row.Document, row.Move_code,
		) {
			conflict = true
		}
		if conflict {
			if _, err := tx.Exec(
				tool.DB_change("delete from bbs_data where set_name = 'document' and set_id = ? and set_code = ?"),
				options.Move_to, row.Move_code,
			); err != nil {
				return err
			}
		}
	}

	// 대상 접두 목록에 없는 접두는 제거한다(경고는 미리보기에서 안내).
	if row.Prefix != "" && row.Prefix != bbs_bulk_closed_prefix {
		allowed := ""
		tool.QueryRow_DB(
			tx,
			"select set_data from bbs_set where set_id = ? and set_name = 'bbs_prefix'",
			[]any{&allowed},
			options.Move_to,
		)
		if !Bbs_bulk_prefix_allowed(strings.Split(strings.ReplaceAll(allowed, "\r", ""), "\n"), row.Prefix) {
			if _, err := tx.Exec(
				tool.DB_change("delete from bbs_data where set_name = 'prefix' and set_id = ? and set_code = ? and set_data = ?"),
				options.Move_to, row.Move_code, row.Prefix,
			); err != nil {
				return err
			}
		}
	}

	return nil
}
