package route

import (
	"strings"

	"opennamu/route/tool"
)

// Api_bot_key_post creates or revokes a bot key of the logged in user.
// Api_bot_key_result는 봇 키 생성/폐기 결과다.
type Api_bot_key_result struct {
	Response tool.Api_status `json:"response"`
	Key      string          `json:"key,omitempty"`
}

func Api_bot_key_post(config tool.Config, action string, label string, prefix string, read_only bool) Api_bot_key_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_bot_key_result{}

	if tool.IP_or_user(config.IP) {
		return_data.Response = tool.Api_status_require_auth
		return return_data
	}

	switch action {
	case "make":
		key, response := tool.Bot_key_make(db, config.IP, label, read_only)
		if response != "ok" {
			return_data.Response = tool.Api_status(response)
			return return_data
		}

		tool.Do_insert_auth_history(db, config.IP, "bot_key_make")

		return_data.Response = tool.Api_status_ok
		return_data.Key = key
		return return_data
	case "revoke":
		removed := tool.Bot_key_revoke(db, config.IP, strings.TrimSpace(prefix))
		if removed == 0 {
			return_data.Response = tool.Api_status_not_exist
			return return_data
		}

		tool.Do_insert_auth_history(db, config.IP, "bot_key_revoke")

		return_data.Response = tool.Api_status_ok
		return return_data
	}

	return_data.Response = tool.Api_status_error

	return return_data
}
