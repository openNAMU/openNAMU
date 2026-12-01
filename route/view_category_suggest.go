package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

// Category_suggestion_html renders suggested categories as links to the
// existing manual-category add form, prefilled with the category name.
func Category_suggestion_html(db *sql.DB, doc_name string, suggestions []Category_suggestion, label_key ...string) string {
	if len(suggestions) == 0 {
		return ""
	}

	key := "category_suggestion"
	if len(label_key) > 0 && label_key[0] != "" {
		key = label_key[0]
	}
	label := ""
	if db != nil {
		label = tool.Get_language(db, key, true)
	}
	if label == "" {
		label = key
	}

	data := `<span class="opennamu_category_suggestion">` + tool.HTML_escape(label) + ": "
	written := 0
	for _, suggestion := range suggestions {
		suggestion_label := suggestion.Label
		if suggestion_label == "" {
			suggestion_label = strings.TrimPrefix(suggestion.Name, "category:")
		}
		if suggestion.Name == "" || suggestion_label == "" {
			continue
		}
		if written > 0 {
			data += " "
		}
		data += Category_suggestion_add_link(doc_name, suggestion_label, suggestion.Name)
		written++
	}
	if written == 0 {
		return ""
	}
	return data + `</span>`
}

func Category_suggestion_add_link(doc_name string, label string, category_name string) string {
	return `<a href="/category/add/document/` +
		tool.Base64_encode(doc_name) + `/` +
		tool.Base64_encode(category_name) + `">` +
		tool.HTML_escape(label) + `</a>`
}
