package route

import (
	"database/sql"

	"opennamu/route/tool"
)

// Api_vote_close_result는 투표 상태 변경 결과다.
type Api_vote_close_result struct {
	Response tool.Api_status `json:"response"`
	Next     string          `json:"data,omitempty"`
}

func Api_vote_close_post(config tool.Config, id string) (Api_vote_close_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_vote_close_result{}

	type_data := ""
	if !tool.QueryRow_DB(
		db,
		"select type from vote where id = ? and user = ''",
		[]any{&type_data},
		id,
	) {
		return return_data, tool.Api_error_not_exist("vote")
	}

	if !tool.Check_permission(db, "vote", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	if !tool.Vote_owner_matches(db, id, config.IP) && !tool.Check_permission(db, "vote_manage", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	next := "n_close"
	switch type_data {
	case "n_close":
		next = "n_open"
	case "close":
		next = "open"
	case "open":
		next = "close"
	case "secret_close":
		next = "secret_open"
	case "secret_open":
		next = "secret_close"
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			tool.DB_change("update vote set type = ? where id = ? and user = ''"),
			next,
			id,
		); err != nil {
			return err
		}
		if next == "open" || next == "n_open" || next == "secret_open" {
			_, err := tx.Exec(
				tool.DB_change("delete from vote where id = ? and name = 'end_date' and type = 'option'"),
				id,
			)
			return err
		}
		return nil
	}); err != nil {
		panic(err)
	}

	return_data.Response = tool.Api_status_ok
	return_data.Next = next

	return return_data, nil
}
