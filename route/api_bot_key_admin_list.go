package route

import (
	"sort"
	"strconv"

	"opennamu/route/tool"
)

// Api_bot_key_admin_list returns every bot key for the owner admin page.
func Api_bot_key_admin_list(config tool.Config) map[string]any {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := make(map[string]any)

	if !tool.Check_permission(db, "owner", config.IP) {
		return_data["response"] = "require auth"
		return return_data
	}

	records := tool.Get_bot_key_list(db, "")
	sort.Slice(records, func(left int, right int) bool {
		if records[left].User != records[right].User {
			return records[left].User < records[right].User
		}
		return records[left].Created < records[right].Created
	})

	data_list := [][]string{}
	for _, record := range records {
		data_list = append(data_list, []string{
			record.User,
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
