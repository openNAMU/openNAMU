package route

import (
	"database/sql"
	"errors"
	"strconv"

	"opennamu/route/tool"
)

func Bbs_tabom_vote_type_valid(vote_type string) bool {
	return vote_type == "up" || vote_type == "down"
}

func Bbs_tabom_vote_state(db tool.DB_runner, user string, set_id string, set_code string) (string, error) {
	statement, err := db.Prepare(tool.DB_change("select set_name from bbs_data where set_name in ('tabom_list', 'tabom_down_list') and set_data = ? and set_id = ? and set_code = ?"))
	if err != nil {
		return "", err
	}
	defer statement.Close()

	rows, err := statement.Query(user, set_id, set_code)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	has_up := false
	has_down := false
	for rows.Next() {
		var set_name string
		if err := rows.Scan(&set_name); err != nil {
			return "", err
		}
		switch set_name {
		case "tabom_list":
			has_up = true
		case "tabom_down_list":
			has_down = true
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	return Bbs_tabom_vote_state_from_presence(has_up, has_down), nil
}

func Bbs_tabom_vote_state_from_presence(has_up bool, has_down bool) string {
	if has_up && has_down {
		return "both"
	}
	if has_up {
		return "up"
	}
	if has_down {
		return "down"
	}
	return "none"
}

func Bbs_tabom_unique_vote_count(tx *sql.Tx, list_name string, set_id string, set_code string) (int, error) {
	rows, err := tx.Query(
		tool.DB_change("select set_data from bbs_data where set_name = ? and set_id = ? and set_code = ?"),
		list_name,
		set_id,
		set_code,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	users := map[string]struct{}{}
	for rows.Next() {
		var user sql.NullString
		if err := rows.Scan(&user); err != nil {
			return 0, err
		}
		if user.Valid {
			users[user.String] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return len(users), nil
}

func Bbs_tabom_counter_reconcile(tx *sql.Tx, counter_name string, set_id string, set_code string, count int) error {
	var counter_exists int
	err := tx.QueryRow(
		tool.DB_change("select 1 from bbs_data where set_name = ? and set_id = ? and set_code = ? limit 1"),
		counter_name,
		set_id,
		set_code,
	).Scan(&counter_exists)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if errors.Is(err, sql.ErrNoRows) {
		if count == 0 {
			return nil
		}
		_, err = tx.Exec(
			tool.DB_change("insert into bbs_data (set_name, set_data, set_id, set_code) values (?, ?, ?, ?)"),
			counter_name,
			strconv.Itoa(count),
			set_id,
			set_code,
		)
		return err
	}

	_, err = tx.Exec(
		tool.DB_change("update bbs_data set set_data = ? where set_name = ? and set_id = ? and set_code = ?"),
		strconv.Itoa(count),
		counter_name,
		set_id,
		set_code,
	)
	return err
}

// Api_bbs_tabom_vote는 투표 결과 값이다.
type Api_bbs_tabom_vote struct {
	Vote       string `json:"vote"`
	Up_count   int    `json:"up_count"`
	Down_count int    `json:"down_count"`
	Page       string `json:"page,omitempty"`
}

// Api_bbs_tabom_post_result는 투표 처리 결과다.
type Api_bbs_tabom_post_result struct {
	Response tool.Api_status     `json:"response"`
	Data     *Api_bbs_tabom_vote `json:"data,omitempty"`
}

func Api_bbs_tabom_post(tx *sql.Tx, user string, set_id string, set_code string, vote_type string) (Api_bbs_tabom_post_result, *tool.Api_error, error) {
	if !Bbs_tabom_vote_type_valid(vote_type) {
		return Api_bbs_tabom_post_result{}, tool.Api_error_general("vote_type"), nil
	}

	current_vote, err := Bbs_tabom_vote_state(tx, user, set_id, set_code)
	if err != nil {
		return Api_bbs_tabom_post_result{}, nil, err
	}

	next_vote := vote_type
	switch current_vote {
	case vote_type:
		next_vote = "none"
	case "both":
		// Legacy dual votes are repaired to the requested single direction.
	}

	if _, err := tx.Exec(
		tool.DB_change("delete from bbs_data where set_name in ('tabom_list', 'tabom_down_list') and set_data = ? and set_id = ? and set_code = ?"),
		user,
		set_id,
		set_code,
	); err != nil {
		return Api_bbs_tabom_post_result{}, nil, err
	}

	if next_vote != "none" {
		list_name := "tabom_list"
		if next_vote == "down" {
			list_name = "tabom_down_list"
		}
		if _, err := tx.Exec(
			tool.DB_change("insert into bbs_data (set_name, set_data, set_id, set_code) values (?, ?, ?, ?)"),
			list_name,
			user,
			set_id,
			set_code,
		); err != nil {
			return Api_bbs_tabom_post_result{}, nil, err
		}
	}

	up_count, err := Bbs_tabom_unique_vote_count(tx, "tabom_list", set_id, set_code)
	if err != nil {
		return Api_bbs_tabom_post_result{}, nil, err
	}
	down_count, err := Bbs_tabom_unique_vote_count(tx, "tabom_down_list", set_id, set_code)
	if err != nil {
		return Api_bbs_tabom_post_result{}, nil, err
	}
	if err := Bbs_tabom_counter_reconcile(tx, "tabom_count", set_id, set_code, up_count); err != nil {
		return Api_bbs_tabom_post_result{}, nil, err
	}
	if err := Bbs_tabom_counter_reconcile(tx, "tabom_down_count", set_id, set_code, down_count); err != nil {
		return Api_bbs_tabom_post_result{}, nil, err
	}

	return Api_bbs_tabom_post_result{
		Response: tool.Api_status_ok,
		Data: &Api_bbs_tabom_vote{
			Vote:       next_vote,
			Up_count:   up_count,
			Down_count: down_count,
		},
	}, nil, nil
}
