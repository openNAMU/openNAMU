package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

// Api_calendar_event_month_result는 일정 수정/삭제 결과다.
type Api_calendar_event_month_result struct {
	Response tool.Api_status `json:"response"`
	Month    string          `json:"month,omitempty"`
}

func Api_calendar_event_edit(config tool.Config, id string, code string, date string, title string, memo string) (Api_calendar_event_month_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_calendar_event_month_result{}
	if !Calendar_view_allowed(db, config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	id, id_ok := Calendar_id_normalize(id)
	code, code_ok := Calendar_code_normalize(code)
	if !id_ok || !code_ok {
		return return_data, tool.Api_error_not_exist("event")
	}

	event_data, event_exists := Calendar_event_get(db, id, code)
	if !event_exists {
		return return_data, tool.Api_error_not_exist("event")
	}

	calendar_data, calendar_exists := Calendar_meta_get(db, id)
	if !calendar_exists {
		return return_data, tool.Api_error_not_exist("calendar")
	}
	if !Calendar_manage_allowed(db, config, calendar_data["owner"], event_data["user"]) {
		return return_data, tool.Api_error_require_auth("")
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

	if err := tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		locked, lock_err := Calendar_write_lock(tx, id)
		if lock_err != nil {
			return lock_err
		}
		if !locked {
			return calendar_missing_error
		}
		if _, exists := Calendar_event_get(tx, id, code); !exists {
			return calendar_event_missing_error
		}

		for _, value := range [][]string{
			{"date", date},
			{"title", title},
			{"memo", memo},
			{"updated", tool.Get_time()},
		} {
			if _, err := tx.Exec(
				tool.DB_change("update calendar set set_data = ? where set_id = ? and set_code = ? and set_name = ?"),
				value[1],
				id,
				code,
				value[0],
			); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		if errors.Is(err, calendar_missing_error) {
			return return_data, tool.Api_error_not_exist("calendar")
		}
		if errors.Is(err, calendar_event_missing_error) {
			return return_data, tool.Api_error_not_exist("event")
		}
		panic(err)
	}

	return_data.Response = tool.Api_status_ok
	return_data.Month = date[:7]
	return return_data, nil
}
