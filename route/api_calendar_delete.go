package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_calendar_delete(config tool.Config, id string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !Calendar_view_allowed(db, config.IP) {
		return tool.Api_error_require_auth("")
	}

	id, id_ok := Calendar_id_normalize(id)
	if !id_ok {
		return tool.Api_error_not_exist("calendar")
	}

	calendar_data, calendar_exists := Calendar_meta_get(db, id)
	if !calendar_exists {
		return tool.Api_error_not_exist("calendar")
	}
	if !Calendar_manage_allowed(db, config, calendar_data["owner"], "") {
		return tool.Api_error_require_auth("")
	}

	if err := tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		locked, lock_err := Calendar_write_lock(tx, id)
		if lock_err != nil {
			return lock_err
		}
		if !locked {
			return calendar_missing_error
		}

		_, err := tx.Exec(tool.DB_change("delete from calendar where set_id = ?"), id)
		return err
	}); err != nil {
		if errors.Is(err, calendar_missing_error) {
			return tool.Api_error_not_exist("calendar")
		}
		panic(err)
	}

	return nil
}
