package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Api_custom_title_grant_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "rankup_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}

	action := strings.ToLower(strings.TrimSpace(form["action"]))
	if action != "grant" && action != "revoke" && action != "clear" {
		return tool.Api_error_general("custom title grant")
	}
	title_id := strings.TrimSpace(form["title_id"])
	title, exists := tool.Custom_title_get(db, title_id)
	if !exists {
		return tool.Api_error_general("custom title grant")
	}
	user_name := strings.TrimSpace(form["user_name"])
	if user_name == "" || tool.IP_or_user(user_name) || !tool.Get_user_set_exists(db, user_name, "pw") {
		return tool.Api_error_general("custom title grant")
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		tool.Custom_title_grant_set(tx, user_name, title_id, action)
		if action == "revoke" {
			tool.Custom_title_user_title_remove(tx, user_name, title.Label)
		}
		tool.Do_insert_auth_history(tx, config.IP, "custom_title "+action+" ("+user_name+", "+title_id+")")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
