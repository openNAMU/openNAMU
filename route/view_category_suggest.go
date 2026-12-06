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

// Category_suggestion_inline_html renders the compact right-side disclosure
// used in the document category row. It intentionally omits the label so the
// real categories stay visually distinct from suggestions.
func Category_suggestion_inline_html(db *sql.DB, doc_name string, suggestions []Category_suggestion, ai_form string) string {
	data := ""
	for _, suggestion := range suggestions {
		suggestion_label := suggestion.Label
		if suggestion_label == "" {
			suggestion_label = strings.TrimPrefix(suggestion.Name, "category:")
		}
		if suggestion.Name == "" || suggestion_label == "" {
			continue
		}
		if data != "" {
			data += " "
		}
		data += `<a href="/category/add/document/` +
			tool.Base64_encode(doc_name) + `/` +
			tool.Base64_encode(suggestion.Name) + `" style="color: dodgerblue;">` +
			tool.HTML_escape(suggestion_label) + `</a>`
	}
	if ai_form != "" {
		if data != "" {
			data += " "
		}
		data += ai_form
	}
	if data == "" {
		return ""
	}

	label := "category_suggestion"
	if db != nil {
		label = tool.Get_language(db, "category_suggestion", true)
	}
	return `<details class="opennamu_category_suggestion_area" style="display: inline-flex; flex-direction: row-reverse; align-items: center; gap: 4px; float: right;">` +
		`<summary aria-label="` + tool.HTML_escape(label) + `" title="` + tool.HTML_escape(label) + `" style="cursor: pointer; list-style: none;">🤖</summary>` +
		`<span style="display: inline-flex; gap: 6px; white-space: nowrap;">` + data + `</span>` +
		`</details>`
}
