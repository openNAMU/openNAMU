package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

// Api_history_report_result는 리비전 신고 결과다.
type Api_history_report_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

func Api_history_report_post(config tool.Config, doc_name string, rev string, reason string, captcha string) (Api_history_report_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	revision, api_err := History_report_target(db, config, doc_name, rev)
	if api_err != nil {
		return Api_history_report_result{}, api_err
	}

	reason = strings.TrimSpace(strings.ReplaceAll(reason, "\r", ""))
	if reason == "" || tool.Get_len(reason) > 1000 {
		return Api_history_report_result{}, tool.Api_error_general("report reason")
	}
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return Api_history_report_result{}, tool.Api_error_general("recaptcha")
	}
	if !tool.Do_edit_filter(db, config, "", reason) {
		return Api_history_report_result{}, tool.Api_error_general("edit filter (content)")
	}
	if !tool.Do_bbs_max_length_check(db, config, reason) {
		return Api_history_report_result{}, tool.Api_error_general("bbs overflow max length")
	}
	if !tool.Check_daily_limit(db, config.IP, "bbs_edit") {
		return Api_history_report_result{}, tool.Api_error_general("daily limit")
	}

	target_path := "/history_tool/" + revision + "/" + tool.Url_parser(doc_name)
	set_code, err := Report_create(
		db,
		config.IP,
		doc_name,
		target_path,
		tool.Get_language(db, "report_revision", true)+" r"+revision,
		reason,
	)
	if err != nil {
		return Api_history_report_result{}, tool.Api_error_general("error")
	}
	return Api_history_report_result{Response: tool.Api_status_ok, Data: set_code}, nil
}

func Api_history_report_target(config tool.Config, doc_name string, rev string) (Api_history_report_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	revision, api_err := History_report_target(db, config, doc_name, rev)
	if api_err != nil {
		return Api_history_report_result{}, api_err
	}

	return Api_history_report_result{Response: tool.Api_status_ok, Data: revision}, nil
}

func History_report_target(db *sql.DB, config tool.Config, doc_name string, rev string) (string, *tool.Api_error) {
	if !tool.Check_permission(db, "bbs_comment", config.IP) || !tool.Check_permission(db, "history_view", config.IP) {
		return "", tool.Api_error_require_auth("")
	}
	if doc_name == "" || !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return "", tool.Api_error_require_auth("")
	}

	revision_number, err := strconv.Atoi(strings.TrimSpace(rev))
	if err != nil || revision_number < 1 {
		return "", tool.Api_error_general("invalid revision")
	}
	revision := strconv.Itoa(revision_number)
	hide, exists := tool.Get_history_revision_hide(db, doc_name, revision)
	if !exists {
		return "", tool.Api_error_not_exist("revision")
	}
	if hide != "" && !tool.Check_permission(db, "hidel", config.IP) {
		return "", tool.Api_error_require_auth("")
	}
	return revision, nil
}
