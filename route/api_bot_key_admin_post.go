package route

import (
	"strings"

	"opennamu/route/tool"
)

// Api_bot_key_admin_post revokes a bot key of any user. The requester must be
// an owner. An empty prefix revokes every key of the user.
func Api_bot_key_admin_post(config tool.Config, user_id string, prefix string) map[string]any {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := make(map[string]any)

	if !tool.Check_permission(db, "owner", config.IP) {
		return_data["response"] = "require auth"
		return return_data
	}

	user_id = strings.TrimSpace(user_id)
	if user_id == "" {
		return_data["response"] = "error"
		return return_data
	}

	removed := tool.Bot_key_revoke(db, user_id, strings.TrimSpace(prefix))
	if removed == 0 {
		return_data["response"] = "not exist"
		return return_data
	}

	tool.Do_insert_auth_history(db, config.IP, "bot_key_admin_revoke")

	return_data["response"] = "ok"
	return_data["removed"] = removed

	return return_data
}
