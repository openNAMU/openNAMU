package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Bbs_post_vote_target_check(tx *sql.Tx, db *sql.DB, set_id string, set_code string, user string, auth_info map[string]bool) (string, error) {
	var title_exists int
	err := tx.QueryRow(
		tool.DB_change("select 1 from bbs_data where set_name = 'title' and set_id = ? and set_code = ? limit 1"),
		set_id,
		set_code,
	).Scan(&title_exists)
	if errors.Is(err, sql.ErrNoRows) {
		return "not exist", nil
	}
	if err != nil {
		return "", err
	}

	var post_user string
	err = tx.QueryRow(
		tool.DB_change("select set_data from bbs_data where set_name = 'user_id' and set_id = ? and set_code = ? limit 1"),
		set_id,
		set_code,
	).Scan(&post_user)
	if errors.Is(err, sql.ErrNoRows) {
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
	if err == nil && !auth_info["bbs_post_manage"] {
		return "require auth", nil
	}

	var private_acl string
	err = tx.QueryRow(
		tool.DB_change("select set_data from bbs_set where set_name = 'bbs_only_my_data_view_acl' and set_code = '' and set_id = ? limit 1"),
		set_id,
	).Scan(&private_acl)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if private_acl != "" && private_acl != "normal" && post_user != user && !auth_info["bbs"] && !tool.Check_acl_group(db, private_acl, auth_info) {
		return "require auth", nil
	}

	return "ok", nil
}

func Api_bbs_w_tabom_post(config tool.Config, set_id string, set_code string, vote_type string) (Api_bbs_tabom_post_result, *tool.Api_error) {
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

	auth_info := tool.Get_auth_info(db, config.IP)
	var result Api_bbs_tabom_post_result
	var result_err *tool.Api_error
	if err := Bbs_board_write_transaction(db, set_id, set_code, func(tx *sql.Tx) error {
		target_response, target_err := Bbs_post_vote_target_check(tx, db, set_id, set_code, config.IP, auth_info)
		if target_err != nil {
			return target_err
		}
		if target_response != "ok" {
			if target_response == "not exist" {
				result_err = tool.Api_error_not_exist("post")
			} else {
				result_err = tool.New_api_error(tool.Api_status(target_response), "")
			}
			return nil
		}
		result, result_err, target_err = Api_bbs_tabom_post(tx, config.IP, set_id, set_code, vote_type)
		return target_err
	}); err != nil {
		if errors.Is(err, bbs_board_missing_error) {
			return Api_bbs_tabom_post_result{}, tool.Api_error_not_exist("bbs")
		}
		return Api_bbs_tabom_post_result{}, tool.Api_error_general("database")
	}
	return result, result_err
}
