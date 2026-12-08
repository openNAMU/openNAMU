package route

import (
	"database/sql"
	"fmt"
	"strings"

	"opennamu/route/tool"
)

func Api_setting_main_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_main", config.IP) {
		return tool.Api_error_require_auth("")
	}
	if file_storage, exists := form["file_storage"]; exists && file_storage != "" && file_storage != "db" {
		return tool.Api_error_general("error")
	}
	if !Acl_value_valid(db, form["user_document_view_acl_all"]) {
		return tool.Api_error_general("error")
	}
	if enabled, exists := form[related_document_enabled_setting]; exists && enabled != "1" && enabled != "0" {
		return tool.Api_error_general("error")
	}
	if enabled, exists := form[category_suggestion_enabled_setting]; exists && enabled != "1" && enabled != "0" {
		return tool.Api_error_general("error")
	}
	if enabled, exists := form[edit_auto_merge_setting]; exists && enabled != "1" && enabled != "0" {
		return tool.Api_error_general("error")
	}
	if keep_days, exists := form[tool.Edit_request_keep_days_setting]; exists {
		value := tool.Str_to_int(strings.TrimSpace(keep_days))
		if keep_days != "" && (value < 1 || value > 3650) {
			return tool.Api_error_general("error")
		}
	}
	// Validate trusted_proxies before it reaches the database, so an unsafe or
	// malformed value is rejected and the previous valid setting is preserved.
	if trusted_raw, exists := form["trusted_proxies"]; exists {
		if err := tool.Validate_trusted_proxies(trusted_raw); err != nil {
			return tool.Api_error_general(fmt.Sprintf("trusted_proxies: %v", err))
		}
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_fields(tx, Setting_main_fields(), form)
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (main)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
