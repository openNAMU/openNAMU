package route

import (
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"opennamu/route/tool"
)

const (
	alarm_document_message_limit  = 4000
	alarm_document_recipient_step = 100
)

// Alarm_document_normalize_scope validates the recipient range option.
func Alarm_document_normalize_scope(scope string, recent_days int) (string, int, bool) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	switch scope {
	case "", "all":
		return "all", 0, true
	case "recent":
		if recent_days < 1 || recent_days > 3650 {
			return "", 0, false
		}
		return "recent", recent_days, true
	default:
		return "", 0, false
	}
}

// Alarm_document_resolve_title resolves the stored title using the same
// case-insensitive link rule as document reads. A missing document (for
// example a deleted page that still has history) keeps the requested name.
func Alarm_document_resolve_title(db *sql.DB, doc_name string) (string, bool) {
	title := strings.TrimSpace(doc_name)
	if title == "" {
		return "", false
	}

	link_case_insensitive := ""
	tool.QueryRow_DB(
		db,
		"select data from other where name = 'link_case_insensitive'",
		[]any{&link_case_insensitive},
	)
	if link_case_insensitive != "" {
		actual := ""
		if tool.QueryRow_DB(db, "select title from data where title = ? collate nocase limit 1", []any{&actual}, title) {
			title = actual
		}
	}

	_, exists := tool.Get_data_title(db, title)
	return title, exists
}

// Alarm_document_message normalizes the administrator-authored content.
func Alarm_document_message(data string) (string, bool) {
	message := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n"))
	if message == "" || tool.Get_len(message) > alarm_document_message_limit {
		return "", false
	}
	return message, true
}

// Alarm_document_recipients collects the registered contributors of a
// document. IP users, system actors, hidden revisions and the sender are
// excluded; banned users are still included.
func Alarm_document_recipients(db *sql.DB, title string, sender string, scope string, recent_days int) ([]string, int, error) {
	if scope != "all" && scope != "recent" {
		return nil, 0, errors.New("invalid scope")
	}
	if scope == "recent" && (recent_days < 1 || recent_days > 3650) {
		return nil, 0, errors.New("invalid recent days")
	}

	query := "select distinct ip from history where title = ? and ip != '' and coalesce(hide, '') = ''"
	args := []any{title}
	if scope == "recent" {
		cutoff := time.Now().AddDate(0, 0, -recent_days).Format("2006-01-02 15:04:05")
		query += " and date >= ?"
		args = append(args, cutoff)
	}

	rows := tool.Query_DB(db, query, args...)
	defer rows.Close()

	candidates := []string{}
	seen := map[string]bool{}
	for rows.Next() {
		name := ""
		if rows.Scan(&name) != nil {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		candidates = append(candidates, name)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	total := len(candidates)
	filtered := make([]string, 0, len(candidates))
	for _, name := range candidates {
		if name == sender || name == tool.Invalid_remote_address || strings.HasPrefix(name, "tool:") {
			continue
		}
		if tool.IP_or_user(name) {
			continue
		}
		filtered = append(filtered, name)
	}

	registered := map[string]bool{}
	for start := 0; start < len(filtered); start += alarm_document_recipient_step {
		end := start + alarm_document_recipient_step
		if end > len(filtered) {
			end = len(filtered)
		}
		batch := filtered[start:end]

		placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(batch)), ", ")
		batch_args := make([]any, len(batch))
		for index, name := range batch {
			batch_args[index] = name
		}

		user_rows := tool.Query_DB(
			db,
			"select id from user_set where name = 'pw' and id in ("+placeholders+")",
			batch_args...,
		)
		for user_rows.Next() {
			id := ""
			if user_rows.Scan(&id) == nil {
				registered[id] = true
			}
		}
		if err := user_rows.Err(); err != nil {
			user_rows.Close()
			return nil, 0, err
		}
		user_rows.Close()
	}

	recipients := []string{}
	for _, name := range filtered {
		if registered[name] {
			recipients = append(recipients, name)
		}
	}
	sort.Strings(recipients)

	return recipients, total, nil
}

