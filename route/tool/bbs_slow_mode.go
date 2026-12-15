package tool

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
)

const bbs_slow_mode_max_seconds = 86400

const Bbs_post_creation_time_name = "creation_date"

var BbsSlowModeError = errors.New("bbs slow mode")

func bbs_parse_last_write(raw string) (int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", trimmed, time.Local)
	if err != nil {
		return 0, false
	}
	return t.Unix(), true
}

func Bbs_slow_remaining_at(last string, interval int, now time.Time) int {
	if interval <= 0 || strings.TrimSpace(last) == "" {
		return 0
	}
	lastUnix, ok := bbs_parse_last_write(last)
	if !ok {
		return 0
	}
	elapsed := now.Unix() - lastUnix
	if elapsed < 0 {
		return interval
	}
	if elapsed >= int64(interval) {
		return 0
	}
	return interval - int(elapsed)
}

func Bbs_last_board_write(runner DB_runner, actor, board string) (string, error) {

	actorEq := "u.set_data = ? and " + Exact_binary_eq("u.set_data")
	dt := ""

	if board == "-1" {
		q := `
			select coalesce(max(dt), '') from (
				select c.set_data as dt
				from bbs_data c
				join bbs_data u on u.set_id = c.set_id
				and u.set_code = c.set_code
				and u.set_name = 'comment_user_id'
				where c.set_name = 'comment_date'
				and ` + actorEq + `
				and c.set_id like ?
			) as w`
		stmt, err := runner.Prepare(DB_change(q))
		if err != nil {
			return "", err
		}
		defer stmt.Close()
		if err := stmt.QueryRow(actor, actor, board+"-%").Scan(&dt); err != nil {
			return "", err
		}
		return dt, nil
	}
	q := `
		select coalesce(max(dt), '') from (
			select coalesce(nullif(created.set_data, ''), d.set_data) as dt
			from bbs_data d
			join bbs_data u on u.set_id = d.set_id
			and u.set_code = d.set_code
			and u.set_name = 'user_id'
			left join bbs_data created on created.set_id = d.set_id
			and created.set_code = d.set_code
			and created.set_name = '` + Bbs_post_creation_time_name + `'
			where d.set_id = ? and d.set_name = 'date'
			and ` + actorEq + `
			union all
			select c.set_data as dt
			from bbs_data c
			join bbs_data u on u.set_id = c.set_id
			and u.set_code = c.set_code
			and u.set_name = 'comment_user_id'
			where c.set_name = 'comment_date'
			and ` + actorEq + `
			and c.set_id like ?
		) as w`
	stmt, err := runner.Prepare(DB_change(q))
	if err != nil {
		return "", err
	}
	defer stmt.Close()
	if err := stmt.QueryRow(board, actor, actor, actor, actor, board+"-%").Scan(&dt); err != nil {
		return "", err
	}
	return dt, nil
}

func Bbs_last_post_write(runner DB_runner, actor, board, post string) (string, error) {
	dt := ""
	comment_set_id := board + "-" + post
	comment_set_id_nested := comment_set_id + "-%"
	actor_eq := "u.set_data = ? and " + Exact_binary_eq("u.set_data")
	q := `
		select coalesce(max(dt), '') from (
			select c.set_data as dt
			from bbs_data c
			join bbs_data u on u.set_id = c.set_id
			and u.set_code = c.set_code
			and u.set_name = 'comment_user_id'
			where c.set_name = 'comment_date'
			and ` + actor_eq + `
			and c.set_id = ?
			union all
			select c.set_data as dt
			from bbs_data c
			join bbs_data u on u.set_id = c.set_id
			and u.set_code = c.set_code
			and u.set_name = 'comment_user_id'
			where c.set_name = 'comment_date'
			and ` + actor_eq + `
			and c.set_id like ?
		) as w`
	stmt, err := runner.Prepare(DB_change(q))
	if err != nil {
		return "", err
	}
	defer stmt.Close()
	if err := stmt.QueryRow(actor, actor, comment_set_id, actor, actor, comment_set_id_nested).Scan(&dt); err != nil {
		return "", err
	}
	return dt, nil
}

func Bbs_slow_check(runner DB_runner, actor, board, post string, board_interval, post_interval int) (int, error) {
	evaluation_time := time.Now()
	remaining := 0
	if board_interval > 0 {
		last, err := Bbs_last_board_write(runner, actor, board)
		if err != nil {
			return 0, err
		}
		if r := Bbs_slow_remaining_at(last, board_interval, evaluation_time); r > remaining {
			remaining = r
		}
	}
	if post_interval > 0 {
		last, err := Bbs_last_post_write(runner, actor, board, post)
		if err != nil {
			return 0, err
		}
		if r := Bbs_slow_remaining_at(last, post_interval, evaluation_time); r > remaining {
			remaining = r
		}
	}
	return remaining, nil
}

func Bbs_slow_enforce(db *sql.DB, tx *sql.Tx, actor, board, post string, board_interval, post_interval int) (int, error) {
	if board_interval <= 0 && post_interval <= 0 {
		return 0, nil
	}
	if actor == "" {

		return 1, nil
	}
	if Check_permission(db, "slow_edit_pass", actor) {
		return 0, nil
	}
	return Bbs_slow_check(tx, actor, board, post, board_interval, post_interval)
}

func Bbs_slow_mode_normalize(raw string) string {
	return strings.TrimSpace(raw)
}

func Bbs_slow_mode_valid(raw string) bool {
	trimmed := Bbs_slow_mode_normalize(raw)
	if trimmed == "" {
		return true
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return false
	}
	if n < 0 || n > bbs_slow_mode_max_seconds {
		return false
	}
	return true
}

func Bbs_slow_mode_seconds(raw string) int {
	trimmed := Bbs_slow_mode_normalize(raw)
	if trimmed == "" {
		return 0
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0
	}
	if n < 0 || n > bbs_slow_mode_max_seconds {
		return 0
	}
	return n
}

func Bbs_board_slow_interval(db *sql.DB, set_id string) int {
	return Bbs_slow_mode_seconds(Get_bbs_set_data(db, set_id, "bbs_slow_mode_seconds"))
}

func Bbs_post_slow_interval(db *sql.DB, set_id, set_code string) int {
	raw, _ := Get_bbs_data_value(db, set_id, set_code, "post_slow_mode_seconds")
	return Bbs_slow_mode_seconds(raw)
}
