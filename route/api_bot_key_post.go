package route

import (
	"strings"

	"opennamu/route/tool"
)

// Api_bot_key_post creates or revokes a bot key of the logged in user.
func Api_bot_key_post(config tool.Config, action string, label string, prefix string, read_only bool) map[string]any {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := make(map[string]any)

	if tool.IP_or_user(config.IP) {
		return_data["response"] = "require auth"
		return return_data
	}

	switch action {
	case "make":
		key, response := tool.Bot_key_make(db, config.IP, label, read_only)
		if response != "ok" {
			return_data["response"] = response
			return return_data
		}

		tool.Do_insert_auth_history(db, config.IP, "bot_key_make")

		return_data["response"] = "ok"
		return_data["key"] = key
		return return_data
	case "revoke":
		removed := tool.Bot_key_revoke(db, config.IP, strings.TrimSpace(prefix))
		if removed == 0 {
			return_data["response"] = "not exist"
			return return_data
		}

		tool.Do_insert_auth_history(db, config.IP, "bot_key_revoke")

		return_data["response"] = "ok"
		return return_data
	}

	return_data["response"] = "error"

	return return_data
}
