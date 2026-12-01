package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func View_w_video_check_html(db *sql.DB, video_ids []string) string {
	if len(video_ids) == 0 {
		return ""
	}

	html := `<h2>` + tool.Get_language(db, "youtube_video_dead", true) + `</h2>`
	html += `<p>` + tool.Get_language(db, "youtube_video_dead_help", true) + `</p><ul>`
	for _, video_id := range video_ids {
		html += `<li><a href="` + tool.HTML_escape(tool.Youtube_video_url(video_id)) + `" rel="nofollow noopener">` + tool.HTML_escape(video_id) + `</a></li>`
	}
	html += "</ul>"

	return html
}
