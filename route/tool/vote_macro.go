package tool

import (
	"database/sql"
	"strings"
)

func Vote_macro_html(db *sql.DB, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}

	href := Url_with_base_path("/vote/" + Url_parser(id))
	label := Get_language(db, "vote", true)
	title := id
	subject := ""
	end_date := ""
	if db != nil {
		if vote, exists := Get_vote_data(db, id); exists {
			if name := strings.TrimSpace(vote["name"]); name != "" {
				title = name
			}
			subject = strings.TrimSpace(vote["subject"])
			end_date = strings.TrimSpace(Get_vote_value(db, id, "end_date"))
		}
	}

	html := `<div class="opennamu_vote_macro"><a href="` + HTML_escape(href) + `">[` + HTML_escape(label) + `] ` + HTML_escape(title) + `</a>`
	if subject != "" {
		html += `<span class="opennamu_vote_macro_subject">` + HTML_escape(subject) + `</span>`
	}
	if end_date != "" {
		html += `<span class="opennamu_vote_macro_end">~ ` + HTML_escape(end_date) + `</span>`
	}

	return html + `</div>`
}
