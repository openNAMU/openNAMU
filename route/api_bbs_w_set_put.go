package route

import (
	"database/sql"
	"errors"

	"opennamu/route/tool"
)

func Api_bbs_w_set_put(config tool.Config, set_id string, set_name string, data string, coverage string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	auth_info := tool.Check_permission(db, "bbs_setting", config.IP)

	setting_acl := BBS_w_set_list()
	if Bbs_is_special_board(set_id) && set_id != "0" && set_id != thread_bbs_id {
		return tool.Api_error_general("not allowed")
	}

	if _, ok := setting_acl[set_name]; ok {
		if tool.Arr_in_str(bbs_set_fields, set_name) && !Acl_value_valid(db, data) {
			return tool.Api_error_general("invalid acl")
		}
		if set_name == bbs_best_comment_enabled_setting {
			var valid bool
			data, valid = Bbs_best_comment_enabled_normalize(data)
			if !valid {
				return tool.Api_error_general("invalid bbs best comment enabled")
			}
		}
		if set_name == bbs_best_comment_min_score_setting {
			var valid bool
			data, valid = Bbs_best_comment_min_score_normalize(data)
			if !valid {
				return tool.Api_error_general("invalid bbs best comment minimum score")
			}
		}
		if set_name == "bbs_slow_mode_seconds" {
			data = tool.Bbs_slow_mode_normalize(data)
		}
		if set_name == "bbs_slow_mode_seconds" && !tool.Bbs_slow_mode_valid(data) {
			return tool.Api_error_general("invalid bbs slow mode")
		}
		if set_name == "bbs_markup" && data != "normal" {
			if !Setting_markup_value_valid(data) {
				return tool.Api_error_general("invalid markup")
			}
			data = Setting_markup_storage_value(data)
		}
		if auth_info {
			if err := Bbs_board_write_transaction(db, set_id, "", func(tx *sql.Tx) error {
				if coverage == "" {
					if _, err := tx.Exec(tool.DB_change("delete from bbs_set where set_name = ? and set_id = ?"), set_name, set_id); err != nil {
						return err
					}
				} else if _, err := tx.Exec(tool.DB_change("delete from bbs_set where set_name = ? and set_code = ? and set_id = ?"), set_name, coverage, set_id); err != nil {
					return err
				}
				if _, err := tx.Exec(tool.DB_change("insert into bbs_set (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)"), set_name, coverage, set_id, data); err != nil {
					return err
				}
				tool.Do_insert_auth_history(tx, config.IP, "bbs_set ("+set_id+"/"+set_name+")")
				return nil
			}); err != nil {
				if errors.Is(err, bbs_board_missing_error) {
					return tool.Api_error_not_exist("bbs")
				}
				panic(err)
			}

			return nil
		} else {
			return tool.Api_error_require_auth("")
		}
	}

	return tool.Api_error_not_exist("")
}
