package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

// Api_bbs_report_post_result는 신고 접수 결과다.
type Api_bbs_report_post_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_bbs_report_post(config tool.Config, set_id string, set_code string, comment_code string, reason string, captcha string) (Api_bbs_report_post_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "bbs_comment", config.IP) {
		return Api_bbs_report_post_result{}, tool.Api_error_require_auth("")
	}
	if set_id == report_bbs_id {
		return Api_bbs_report_post_result{}, tool.Api_error_not_exist("post")
	}

	reason = strings.TrimSpace(strings.ReplaceAll(reason, "\r", ""))
	if reason == "" || tool.Get_len(reason) > 1000 {
		return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status("error"), "report reason")
	}
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status("error"), "recaptcha")
	}
	if !tool.Do_edit_filter(db, config, "", reason) {
		return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status("error"), "edit filter (content)")
	}
	if !tool.Do_bbs_max_length_check(db, config, reason) {
		return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status("error"), "bbs overflow max length")
	}

	target_api := Api_bbs_w(config, set_id, set_code)
	if target_api.Response != tool.Api_status_ok {
		return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status(string(target_api.Response)), "post")
	}
	target_title := target_api.Data["title"]
	if target_title == "" {
		return Api_bbs_report_post_result{}, tool.Api_error_not_exist("post")
	}

	target_path := "/bbs/w/" + tool.Url_parser(set_id) + "/" + tool.Url_parser(set_code)
	report_prefix := tool.Get_language(db, "report_post", true)
	if comment_code != "" {
		if !bbs_comment_code_regex.MatchString(comment_code) {
			return Api_bbs_report_post_result{}, tool.Api_error_not_exist("comment")
		}
		comment_api := Api_bbs_w_comment_one(config, false, "", set_id+"-"+set_code+"-"+comment_code)
		if comment_api.Response != tool.Api_status_ok || len(comment_api.Data) == 0 || comment_api.Data[0]["comment"] == "" {
			return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status(string(comment_api.Response)), "comment")
		}
		target_path += "/comment/" + tool.Url_parser(comment_code)
		report_prefix = tool.Get_language(db, "report_comment", true)
	}
	if !tool.Check_daily_limit(db, config.IP, "bbs_edit") {
		return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status("error"), "daily limit")
	}

	set_code_new, err := Report_create(db, config.IP, target_title, target_path, report_prefix, reason)
	if err != nil {
		return Api_bbs_report_post_result{}, tool.New_api_error(tool.Api_status("error"), "error")
	}
	return Api_bbs_report_post_result{Response: tool.Api_status_ok, Data: set_code_new}, nil
}

func Report_create(db *sql.DB, ip string, target_title string, target_path string, report_prefix string, reason string) (string, error) {
	set_code_new := ""
	err := Bbs_identifier_transaction(db, report_bbs_id, "", true, func(tx *sql.Tx) error {
		last_code := ""
		tool.QueryRow_DB(
			tx,
			"select set_code from bbs_data where set_name = 'title' and set_id = ? order by set_code + 0 desc limit 1",
			[]any{&last_code},
			report_bbs_id,
		)
		set_code_new = strconv.Itoa(tool.Str_to_int(last_code) + 1)
		date_now := tool.Get_time()
		for _, value := range [][]string{
			{"title", target_title},
			{"data", reason},
			{"prefix", report_prefix},
			{"date", date_now},
			{"last_activity", date_now},
			{"user_id", ip},
			{"comment_count", "0"},
			{"report_target", target_path},
		} {
			if _, err := tx.Exec(
				tool.DB_change("insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)"),
				value[0],
				set_code_new,
				report_bbs_id,
				value[1],
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}

	tool.Search_bbs_index_update(db, report_bbs_id, set_code_new)
	return set_code_new, nil
}
