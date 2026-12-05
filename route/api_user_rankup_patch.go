package route

import (
	"database/sql"
	"net/url"
	"strings"

	"opennamu/route/tool"
)

// Api_user_rankup_patch_result는 조건 처리 결과다.
type Api_user_rankup_patch_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

func Api_user_rankup_patch(config tool.Config, values url.Values) Api_user_rankup_patch_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_user_rankup_patch_result{Response: tool.Api_status_ok}
	if !tool.Check_permission(db, "rankup_manage", config.IP) {
		return_data.Response = tool.Api_status_require_auth
		return return_data
	}

	coverage := strings.TrimSpace(values.Get("coverage"))
	if coverage == "" {
		coverage = strings.TrimSpace(values.Get("name"))
	}
	if coverage == "" {
		coverage = strings.TrimSpace(values.Get("rankup_name"))
	}
	if coverage == "" {
		return_data.Response = tool.Api_status_error
		return_data.Data = "invalid name"
		return return_data
	}
	if !tool.Auth_group_name_rankup(coverage) {
		return_data.Response = tool.Api_status_error
		return_data.Data = "invalid name"
		return return_data
	}

	condition := strings.TrimSpace(values.Get("data"))
	if condition == "" {
		condition_type := strings.TrimSpace(values.Get("type"))
		condition_value := strings.TrimSpace(values.Get("value"))
		if condition_type != "" && condition_value != "" {
			condition = condition_type + " " + condition_value
		}
	}

	if values.Get("delete") != "" {
		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			if _, err := tx.Exec(tool.DB_change("delete from other where name = 'rankup_condition' and coverage = ?"), coverage); err != nil {
				return err
			}
			tool.Do_insert_auth_history(tx, config.IP, "rankup_condition ("+coverage+")")
			return nil
		}); err != nil {
			panic(err)
		}
		return_data.Response = tool.Api_status_ok
		return_data.Data = coverage
		return return_data
	}

	condition_list, ok := tool.Rankup_condition_list(condition)
	if !ok {
		return_data.Response = tool.Api_status_error
		return_data.Data = "invalid condition"
		return return_data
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

	return_data.Response = tool.Api_status_ok
	return_data.Data = coverage
	return return_data
}
