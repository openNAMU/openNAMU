package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func Api_custom_title_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "rankup_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}

	action := strings.ToLower(strings.TrimSpace(form["action"]))
	if action == "" {
		action = "save"
	}
	title_id := strings.TrimSpace(form["id"])

	if action == "delete" {
		if title_id == "" {
			return tool.Api_error_general("custom title configuration")
		}
		title, exists := tool.Custom_title_get(db, title_id)
		if !exists {
			return tool.Api_error_general("custom title configuration")
		}
		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			tool.Custom_title_definition_delete(tx, title.Id, title.Label)
			tool.Do_insert_auth_history(tx, config.IP, "custom_title delete ("+title.Id+")")
			return nil
		}); err != nil {
			panic(err)
		}
		return nil
	}

	if action != "save" {
		return tool.Api_error_general("custom title configuration")
	}

	label, label_ok := tool.Custom_title_label_validate(form["label"])
	if !label_ok {
		return tool.Api_error_general("custom title configuration")
	}
	if !tool.Custom_title_label_available(db, label, title_id) {
		return tool.Api_error_general("custom title configuration")
	}
	conditions, conditions_ok := tool.Custom_title_condition_validate(db, form["conditions"])
	if !conditions_ok {
		return tool.Api_error_general("custom title configuration")
	}

	old_title := tool.Custom_title{}
	is_edit := title_id != ""
	if is_edit {
		title, exists := tool.Custom_title_get(db, title_id)
		if !exists {
			return tool.Api_error_general("custom title configuration")
		}
		old_title = title
	} else {
		title_id = tool.Custom_title_id_new(db)
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if is_edit {
			tool.Custom_title_label_rename(tx, old_title.Label, label)
			tool.Custom_title_definition_save(tx, title_id, label, conditions)
			tool.Do_insert_auth_history(tx, config.IP, "custom_title update ("+title_id+")")
			return nil
		}
		tool.Custom_title_definition_save(tx, title_id, label, conditions)
		tool.Do_insert_auth_history(tx, config.IP, "custom_title create ("+title_id+")")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
