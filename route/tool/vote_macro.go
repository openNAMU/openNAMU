package tool

import (
	"database/sql"
	"strings"
)

// Vote_macro_html renders the document macro [vote(id)] as a small card that
// links to the vote page, so a document can embed a vote without writing the
// link itself. A missing or unknown vote keeps the id visible in the label.
func Vote_macro_html(db *sql.DB, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}

	href := "/vote/" + Url_parser(id)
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
