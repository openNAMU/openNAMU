package tool

import (
	"database/sql"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const (
	custom_title_name             = "custom_title"
	custom_title_condition_name   = "custom_title_condition"
	custom_title_grant_name       = "custom_title_grant"
	custom_title_revoke_name      = "custom_title_revoke"
	custom_title_max_label_length = 64
	custom_title_state_grant      = "grant"
	custom_title_state_revoke     = "revoke"
	custom_title_state_clear      = "clear"

	User_title_value_default               = ""
	User_title_value_newbie                = "🌳"
	User_title_value_first_contribute      = "🔰"
	User_title_value_tenth_contribute      = "📝"
	User_title_value_hundredth_contribute  = "🖊️"
	User_title_value_thousandth_contribute = "🏅"
	User_title_value_first_discussion      = "💬"
	User_title_value_tenth_discussion      = "💡"
	User_title_value_hundredth_discussion  = "📢"
	User_title_value_thousandth_discussion = "📜"
	User_title_value_before_admin          = "☑️"
	User_title_value_admin                 = "✅"
	User_title_value_easter_egg            = "🥚"
)

type Custom_title struct {
	Id         string
	Label      string
	Conditions []string
}

func Custom_title_label_validate(data string) (string, bool) {
	data = strings.TrimSpace(data)
	if data == "" || Get_len(data) > custom_title_max_label_length {
		return "", false
	}
	for _, r := range data {
		if r == '\r' || r == '\n' || unicode.IsControl(r) {
			return "", false
		}
	}
	return data, true
}

func Custom_title_legacy_value(data string) bool {
	for _, value := range []string{
		User_title_value_default,
		User_title_value_newbie,
		User_title_value_first_contribute,
		User_title_value_tenth_contribute,
		User_title_value_hundredth_contribute,
		User_title_value_thousandth_contribute,
		User_title_value_first_discussion,
		User_title_value_tenth_discussion,
		User_title_value_hundredth_discussion,
		User_title_value_thousandth_discussion,
		User_title_value_before_admin,
		User_title_value_admin,
		User_title_value_easter_egg,
	} {
		if data == value {
			return true
		}
	}
	return false
}

func Custom_title_condition_normalize(data string) (string, bool) {
	parts := strings.Fields(strings.TrimSpace(data))
	if len(parts) != 2 {
		return "", false
	}
	kind := strings.ToLower(parts[0])
	switch kind {
	case "edit", "post", "discussion", "level":
		value, err := strconv.Atoi(parts[1])
		if err != nil || value < 0 {
			return "", false
		}
		return kind + " " + strconv.Itoa(value), true
	case "group":
		group := parts[1]
		if group == "" || Get_len(group) > 128 {
			return "", false
		}
		for _, r := range group {
			if unicode.IsControl(r) || unicode.IsSpace(r) {
				return "", false
			}
		}
		return kind + " " + group, true
	}
	return "", false
}

func Custom_title_condition_parse(data string) ([]string, bool) {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	data = strings.ReplaceAll(data, "\r", "\n")
	condition_list := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		condition, ok := Custom_title_condition_normalize(line)
		if !ok {
			return nil, false
		}
		if !seen[condition] {
			seen[condition] = true
			condition_list = append(condition_list, condition)
		}
	}
	return condition_list, true
}

func Custom_title_condition_groups_valid(db *sql.DB, conditions []string) bool {
	for _, condition := range conditions {
		parts := strings.Fields(condition)
		if len(parts) != 2 || parts[0] != "group" {
			continue
		}
		group := parts[1]
		if !Auth_group_exists(db, group) && !Auth_group_name_default(group) {
			return false
		}
	}
	return true
}

func Custom_title_condition_validate(db *sql.DB, data string) ([]string, bool) {
	conditions, ok := Custom_title_condition_parse(data)
	if !ok {
		return nil, false
	}
	if !Custom_title_condition_groups_valid(db, conditions) {
		return nil, false
	}
	return conditions, true
}

