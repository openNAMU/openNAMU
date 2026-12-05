package route

import (
	"opennamu/route/tool"
)

// Api_bbs_w_tabom_result는 투표 수 결과다.
type Api_bbs_w_tabom_result struct {
	Response  tool.Api_status `json:"response"`
	Data      string          `json:"data"`
	Down_data string          `json:"down_data"`
	My_vote   string          `json:"my_vote,omitempty"`
	Error     string          `json:"error,omitempty"`
}

func Api_bbs_w_tabom(config tool.Config, set_id string, set_code string) Api_bbs_w_tabom_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if _, allowed := Bbs_post_view_auth(db, set_id, set_code, config.IP); !allowed {
		return Api_bbs_w_tabom_result{Response: tool.Api_status_require_auth, Data: "0", Down_data: "0"}
	}

	if !tool.Check_acl(db, set_id, "", "bbs_view", config.IP) {
		return Api_bbs_w_tabom_result{Response: tool.Api_status_require_auth, Data: "0", Down_data: "0"}
	} else {
		tabom_count := "0"
		tool.QueryRow_DB(
			db,
			"select set_data from bbs_data where set_name = ? and set_id = ? and set_code = ?",
			[]any{&tabom_count},
			"tabom_count",
			set_id,
			set_code,
		)

		tabom_down_count := "0"
		tool.QueryRow_DB(
			db,
			"select set_data from bbs_data where set_name = ? and set_id = ? and set_code = ?",
			[]any{&tabom_down_count},
			"tabom_down_count",
			set_id,
			set_code,
		)

		my_vote, err := Bbs_tabom_vote_state(db, config.IP, set_id, set_code)
		if err != nil {
			return Api_bbs_w_tabom_result{Response: tool.Api_status_error, Data: tabom_count, Down_data: tabom_down_count, Error: "database"}
		}

		return Api_bbs_w_tabom_result{Response: tool.Api_status_ok, Data: tabom_count, Down_data: tabom_down_count, My_vote: my_vote}
	}
}