// Alarm_document_prepare_result는 문서 알림 준비 결과다.
type Alarm_document_prepare_result struct {
	Response    tool.Api_status `json:"response"`
	Exists      bool            `json:"exists,omitempty"`
	Title       string          `json:"title,omitempty"`
	Message     string          `json:"message,omitempty"`
	Scope       string          `json:"scope,omitempty"`
	Recent_days int             `json:"recent_days,omitempty"`
	Recipients  []string        `json:"data,omitempty"`
	Count       int             `json:"count,omitempty"`
	Total       int             `json:"total,omitempty"`
	Skipped     int             `json:"skipped,omitempty"`
}

// Alarm_document_prepare validates the request and collects the recipients.
func Alarm_document_prepare(db *sql.DB, config tool.Config, doc_name string, data string, scope string, recent_days int) Alarm_document_prepare_result {
	result := Alarm_document_prepare_result{Response: tool.Api_status_error}
	if !tool.Check_permission(db, "alarm_send", config.IP) {
		result.Response = tool.Api_status_require_auth
		return result
	}

	title, exists := Alarm_document_resolve_title(db, doc_name)
	if title == "" {
		result.Response = tool.Api_status_invalid
		return result
	}
	if exists && !tool.Check_acl(db, title, "", "render", config.IP) {
		result.Response = tool.Api_status_require_auth
		return result
	}

	normalized_scope, normalized_days, ok := Alarm_document_normalize_scope(scope, recent_days)
	if !ok {
		result.Response = tool.Api_status_invalid
		return result
	}
	message, ok := Alarm_document_message(data)
	if !ok {
		result.Response = tool.Api_status_invalid
		return result
	}

	recipients, total, err := Alarm_document_recipients(db, title, config.IP, normalized_scope, normalized_days)
	if err != nil {
		result.Response = tool.Api_status_error
		return result
	}
	if len(recipients) > tool.Alarm_document_recipient_cap {
		result.Response = tool.Api_status("too_many")
		result.Count = len(recipients)
		return result
	}

	result.Response = tool.Api_status_ok
	result.Title = title
	result.Exists = exists
	result.Message = message
	result.Scope = normalized_scope
	result.Recent_days = normalized_days
	result.Recipients = recipients
	result.Count = len(recipients)
	result.Total = total
	result.Skipped = total - len(recipients)
	return result
}

// Api_alarm_document_preview returns the recipients for the confirmation step.
func Api_alarm_document_preview(config tool.Config, doc_name string, data string, scope string, recent_days int) Alarm_document_prepare_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return Alarm_document_prepare(db, config, doc_name, data, scope, recent_days)
}

// Api_alarm_document_send validates again and enqueues the background send.
func Api_alarm_document_send(config tool.Config, doc_name string, data string, scope string, recent_days int) Alarm_document_prepare_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	prepared := Alarm_document_prepare(db, config, doc_name, data, scope, recent_days)
	if prepared.Response != tool.Api_status_ok {
		return prepared
	}

	title := prepared.Title
	message := prepared.Message
	recipients := prepared.Recipients
	if len(recipients) == 0 {
		return Alarm_document_prepare_result{Response: tool.Api_status_ok, Count: 0}
	}

	body := `<a href="/w/` + tool.Url_parser(title) + `" rel="nofollow noopener">` + tool.HTML_escape(title) + `</a><br>` + message
	job := tool.Alarm_document_job{
		Sender:     config.IP,
		Display:    tool.Get_language(db, "admin", true),
		Doc_name:   title,
		Message:    body,
		Recipients: recipients,
	}
	if !tool.Queue_alarm_document_job(job) {
		return Alarm_document_prepare_result{Response: tool.Api_status("busy")}
	}

	tool.Do_insert_auth_history(db, config.IP, "alarm_document ("+title+", "+strconv.Itoa(len(recipients))+")")

	return Alarm_document_prepare_result{Response: tool.Api_status_ok, Count: len(recipients)}
}
