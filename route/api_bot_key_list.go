package route

import (
	"strconv"

	"opennamu/route/tool"
)

// Api_bot_key_list returns the bot keys of the logged in user.
func Api_bot_key_list(config tool.Config) map[string]any {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := make(map[string]any)

	// IP users have no account to attach a key to.
	if tool.IP_or_user(config.IP) {
		return_data["response"] = "require auth"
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

	return_data["response"] = "ok"
	return_data["data"] = data_list

	return return_data
}
