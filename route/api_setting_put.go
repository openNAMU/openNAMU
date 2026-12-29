package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Api_setting_put(config tool.Config, set_name string, data string, coverage string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	auth_info := tool.Check_permission(db, "setting_manage", config.IP)

	setting_acl := Setting_list()
	if _, ok := setting_acl[set_name]; !ok {
		return tool.Api_error_not_exist("")
	}

	if set_name == "rankup_condition" {
		if !auth_info {
			return tool.Api_error_require_auth("")
		}
		if !tool.Auth_group_name_rankup(coverage) {
			return tool.Api_error_general("invalid name")
		}

		condition_list, ok := tool.Rankup_condition_list(data)
		if !ok {
			return tool.Api_error_general("invalid condition")
		}

		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			if _, err := tx.Exec(tool.DB_change("delete from other where name = 'rankup_condition' and coverage = ?"), coverage); err != nil {
				return err
			}
			for _, condition_data := range condition_list {
				if _, err := tx.Exec(tool.DB_change("insert into other (name, data, coverage) values ('rankup_condition', ?, ?)"), condition_data, coverage); err != nil {
					return err
				}
			}
			tool.Do_insert_auth_history(tx, config.IP, "rankup_condition ("+coverage+")")
			return nil
		}); err != nil {
			panic(err)
		}

		return nil
	}

	if tool.Arr_in_str(bbs_global_acl_fields, set_name) && !Acl_value_valid(db, data) {
		return tool.Api_error_general("invalid acl")
	}

	if !auth_info {
		return tool.Api_error_require_auth("")
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if coverage == "" {
			if _, err := tx.Exec(tool.DB_change("delete from other where name = ?"), set_name); err != nil {
				return err
			}
		}
		_, err := tx.Exec(tool.DB_change("insert into other (name, data, coverage) values (?, ?, ?)"), set_name, data, coverage)
		return err
	}); err != nil {
		panic(err)
	}

	return nil
}
