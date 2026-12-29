package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

func Api_vote_select_post(config tool.Config, id string, vote_data string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	name, subject, data, type_data := "", "", "", ""
	if !tool.Query_row_DB(
		db,
		"select name, subject, data, type from vote where id = ? and user = ''",
		[]any{&name, &subject, &data, &type_data},
		id,
	) {
		return tool.Api_error_not_exist("vote")
	}

	if type_data == "close" || type_data == "n_close" || type_data == "secret_close" {
		return tool.New_api_error(tool.Api_status("closed"), "")
	}
	if !tool.Check_acl(db, "", id, "vote", config.IP) {
		return tool.Api_error_require_auth("")
	}

	end_date := ""
	tool.Query_row_DB(
		db,
		"select data from vote where id = ? and name = 'end_date' and type = 'option'",
		[]any{&end_date},
		id,
	)
	now_time := tool.Get_time()
	if end_date != "" && !strings.HasPrefix(now_time, end_date) && strings.Split(now_time, " ")[0] > strings.Split(end_date, " ")[0] {
		return tool.New_api_error(tool.Api_status("closed"), "")
	}

	options := Vote_options(data)
	choice, err := strconv.Atoi(vote_data)
	if err != nil || choice < 0 || choice >= len(options) {
		return tool.Api_error_general("invalid data")
	}

	identity_key := tool.Vote_identity_key(db, id, type_data, config.IP)
	already_voted := false
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		voted := ""
		if tool.Query_row_DB(tx, "select user from vote where id = ? and user = ?", []any{&voted}, id, identity_key) {
			already_voted = true
			return nil
		}

		_, err := tx.Exec(
			tool.DB_change("insert into vote (name, id, subject, data, user, type) values ('', ?, '', ?, ?, 'select')"),
			id,
			strconv.Itoa(choice),
			identity_key,
		)
		return err
	}); err != nil {
		panic(err)
	}
	if already_voted {
		return tool.New_api_error(tool.Api_status("already voted"), "")
	}

	return nil
}
