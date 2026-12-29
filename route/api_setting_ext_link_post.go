package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

func Api_setting_ext_link_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_backlink", config.IP) {
		return tool.Api_error_require_auth("")
	}

	dead_days_raw := strings.TrimSpace(form["ext_link_check_dead_days"])
	dead_days, err := strconv.Atoi(dead_days_raw)
	if err != nil || dead_days < 1 || dead_days > 365 {
		return tool.Api_error_general("invalid dead days")
	}
	form["ext_link_check_dead_days"] = strconv.Itoa(dead_days)
	if _, exists := form["ext_link_check"]; exists {
		form["ext_link_check"] = "on"
	} else {
		form["ext_link_check"] = ""
	}
	if _, exists := form["ext_video_check"]; exists {
		form["ext_video_check"] = "on"
	} else {
		form["ext_video_check"] = ""
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_fields(tx, Setting_ext_link_fields(), form)
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (ext_link)")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