func Custom_title_id_new(db *sql.DB) string {
	for i := 0; i < 20; i++ {
		id := strings.ToLower(Get_random_key(16))
		if _, exists := Custom_title_get(db, id); !exists {
			return id
		}
	}
	return strings.ToLower(Get_random_key(32))
}

func Custom_title_list(db *sql.DB) []Custom_title {
	labels := map[string]string{}
	for _, row := range Get_setting(db, custom_title_name, "") {
		if len(row) < 2 {
			continue
		}
		label, ok := Custom_title_label_validate(row[0])
		if !ok || row[1] == "" {
			continue
		}
		labels[row[1]] = label
	}
	if len(labels) == 0 {
		return []Custom_title{}
	}
	condition_map := map[string][]string{}
	invalid_conditions := map[string]bool{}
	seen_conditions := map[string]map[string]bool{}
	for _, row := range Get_setting(db, custom_title_condition_name, "") {
		if len(row) < 2 {
			continue
		}
		if _, exists := labels[row[1]]; !exists {
			continue
		}
		condition, ok := Custom_title_condition_normalize(row[0])
		if !ok {
			invalid_conditions[row[1]] = true
			continue
		}
		if seen_conditions[row[1]] == nil {
			seen_conditions[row[1]] = map[string]bool{}
		}
		if seen_conditions[row[1]][condition] {
			continue
		}
		seen_conditions[row[1]][condition] = true
		condition_map[row[1]] = append(condition_map[row[1]], condition)
	}
	titles := make([]Custom_title, 0, len(labels))
	for id, label := range labels {
		if invalid_conditions[id] {
			continue
		}
		titles = append(titles, Custom_title{Id: id, Label: label, Conditions: condition_map[id]})
	}
	sort.Slice(titles, func(i, j int) bool {
		if titles[i].Label == titles[j].Label {
			return titles[i].Id < titles[j].Id
		}
		return titles[i].Label < titles[j].Label
	})
	return titles
}

func Custom_title_get(db *sql.DB, title_id string) (Custom_title, bool) {
	for _, title := range Custom_title_list(db) {
		if title.Id == title_id {
			return title, true
		}
	}
	return Custom_title{}, false
}

func Custom_title_label_available(db *sql.DB, label string, current_id string) bool {
	if Custom_title_legacy_value(label) {
		return false
	}
	for _, title := range Custom_title_list(db) {
		if title.Id != current_id && title.Label == label {
			return false
		}
	}
	return true
}

func Custom_title_override_list(db *sql.DB, user_name string) map[string]string {
	result := map[string]string{}
	if user_name == "" {
		return result
	}
	rows := Query_DB(
		db,
		"select name, data from user_set where id = ? and name in (?, ?)",
		user_name,
		custom_title_grant_name,
		custom_title_revoke_name,
	)
	defer rows.Close()
	for rows.Next() {
		name := ""
		title_id := ""
		if rows.Scan(&name, &title_id) != nil || title_id == "" {
			continue
		}
		if name == custom_title_revoke_name {
			result[title_id] = custom_title_state_revoke
			continue
		}
		if result[title_id] != custom_title_state_revoke {
			result[title_id] = custom_title_state_grant
		}
	}
	return result
}

