package route

import (
	"opennamu/route/tool"
	"strconv"
)

func Api_bbs_watch_view(config tool.Config, set_id string, set_code string) Api_bbs_subscription_view_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	bbs_name := ""
	title := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_set where set_name = 'bbs_name' and set_id = ?",
		[]any{&bbs_name},
		set_id,
	) || !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'title' and set_id = ? and set_code = ?",
		[]any{&title},
		set_id,
		set_code,
	) {
		return Api_bbs_subscription_view_result{Response: tool.Api_status_not_exist}
	}
	if _, allowed := Bbs_post_view_auth(db, set_id, set_code, config.IP); !allowed {
		return Api_bbs_subscription_view_result{Response: tool.Api_status_require_auth}
	}

	watching := false
	if !tool.IP_or_user(config.IP) {
		key := Bbs_watch_key(set_id, set_code)
		watching = tool.Get_user_set_data_match(db, config.IP, "bbs_watchlist", key)
		if set_id == thread_bbs_id {
			watching = watching || tool.Get_user_set_data_match(db, config.IP, "thread_watchlist", set_code) || tool.Get_user_set_data_match(db, config.IP, "thread_watchlist", key)
		}
	}
	return Api_bbs_subscription_view_result{
		Response: tool.Api_status_ok,
		Data: map[string]string{
			"bbs_name": bbs_name,
			"title":    title,
			"watched":  strconv.FormatBool(watching),
		},
	}
}
