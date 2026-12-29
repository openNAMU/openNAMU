package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Api_bbs_w_comment_one_delete(config tool.Config, set_id string, set_code string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	set_code_split := strings.Split(set_code, "-")
	if len(set_code_split) < 2 {
		return tool.Api_error_not_exist("comment")
	}

	post_code := set_code_split[0]
	comment_set_id := set_id + "-" + post_code
	comment_set_code := set_code_split[len(set_code_split)-1]
	if len(set_code_split) > 2 {
		comment_set_id += "-" + strings.Join(set_code_split[1:len(set_code_split)-1], "-")
	}

	comment := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'comment' and set_id = ? and set_code = ?",
		[]any{&comment},
		comment_set_id,
		comment_set_code,
	) {
		return tool.Api_error_not_exist("comment")
	}

	comment_user_id := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'comment_user_id' and set_id = ? and set_code = ?",
		[]any{&comment_user_id},
		comment_set_id,
		comment_set_code,
	) {
		return tool.Api_error_not_exist("comment")
	}

	if !tool.Check_permission(db, "bbs_comment_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if err := Bbs_board_write_transaction(db, set_id, post_code, func(tx *sql.Tx) error {
		if comment != "" {
			Bbs_post_comment_count_update(tx, set_id, post_code, -1)
		}
		for _, query := range []string{
			"delete from bbs_data where set_name = 'pinned' and set_id = ? and set_code = ?",
			"delete from bbs_data where set_name like 'tabom%' and set_id = ? and set_code = ?",
			"delete from bbs_data where set_name = 'blind' and set_id = ? and set_code = ?",
		} {
			if _, err := tx.Exec(tool.DB_change(query), comment_set_id, comment_set_code); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(tool.DB_change("update bbs_data set set_data = '' where set_id = ? and set_code = ?"), comment_set_id, comment_set_code); err != nil {
			return err
		}
		Bbs_post_last_activity_rebuild(tx, set_id, post_code)
		return nil
	}); err != nil {
		if err == bbs_board_missing_error {
			return tool.Api_error_not_exist("bbs")
		}
		panic(err)
	}
	tool.Search_bbs_index_update_comment(db, set_id, post_code, set_code)

	return nil
}
