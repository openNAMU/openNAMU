package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_calendar_edit(config tool.Config, id string, name string, subject string) *tool.Api_error {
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

	name = Calendar_text_normalize(name)
	subject = Calendar_text_normalize(subject)
	if name == "" {
		return tool.Api_error_general("empty data")
	}
	if !tool.Do_edit_filter(db, config, "", name) || !tool.Do_edit_filter(db, config, "", subject) {
		return tool.Api_error_general("edit filter (content)")
	}

	if err := tool.DB_transaction_retry(db, func(tx *sql.Tx) error {
		locked, lock_err := Calendar_write_lock(tx, id)
		if lock_err != nil {
			return lock_err
		}
		if !locked {
			return calendar_missing_error
		}

		if _, err := tx.Exec(
			tool.DB_change("delete from calendar where set_id = ? and set_code = '' and set_name in ('name', 'subject')"),
			id,
		); err != nil {
			return err
		}

		for _, value := range [][]string{{"name", name}, {"subject", subject}} {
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
		if errors.Is(err, calendar_missing_error) {
			return tool.Api_error_not_exist("calendar")
		}
		panic(err)
	}

	return nil
}
