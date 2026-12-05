package route

import (
	"strings"

	"opennamu/route/tool"
)

// Api_bot_key_admin_post revokes a bot key of any user. The requester must be
// an owner. An empty prefix revokes every key of the user.
// Api_bot_key_admin_result는 봇 키 관리 폐기 결과다.
type Api_bot_key_admin_result struct {
	Response tool.Api_status `json:"response"`
	Removed  int             `json:"removed,omitempty"`
}

func Api_bot_key_admin_post(config tool.Config, user_id string, prefix string) Api_bot_key_admin_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_bot_key_admin_result{}

	if !tool.Check_permission(db, "owner", config.IP) {
		return_data.Response = tool.Api_status_require_auth
		return return_data
	}

	user_id = strings.TrimSpace(user_id)
	if user_id == "" {
		return_data.Response = tool.Api_status_error
		return return_data
	}

	removed := tool.Bot_key_revoke(db, user_id, strings.TrimSpace(prefix))
	if removed == 0 {
		return_data.Response = tool.Api_status_not_exist
		return return_data
	}

	tool.Do_insert_auth_history(db, config.IP, "bot_key_admin_revoke")

	return_data.Response = tool.Api_status_ok
	return_data.Removed = removed

	return return_data
}
