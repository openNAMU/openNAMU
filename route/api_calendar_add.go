package route

import (
	"database/sql"
	"strconv"

	"opennamu/route/tool"
)

// Api_calendar_add_result는 캘린더 생성 결과다.
type Api_calendar_add_result struct {
	Response tool.Api_status `json:"response"`
	Id       string          `json:"data,omitempty"`
}

func Api_calendar_add(config tool.Config, name string, subject string) (Api_calendar_add_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_calendar_add_result{}
	if !Calendar_view_allowed(db, config.IP) || !tool.Check_permission(db, "calendar_create", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	name = Calendar_text_normalize(name)
	subject = Calendar_text_normalize(subject)
	if name == "" {
		return return_data, tool.Api_error_general("empty data")
	}
	if !tool.Do_edit_filter(db, config, "", name) || !tool.Do_edit_filter(db, config, "", subject) {
		return return_data, tool.Api_error_general("edit filter (content)")
	}

	id := ""
	if err := tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		if tool.Get_DB_type() == "mysql" {
			anchor := ""
			tool.QueryRow_DB(tx, "select data from other where name = 'ver' for update", []any{&anchor})
		}

		last_id := ""
		tool.QueryRow_DB(
			tx,
			"select set_id from calendar where set_name = 'name' order by set_id + 0 desc limit 1",
			[]any{&last_id},
		)
		id = strconv.Itoa(tool.Str_to_int(last_id) + 1)

		for _, value := range [][]string{
			{"name", name},
			{"subject", subject},
			{"user", config.IP},
			{"created", tool.Get_time()},
		} {
			if _, err := tx.Exec(
				tool.DB_change("insert into calendar (set_name, set_code, set_id, set_data) values (?, '', ?, ?)"),
				value[0],
				id,
				value[1],
			); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		panic(err)
	}

	return_data.Response = tool.Api_status_ok
	return_data.Id = id
	return return_data, nil
}
