package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

// Api_calendar_event_add_result는 일정 추가 결과다.
type Api_calendar_event_add_result struct {
	Response tool.Api_status `json:"response"`
	Code     string          `json:"data,omitempty"`
	Month    string          `json:"month,omitempty"`
}

func Api_calendar_event_add(config tool.Config, id string, date string, title string, memo string) (Api_calendar_event_add_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_calendar_event_add_result{}
	if !Calendar_view_allowed(db, config.IP) || !tool.Check_permission(db, "calendar_create", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	id, id_ok := Calendar_id_normalize(id)
	if !id_ok {
		return return_data, tool.Api_error_not_exist("calendar")
	}

	date, date_ok := tool.Calendar_date_normalize(Calendar_text_normalize(date))
	if !date_ok {
		return return_data, tool.Api_error_general("invalid date")
	}

	title = Calendar_text_normalize(title)
	memo = Calendar_text_normalize(memo)
	if title == "" {
		return return_data, tool.Api_error_general("empty data")
	}
	if !tool.Do_edit_filter(db, config, "", title) || !tool.Do_edit_filter(db, config, "", memo) {
		return return_data, tool.Api_error_general("edit filter (content)")
	}

	code := ""
	if err := tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		locked, lock_err := Calendar_write_lock(tx, id)
		if lock_err != nil {
			return lock_err
		}
		if !locked {
			return calendar_missing_error
		}

		code = Calendar_next_event_code(tx, id)
		now := tool.Get_time()

		for _, value := range [][]string{
			{"date", date},
			{"title", title},
			{"memo", memo},
			{"user", config.IP},
			{"created", now},
			{"updated", now},
		} {
			if _, err := tx.Exec(
				tool.DB_change("insert into calendar (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)"),
				value[0],
				code,
				id,
				value[1],
			); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		if errors.Is(err, calendar_missing_error) {
			return return_data, tool.Api_error_not_exist("calendar")
		}
		panic(err)
	}

	return_data.Response = tool.Api_status_ok
	return_data.Code = code
	return_data.Month = date[:7]
	return return_data, nil
}