func Custom_title_eligible_list(db *sql.DB, user_name string) []Custom_title {
	if user_name == "" {
		return []Custom_title{}
	}
	titles := Custom_title_list(db)
	if len(titles) == 0 {
		return []Custom_title{}
	}
	overrides := Custom_title_override_list(db, user_name)
	need_edit := false
	need_post := false
	need_discussion := false
	need_level := false
	need_group := false
	for _, title := range titles {
		if _, exists := overrides[title.Id]; exists {
			continue
		}
		for _, condition := range title.Conditions {
			parts := strings.Fields(condition)
			if len(parts) != 2 {
				continue
			}
			switch parts[0] {
			case "edit":
				need_edit = true
			case "post":
				need_post = true
			case "discussion":
				need_discussion = true
			case "level":
				need_level = true
			case "group":
				need_group = true
			}
		}
	}

	edit_count := 0
	if need_edit {
		edit_count = Str_to_int(Get_history_count(db, user_name))
	}
	post_count := 0
	if need_post {
		post_count = Str_to_int(Get_bbs_post_count(db, user_name))
	}
	discussion_count := 0
	if need_discussion {
		discussion_count = Str_to_int(Get_topic_count(db, user_name))
	}
	level_value := 0
	if need_level {
		level_data := Get_level(db, user_name)
		if len(level_data) > 0 {
			level_value = Str_to_int(level_data[0])
		}
	}
	auth_info := map[string]bool{}
	if need_group {
		auth_info, _ = Get_auth_info_and_name(db, user_name)
	}

	eligible := []Custom_title{}
	for _, title := range titles {
		state := overrides[title.Id]
		if state == custom_title_state_revoke {
			continue
		}
		if state == custom_title_state_grant {
			eligible = append(eligible, title)
			continue
		}
		if len(title.Conditions) == 0 {
			continue
		}
		passed := true
		for _, condition := range title.Conditions {
			parts := strings.Fields(condition)
			if len(parts) != 2 {
				passed = false
				break
			}
			if parts[0] == "group" {
				passed = auth_info["group:"+parts[1]]
			} else {
				threshold, err := strconv.Atoi(parts[1])
				if err != nil {
					passed = false
					break
				}
				switch parts[0] {
				case "edit":
					passed = edit_count >= threshold
				case "post":
					passed = post_count >= threshold
				case "discussion":
					passed = discussion_count >= threshold
				case "level":
					passed = level_value >= threshold
				default:
					passed = false
				}
			}
			if !passed {
				break
			}
		}
		if passed {
			eligible = append(eligible, title)
		}
	}
	return eligible
}

func Custom_title_definition_save(db DB_runner, title_id string, label string, conditions []string) {
	Exec_DB(db, "delete from other where name = ? and coverage = ?", custom_title_name, title_id)
	Exec_DB(db, "delete from other where name = ? and coverage = ?", custom_title_condition_name, title_id)
	Exec_DB(db, "insert into other (name, data, coverage) values (?, ?, ?)", custom_title_name, label, title_id)
	for _, condition := range conditions {
		Exec_DB(db, "insert into other (name, data, coverage) values (?, ?, ?)", custom_title_condition_name, condition, title_id)
	}
}

func Custom_title_definition_delete(db DB_runner, title_id string, label string) {
	Exec_DB(db, "delete from other where name = ? and coverage = ?", custom_title_name, title_id)
	Exec_DB(db, "delete from other where name = ? and coverage = ?", custom_title_condition_name, title_id)
	Exec_DB(db, "delete from user_set where name = ? and data = ?", custom_title_grant_name, title_id)
	Exec_DB(db, "delete from user_set where name = ? and data = ?", custom_title_revoke_name, title_id)
	Exec_DB(db, "delete from user_set where name = 'user_title' and data = ?", label)
}

func Custom_title_label_rename(db DB_runner, old_label string, new_label string) {
	if old_label == new_label {
		return
	}
	Exec_DB(db, "update user_set set data = ? where name = 'user_title' and data = ?", new_label, old_label)
}

func Custom_title_grant_set(db DB_runner, user_name string, title_id string, state string) {
	Exec_DB(db, "delete from user_set where id = ? and name = ? and data = ?", user_name, custom_title_grant_name, title_id)
	Exec_DB(db, "delete from user_set where id = ? and name = ? and data = ?", user_name, custom_title_revoke_name, title_id)
	if state == custom_title_state_grant {
		Exec_DB(db, "insert into user_set (name, id, data) values (?, ?, ?)", custom_title_grant_name, user_name, title_id)
	}
	if state == custom_title_state_revoke {
		Exec_DB(db, "insert into user_set (name, id, data) values (?, ?, ?)", custom_title_revoke_name, user_name, title_id)
	}
}

func Custom_title_user_title_remove(db DB_runner, user_name string, label string) {
	Exec_DB(db, "delete from user_set where id = ? and name = 'user_title' and data = ?", user_name, label)
}
