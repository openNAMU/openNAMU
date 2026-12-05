package route

import (
	"opennamu/route/tool"
)

func BBS_w_set_list() map[string]string {
	setting_acl := map[string]string{}

	setting_acl["bbs_view_acl"] = ""
	setting_acl["bbs_only_my_data_view_acl"] = ""
	setting_acl["bbs_acl"] = ""
	setting_acl["bbs_edit_acl"] = ""
	setting_acl["bbs_comment_acl"] = ""

	setting_acl["bbs_markup"] = ""
	setting_acl["bbs_name"] = ""
	setting_acl["bbs_prefix"] = ""
	setting_acl["bbs_placeholder"] = ""
	setting_acl["bbs_comment_placeholder"] = ""
	setting_acl["bbs_excellent_min"] = ""
	setting_acl[bbs_best_comment_enabled_setting] = ""
	setting_acl[bbs_best_comment_min_score_setting] = ""
	// bbs_slow_mode_seconds: public read value, write is checked separately.
	setting_acl["bbs_slow_mode_seconds"] = ""

	return setting_acl
}

// Api_bbs_w_set_result는 게시판 설정 값 결과다.
type Api_bbs_w_set_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
}

func Api_bbs_w_set(config tool.Config, set_id string, set_name string) Api_bbs_w_set_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	setting_acl := BBS_w_set_list()

	if val, ok := setting_acl[set_name]; ok {
		if val != "" {
			if !tool.Check_permission(db, "bbs_setting", config.IP) {
				return Api_bbs_w_set_result{Response: tool.Api_status_require_auth}
			}
		}

		rows := tool.Query_DB(
			db,
			"select set_data, set_code from bbs_set where set_name = ? and set_id = ?",
			set_name, set_id,
		)
		defer rows.Close()

		data_list := [][]string{}

		for rows.Next() {
			var set_data string
			var set_coverage string

			err := rows.Scan(&set_data, &set_coverage)
			if err != nil {
				panic(err)
			}

			data_list = append(data_list, []string{set_data, set_coverage})
		}

		return Api_bbs_w_set_result{Response: tool.Api_status_ok, Data: data_list}
	} else {
		return Api_bbs_w_set_result{Response: tool.Api_status_not_exist}
	}
}
