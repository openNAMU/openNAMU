package route

import (
	"net/url"

	"opennamu/route/tool"
)

func View_vote_close(config tool.Config, id string, values url.Values) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)
	if values == nil && !tool.Check_permission(db, "vote", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}
	vote_data, vote_exists := tool.Get_vote_data(db, id)
	if !vote_exists {
		return tool.Get_redirect("/vote")
	}
	type_data := vote_data["type"]
	if values == nil && !tool.Vote_owner_matches(db, id, config.IP) && !tool.Check_permission(db, "vote_manage", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}
	next := "n_close"
	switch type_data {
	case "n_close":
		next = "n_open"
	case "close":
		next = "open"
	case "open":
		next = "close"
	case "secret_close":
		next = "secret_open"
	case "secret_open":
		next = "secret_close"
	}
	if values == nil {
		action := "close_vote"
		if next == "open" || next == "n_open" || next == "secret_open" {
			action = "open_vote"
		}
		body := `<form method="post"><button type="submit">` + tool.Get_language(db, action, true) + `</button></form>`
		return Vote_page(db, config, tool.Get_language(db, action, true), body)
	}
	api_data := Api_vote_close_post(config, id)
	if api_data["response"] == "require auth" {
		return tool.Get_error_page(db, config, "auth")
	}
	if api_data["response"] != "ok" {
		return tool.Get_redirect("/vote")
	}
	next, _ = api_data["data"].(string)
	if next == "open" || next == "n_open" || next == "secret_open" {
		return tool.Get_redirect("/vote/end/" + tool.Url_parser(id))
	}
	return tool.Get_redirect("/vote")
}
