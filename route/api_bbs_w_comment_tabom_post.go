package route

import (
	"database/sql"
	"errors"
	"strings"

	"opennamu/route/tool"
)

func Bbs_comment_vote_target_check(tx *sql.Tx, set_id string, set_code string, comment_manage bool) (string, error) {
	var comment string
	err := tx.QueryRow(
		tool.DB_change("select set_data from bbs_data where set_name = 'comment' and set_id = ? and set_code = ? limit 1"),
		set_id,
		set_code,
	).Scan(&comment)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && strings.TrimSpace(comment) == "") {
		return "not exist", nil
	}
	if err != nil {
		return "", err
	}

	var blind_exists int
	err = tx.QueryRow(
		tool.DB_change("select 1 from bbs_data where set_name = 'blind' and set_data = 'O' and set_id = ? and set_code = ? limit 1"),
		set_id,
		set_code,
	).Scan(&blind_exists)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err == nil && !comment_manage {
		return "require auth", nil
	}

	return "ok", nil
}

func Api_bbs_w_comment_tabom_post(config tool.Config, set_id string, set_code string, comment_code string, vote_type string) (Api_bbs_tabom_post_result, *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if Bbs_is_special_board(set_id) && set_id != "0" && set_id != thread_bbs_id {
		return Api_bbs_tabom_post_result{}, tool.New_api_error("not allowed", "")
	}
	if _, allowed := Bbs_post_view_auth(db, set_id, set_code, config.IP); !allowed {
		return Api_bbs_tabom_post_result{}, tool.Api_error_require_auth("")
	}

	if !tool.Check_acl(db, set_id, "", "bbs_comment", config.IP) {
		return Api_bbs_tabom_post_result{}, tool.Api_error_require_auth("")
	}
	if !Bbs_tabom_vote_type_valid(vote_type) {
		return Api_bbs_tabom_post_result{}, tool.Api_error_general("vote_type")
	}

	comment_set_id, comment_set_code, exists := Bbs_search_comment_location(set_id, set_code, comment_code)
	if !exists {
		return Api_bbs_tabom_post_result{}, tool.Api_error_not_exist("comment")
	}

	comment := ""
	if !tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'comment' and set_id = ? and set_code = ?",
		[]any{&comment},
		comment_set_id,
		comment_set_code,
	) || strings.TrimSpace(comment) == "" {
		return Api_bbs_tabom_post_result{}, tool.Api_error_not_exist("comment")
	}
	blind := ""
	tool.Query_row_DB(
		db,
		"select set_data from bbs_data where set_name = 'blind' and set_id = ? and set_code = ?",
		[]any{&blind},
		comment_set_id,
		comment_set_code,
	)
	comment_manage := tool.Check_permission(db, "bbs_comment_manage", config.IP)
	if blind == "O" && !comment_manage {
		return Api_bbs_tabom_post_result{}, tool.Api_error_require_auth("")
	}

	var result Api_bbs_tabom_post_result
	var result_err *tool.Api_error
	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		target_response, target_err := Bbs_comment_vote_target_check(tx, comment_set_id, comment_set_code, comment_manage)
		if target_err != nil {
			return target_err
		}
		if target_response != "ok" {
			if target_response == "not exist" {
				result_err = tool.Api_error_not_exist("comment")
			} else {
				result_err = tool.New_api_error(tool.Api_status(target_response), "")
			}
			return nil
		}
		result, result_err, target_err = Api_bbs_tabom_post(tx, config.IP, comment_set_id, comment_set_code, vote_type)
		return target_err
	}); err != nil {
		if errors.Is(err, bbs_board_missing_error) {
			return Api_bbs_tabom_post_result{}, tool.Api_error_not_exist("bbs")
		}
		return Api_bbs_tabom_post_result{}, tool.Api_error_general("database")
	}

	if result.Response == tool.Api_status_ok && result.Data != nil {
		if comment_page, exists := Bbs_comment_page_for_code(db, set_id, set_code, comment_code); exists {
			result.Data.Page = comment_page
		}
	}
	return result, result_err
}
