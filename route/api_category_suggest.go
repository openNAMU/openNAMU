package route

import (
	"database/sql"
	"sort"
	"strings"

	"opennamu/route/tool"
)

const (
	category_suggestion_limit           = 5
	category_suggestion_enabled_setting = "category_suggestion_enabled"
)

// Category_suggestion_enabled reports whether related-document category
// suggestions are enabled. It is independent from related_document_enabled.
func Category_suggestion_enabled(db *sql.DB) bool {
	return tool.Get_setting_value_exact(db, category_suggestion_enabled_setting, "", "1") != "0"
}

// Category_suggestion is a category inferred from documents related to the
// current document. Count is the number of related documents that use it.
type Category_suggestion struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Api_category_suggest recommends categories from related documents. It reuses
// the existing related-document pipeline for search, ACL, redirect and
// namespace filtering, then aggregates the related documents' categories.
// Api_category_suggest_result는 관련 문서 기반 분류 추천 결과다.
type Api_category_suggest_result struct {
	Response tool.Api_status       `json:"response"`
	Data     []Category_suggestion `json:"data"`
}

func Api_category_suggest(config tool.Config, doc_name string) (return_data Api_category_suggest_result, api_err *tool.Api_error) {
	return_data = Api_category_suggest_result{Response: tool.Api_status_error, Data: []Category_suggestion{}}
	defer func() {
		if recovered := recover(); recovered != nil {
			return_data = Api_category_suggest_result{Response: tool.Api_status_error, Data: []Category_suggestion{}}
			api_err = tool.Api_error_general("")
		}
	}()

	doc_name = strings.TrimSpace(doc_name)
	if doc_name == "" || Related_is_namespace(doc_name) {
		return return_data, tool.Api_error_general("invalid document")
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !Category_suggestion_enabled(db) {
		return_data.Response = tool.Api_status_ok
		return return_data, nil
	}

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}
	if !tool.Check_permission(db, "category_manual", config.IP) ||
		!tool.Check_acl(db, doc_name, "", "document_edit", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	raw_data, exists := tool.Get_data_content(db, doc_name)
	if !exists {
		return return_data, tool.Api_error_not_exist("")
	}

	related_api, related_err := Api_w_related_core_with_db(db, config, doc_name, raw_data)
	if related_err != nil {
		if related_err.Status == tool.Api_status_require_auth {
			return return_data, tool.Api_error_require_auth("")
		}
		return return_data, tool.Api_error_general("related document search failed")
	}

	return_data.Response = tool.Api_status_ok
	return_data.Data = Category_suggest_from_names(db, config, doc_name, related_api.Data)

	return return_data, nil
}

// Category_suggest_from_names aggregates categories from the given related
// documents. It excludes the document itself, namespaces, unreadable documents
// and categories already attached to the document.
func Category_suggest_from_names(db *sql.DB, config tool.Config, doc_name string, related_names []string) []Category_suggestion {
	suggestions := []Category_suggestion{}
	if db == nil {
		return suggestions
	}

	names := make([]string, 0, len(related_names))
	seen_names := map[string]bool{}
	for _, name := range related_names {
		name = strings.TrimSpace(name)
		if name == "" || name == doc_name || seen_names[name] || Related_is_namespace(name) {
			continue
		}
		if !tool.Check_acl(db, name, "", "render", config.IP) {
			continue
		}
		seen_names[name] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return suggestions
	}

	existing := Category_suggestion_existing(db, doc_name)
	placeholders := make([]string, 0, len(names))
	args := make([]any, 0, len(names))
	for _, name := range names {
		placeholders = append(placeholders, "?")
		args = append(args, name)
	}

	rows := tool.Query_DB(
		db,
		"select link, title from back where link in ("+strings.Join(placeholders, ",")+") and type in ('cat', 'cat_manual')",
		args...,
	)
	defer rows.Close()

	counts := map[string]int{}
	labels := map[string]string{}
	seen_pairs := map[string]bool{}
	for rows.Next() {
		doc_name_row := ""
		category_name := ""
		if err := rows.Scan(&doc_name_row, &category_name); err != nil {
			continue
		}
		name := Category_manual_name(category_name)
		if name == "" || existing[name] {
			continue
		}
		pair_key := doc_name_row + "\x00" + name
		if seen_pairs[pair_key] {
			continue
		}
		seen_pairs[pair_key] = true
		counts[name]++
		labels[name] = strings.TrimPrefix(name, "category:")
	}
	if err := rows.Err(); err != nil {
		return suggestions
	}

	for name, count := range counts {
		suggestions = append(suggestions, Category_suggestion{
			Name:  name,
			Label: labels[name],
			Count: count,
		})
	}
	sort.Slice(suggestions, func(left int, right int) bool {
		if suggestions[left].Count != suggestions[right].Count {
			return suggestions[left].Count > suggestions[right].Count
		}
		return suggestions[left].Name < suggestions[right].Name
	})
	if len(suggestions) > category_suggestion_limit {
		suggestions = suggestions[:category_suggestion_limit]
	}

	return suggestions
}

func Category_suggestion_existing(db *sql.DB, doc_name string) map[string]bool {
	existing := map[string]bool{}
	rows := tool.Query_DB(
		db,
		"select title from back where link = ? and type in ('cat', 'cat_manual')",
		doc_name,
	)
	defer rows.Close()

	for rows.Next() {
		category_name := ""
		if err := rows.Scan(&category_name); err != nil {
			continue
		}
		if name := Category_manual_name(category_name); name != "" {
			existing[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		return existing
	}
	return existing
}
