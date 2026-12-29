package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Api_setting_rankup_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "rankup_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}

	condition_map := map[string][]string{}
	for _, rankup_group := range tool.Rankup_group_list() {
		data := strings.TrimSpace(form[rankup_group])
		if data == "" {
			continue
		}
		condition_list, ok := tool.Rankup_condition_list(data)
		if !ok {
			return tool.Api_error_general("error")
		}
		condition_map[rankup_group] = condition_list
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		for _, rankup_group := range tool.Rankup_group_list() {
			if _, err := tx.Exec(tool.DB_change("delete from other where name = 'rankup_condition' and coverage = ?"), rankup_group); err != nil {
				return err
			}
			for _, condition := range condition_map[rankup_group] {
				if _, err := tx.Exec(tool.DB_change("insert into other (name, data, coverage) values ('rankup_condition', ?, ?)"), condition, rankup_group); err != nil {
					return err
				}
			}
		}
		tool.Do_insert_auth_history(tx, config.IP, "rankup_condition")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
