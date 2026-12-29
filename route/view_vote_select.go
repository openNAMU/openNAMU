package route

import (
	"net/url"
	"opennamu/route/tool"
	"strconv"
	"strings"
)

func View_vote_select(config tool.Config, id string, values url.Values) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	api_data, api_err := Api_vote_view(config, id)
	if api_err != nil {
		return tool.Get_redirect("/vote")
	}
	vote := api_data.Data
	data := vote.Data
	type_data := vote.Type
	end_date := vote.End_date
	name := vote.Name
	subject := vote.Subject
	if type_data == "close" || type_data == "n_close" || type_data == "secret_close" || (values == nil && !tool.Check_acl(db, "", id, "vote", config.IP)) {
		return tool.Get_redirect("/vote/end/" + tool.Url_parser(id))
	}
	if tool.Vote_user_exists(db, id, type_data, config.IP) {
		return tool.Get_redirect("/vote/end/" + tool.Url_parser(id))
	}
	if end_date != "" && strings.HasPrefix(tool.Get_time(), end_date) == false && strings.Split(tool.Get_time(), " ")[0] > strings.Split(end_date, " ")[0] {
		return tool.Get_redirect("/vote/end/" + tool.Url_parser(id))
	}
	options := Vote_options(data)
	if values != nil {
		api_err := Api_vote_select_post(config, id, values.Get("vote_data"))
		if api_err != nil {
			if api_err.Status == tool.Api_status_not_exist {
				return tool.Get_redirect("/vote")
			}
			if api_err.Status == tool.Api_status_error {
				return tool.Get_redirect("/vote/" + tool.Url_parser(id))
			}
		}
		return tool.Get_redirect("/vote/end/" + tool.Url_parser(id))
	}
	body := `<h2>` + tool.HTML_escape(name) + `</h2>`
	if subject != "" {
		body += `<b>` + tool.HTML_escape(subject) + `</b><hr class="main_hr">`
	}
	if end_date != "" {
		body += `<span>~ ` + tool.HTML_escape(end_date) + `</span><hr class="main_hr">`
	}
	body += `<form method="post"><select name="vote_data">`
	for index, option := range options {
		body += `<option value="` + strconv.Itoa(index) + `">` + tool.HTML_escape(option) + `</option>`
	}
	body += `</select><hr class="main_hr"><button type="submit">` + tool.Get_language(db, "send", true) + `</button></form>`
	return Vote_page(db, config, tool.Get_language(db, "vote", true), body)
}
