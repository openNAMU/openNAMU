package route

import (
	"database/sql"
	stdjson "encoding/json"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

const wiki_template_version = 1
const wiki_template_max_size = 4 * 1024 * 1024
const wiki_template_group_limit = 200
const wiki_template_permission_limit = 500

type Wiki_template_file struct {
	Version          int                 `json:"version"`
	Main             map[string]string   `json:"main,omitempty"`
	Phrase           map[string]string   `json:"phrase,omitempty"`
	Permission_group map[string][]string `json:"permission_groups,omitempty"`
}

type Api_wiki_template_export_result struct {
	Response tool.Api_status `json:"response"`
	Data     []byte          `json:"-"`
}

type Api_wiki_template_import_result struct {
	Response tool.Api_status `json:"response"`
	Imported int             `json:"imported,omitempty"`
}

var wiki_template_main_field_names = []string{
	"name",
	"frontpage",
	"frontpage_type",
	"upload",
	"skin",
	"reg",
	"ip_view",
	"slow_edit",
	"requires_approval",
	"application_expiration_date",
	"application_expiration_action",
	"enable_comment",
	"bbs_excellent_min",
	"edit_bottom_compulsion",
	"title_max_length",
	"title_topic_max_length",
	"password_min_length",
	"namumark_compatible",
	related_document_enabled_setting,
	category_suggestion_enabled_setting,
	"user_name_view",
	"user_document_view_acl_all",
	"invite_required",
	"link_case_insensitive",
	"auto_link",
	"auto_link_text_limit",
	"auto_link_max_count",
	"auto_link_min_length",
	"auto_link_skip_over",
	"move_with_redirect",
	"slow_thread",
	"edit_timeout",
	"document_content_max_length",
	edit_auto_merge_setting,
	tool.Edit_request_keep_days_setting,
	"bbs_content_max_length",
	"ua_expiration_date",
	"user_name_level",
	"not_use_view_count",
}

func Wiki_template_main_fields() []setting_field {
	allowed := map[string]bool{}
	for _, name := range wiki_template_main_field_names {
		allowed[name] = true
	}
	fields := []setting_field{}
	for _, field := range Setting_main_fields() {
		if allowed[field.name] {
			fields = append(fields, field)
		}
	}
	return fields
}

func Wiki_template_main_allowed(name string) bool {
	for _, allowed := range wiki_template_main_field_names {
		if allowed == name {
			return true
		}
	}
	return false
}

func Wiki_template_section_normalize(sections []string) ([]string, bool) {
	result := []string{}
	seen := map[string]bool{}
	for _, section := range sections {
		switch section {
		case "main", "phrase", "permission_groups":
		default:
			return nil, false
		}
		if !seen[section] {
			seen[section] = true
			result = append(result, section)
		}
	}
	return result, true
}

func Wiki_template_section_allowed(db *sql.DB, ip string, section string) bool {
	switch section {
	case "main":
		return tool.Check_permission(db, "setting_main", ip)
	case "phrase":
		return tool.Check_permission(db, "setting_phrase", ip)
	case "permission_groups":
		return tool.Check_permission(db, "owner", ip)
	}
	return false
}

func Wiki_template_sections_available(db *sql.DB, ip string) []string {
	result := []string{}
	for _, section := range []string{"main", "phrase", "permission_groups"} {
		if Wiki_template_section_allowed(db, ip, section) {
			result = append(result, section)
		}
	}
	return result
}

func Wiki_template_export_phrase(db *sql.DB) map[string]string {
	data := map[string]string{}
	for _, field := range Setting_phrase_fields() {
		data[field.name] = Setting_value(db, field.name, "", "")
		if field.markup {
			data[field.name+"_markup"] = Setting_value(db, field.name+"_markup", "", "")
		}
	}
	return data
}

func Wiki_template_export_groups(db *sql.DB) map[string][]string {
	data := map[string][]string{}
	for _, name := range tool.List_auth(db) {
		if name == "" || tool.Auth_group_name_default(name) {
			continue
		}
		permissions := []string{}
		for _, permission := range tool.Get_auth_permission_list(db, name) {
			if permission == "nothing" || !tool.Auth_permission_name(permission) {
				continue
			}
			permissions = append(permissions, permission)
		}
		data[name] = permissions
	}
	return data
}

func Api_wiki_template_export(config tool.Config, sections []string) (Api_wiki_template_export_result, *tool.Api_error) {
	return_data := Api_wiki_template_export_result{}
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if len(sections) == 0 {
		sections = []string{"main", "phrase", "permission_groups"}
	}
	sections, ok := Wiki_template_section_normalize(sections)
	if !ok || len(sections) == 0 {
		return return_data, tool.Api_error_general("invalid data")
	}
	for _, section := range sections {
		if !Wiki_template_section_allowed(db, config.IP, section) {
			return return_data, tool.Api_error_require_auth("")
		}
	}

	template := Wiki_template_file{Version: wiki_template_version}
	for _, section := range sections {
		switch section {
		case "main":
			template.Main = Setting_load_fields(db, Wiki_template_main_fields())
		case "phrase":
			template.Phrase = Wiki_template_export_phrase(db)
		case "permission_groups":
			template.Permission_group = Wiki_template_export_groups(db)
		}
	}

	raw, err := stdjson.MarshalIndent(template, "", "  ")
	if err != nil {
		return return_data, tool.Api_error_general("")
	}
	return_data.Response = tool.Api_status_ok
	return_data.Data = raw
	return return_data, nil
}

func Wiki_template_validate_main(db *sql.DB, main map[string]string) *tool.Api_error {
	for name, value := range main {
		if !Wiki_template_main_allowed(name) {
			return tool.Api_error_general("invalid data")
		}
		switch name {
		case "frontpage_type":
			if value != "document" && value != "bbs" {
				return tool.Api_error_general("invalid data")
			}
		case "application_expiration_action":
			if value != "" && value != "approve" && value != "decline" {
				return tool.Api_error_general("invalid data")
			}
		case related_document_enabled_setting, category_suggestion_enabled_setting, edit_auto_merge_setting:
			if value != "" && value != "0" && value != "1" {
				return tool.Api_error_general("invalid data")
			}
		case tool.Edit_request_keep_days_setting:
			if strings.TrimSpace(value) != "" {
				days, err := strconv.Atoi(strings.TrimSpace(value))
				if err != nil || days < 1 || days > 3650 {
					return tool.Api_error_general("invalid data")
				}
			}
		case "upload":
			if value != "" {
				size, err := strconv.Atoi(strings.TrimSpace(value))
				if err != nil || size < 1 {
					return tool.Api_error_general("invalid data")
				}
			}
		case "user_document_view_acl_all":
			if !Acl_value_valid(db, value) {
				return tool.Api_error_general("invalid data")
			}
		}
	}
	return nil
}

func Wiki_template_validate_phrase(phrase map[string]string) *tool.Api_error {
	allowed := map[string]bool{}
	markup_fields := map[string]bool{}
	for _, field := range Setting_phrase_fields() {
		allowed[field.name] = true
		if field.markup {
			markup_name := field.name + "_markup"
			allowed[markup_name] = true
			markup_fields[markup_name] = true
		}
	}
	for name, value := range phrase {
		if !allowed[name] {
			return tool.Api_error_general("invalid data")
		}
		if markup_fields[name] && !Setting_markup_trusted_value_valid(value) {
			return tool.Api_error_general("invalid data")
		}
	}
	return nil
}

func Wiki_template_validate_groups(groups map[string][]string) *tool.Api_error {
	if len(groups) > wiki_template_group_limit {
		return tool.Api_error_general("invalid data")
	}
	for name, permissions := range groups {
		if name == "" || len(name) > 128 || strings.ContainsAny(name, "\r\n") || tool.HTML_escape(name) != name {
			return tool.Api_error_general("invalid data")
		}
		if tool.Auth_group_name_default(name) || tool.Auth_group_name_reserved(name) {
			return tool.Api_error_general("invalid data")
		}
		if len(permissions) > wiki_template_permission_limit {
			return tool.Api_error_general("invalid data")
		}
		for _, permission := range permissions {
			if !tool.Auth_permission_name(permission) {
				return tool.Api_error_general("invalid data")
			}
		}
	}
	return nil
}

func Wiki_template_save_group(tx *sql.Tx, name string, permissions []string) error {
	if _, err := tx.Exec(tool.DB_change("delete from alist where name = ?"), name); err != nil {
		return err
	}
	selected := map[string]bool{}
	for _, permission := range permissions {
		if permission == "nothing" || selected[permission] {
			continue
		}
		selected[permission] = true
		if _, err := tx.Exec(tool.DB_change("insert into alist (name, acl) values (?, ?)"), name, permission); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(tool.DB_change("insert into alist (name, acl) values (?, 'nothing')"), name); err != nil {
		return err
	}
	return nil
}

func Api_wiki_template_import(config tool.Config, raw_data []byte, sections []string) (Api_wiki_template_import_result, *tool.Api_error) {
	return_data := Api_wiki_template_import_result{}
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if len(raw_data) == 0 || len(raw_data) > wiki_template_max_size {
		return return_data, tool.Api_error_general("invalid data")
	}

	template := Wiki_template_file{}
	if err := stdjson.Unmarshal(raw_data, &template); err != nil || template.Version != wiki_template_version {
		return return_data, tool.Api_error_general("invalid data")
	}

	available := map[string]bool{}
	if template.Main != nil {
		available["main"] = true
	}
	if template.Phrase != nil {
		available["phrase"] = true
	}
	if template.Permission_group != nil {
		available["permission_groups"] = true
	}
	if len(available) == 0 {
		return return_data, tool.Api_error_general("invalid data")
	}

	if len(sections) == 0 {
		for section := range available {
			sections = append(sections, section)
		}
	}
	sections, ok := Wiki_template_section_normalize(sections)
	if !ok || len(sections) == 0 {
		return return_data, tool.Api_error_general("invalid data")
	}
	for _, section := range sections {
		if !Wiki_template_section_allowed(db, config.IP, section) {
			return return_data, tool.Api_error_require_auth("")
		}
	}

	use_main := false
	use_phrase := false
	use_groups := false
	for _, section := range sections {
		switch section {
		case "main":
			if !available[section] {
				return return_data, tool.Api_error_general("invalid data")
			}
			use_main = true
			if api_err := Wiki_template_validate_main(db, template.Main); api_err != nil {
				return return_data, api_err
			}
		case "phrase":
			if !available[section] {
				return return_data, tool.Api_error_general("invalid data")
			}
			use_phrase = true
			if api_err := Wiki_template_validate_phrase(template.Phrase); api_err != nil {
				return return_data, api_err
			}
		case "permission_groups":
			if !available[section] {
				return return_data, tool.Api_error_general("invalid data")
			}
			use_groups = true
			if api_err := Wiki_template_validate_groups(template.Permission_group); api_err != nil {
				return return_data, api_err
			}
		}
	}

	imported := 0
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		if use_main {
			for name, value := range template.Main {
				Setting_save_value(tx, name, "", value)
				imported++
			}
		}
		if use_phrase {
			for name, value := range template.Phrase {
				if strings.HasSuffix(name, "_markup") {
					value = Setting_markup_trusted_storage_value(value)
				}
				Setting_save_value(tx, name, "", value)
				imported++
			}
		}
		if use_groups {
			for name, permissions := range template.Permission_group {
				if err := Wiki_template_save_group(tx, name, permissions); err != nil {
					return err
				}
				imported++
			}
		}
		tool.Do_insert_auth_history(tx, config.IP, "wiki_template_import")
		return nil
	}); err != nil {
		return return_data, tool.Api_error_general("")
	}

	return_data.Response = tool.Api_status_ok
	return_data.Imported = imported
	return return_data, nil
}
