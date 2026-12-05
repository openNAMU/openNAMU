package route

import (
	"strconv"

	"opennamu/route/tool"
)

// Api_bot_key_list returns the bot keys of the logged in user.
// Api_bot_key_list_result는 봇 키 목록 결과다.
type Api_bot_key_list_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data,omitempty"`
}

func Api_bot_key_list(config tool.Config) Api_bot_key_list_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_bot_key_list_result{}

	// IP users have no account to attach a key to.
	if tool.IP_or_user(config.IP) {
		return_data.Response = tool.Api_status_require_auth
		return return_data
	}

	data_list := [][]string{}
	for _, record := range tool.Get_bot_key_list(db, config.IP) {
		data_list = append(data_list, []string{
			record.Hash,
			record.Label,
			strconv.FormatBool(record.Read_only),
			record.Created,
			record.Last_used,
		})
	}

	return_data.Response = tool.Api_status_ok
	return_data.Data = data_list

	return return_data
}
