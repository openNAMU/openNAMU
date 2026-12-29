package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_calendar_event_delete(config tool.Config, id string, code string) (Api_calendar_event_month_result, *tool.Api_error) {
	db := tool.DB_shared_connect()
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

	month := ""
	if len(event_data["date"]) >= 7 {
		month = event_data["date"][:7]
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

		_, err := tx.Exec(
			tool.DB_change("delete from calendar where set_id = ? and set_code = ?"),
			id,
			code,
		)
		return err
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
	return_data.Month = month
	return return_data, nil
}
