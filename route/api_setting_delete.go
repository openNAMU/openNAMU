package route

import (
	"opennamu/route/tool"
)

func Api_setting_delete(config tool.Config, set_name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	auth_info := tool.Check_permission(db, "setting_delete", config.IP)

	setting_acl := Setting_list()
	if _, ok := setting_acl[set_name]; ok {
		if auth_info {
			tool.Exec_DB(
				db,
				"delete from other where name = ?",
				set_name,
			)
			return nil
		}

		return tool.Api_error_require_auth("")
	}

	return tool.Api_error_not_exist("")
}
