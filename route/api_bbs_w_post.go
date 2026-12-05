package route

import (
	"database/sql"
	"strconv"

	"opennamu/route/tool"
)

// Api_bbs_post_result는 게시판 글/댓글 쓰기 결과다.
type Api_bbs_post_result struct {
	Response            tool.Api_status `json:"response"`
	Data                string          `json:"data,omitempty"`
	Retry_after_seconds int             `json:"retry_after_seconds,omitempty"`
}

func Api_bbs_w_post(config tool.Config, set_id string, title string, data string) Api_bbs_post_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)
	if set_id != "0" {
		return Api_bbs_post_result{Response: tool.Api_status("not allowed")}
	}

	if !tool.Check_permission(db, "bbs_comment", config.IP) {
		return Api_bbs_post_result{Response: tool.Api_status_require_auth}
	}

	set_code_str := ""
	if err := Bbs_identifier_transaction(db, set_id, "", true, func(tx *sql.Tx) error {
		last_code := ""
		tool.QueryRow_DB(
			tx,
			"select set_code from bbs_data where set_name = 'title' and set_id = ? order by set_code + 0 desc",
			[]any{&last_code},
			set_id,
		)
		set_code_str = strconv.Itoa(tool.Str_to_int(last_code) + 1)
		date_now := tool.Get_time()

		for _, value := range [][]string{
			{"title", title},
			{"data", data},
			{"date", date_now},
			{"last_activity", date_now},
			{"user_id", config.IP},
			{"comment_count", "0"},
		} {
			if _, err := tx.Exec(
				tool.DB_change("insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)"),
				value[0],
				set_code_str,
				set_id,
				value[1],
			); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		panic(err)
	}
	tool.Search_bbs_index_update(db, set_id, set_code_str)

	return Api_bbs_post_result{Response: tool.Api_status_ok, Data: set_code_str}
}
