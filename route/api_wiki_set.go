package route

import "opennamu/route/tool"

type Api_wiki_set_result struct {
	Response tool.Api_status `json:"response"`
	Data     map[string]any  `json:"data"`
}

func Api_wiki_set(config tool.Config) Api_wiki_set_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	wiki_set := tool.Get_wiki_set(db, config.IP, config.Session, config.Cookies)
	data := map[string]any{
		"skin":           tool.Get_use_skin_name_session(db, config.IP, config.Session),
		"wiki_name":      wiki_set[0],
		"license":        wiki_set[1],
		"logo":           wiki_set[4],
		"head":           wiki_set[5],
		"top_menu":       Wiki_set_top_menu_with_base_path(wiki_set[6]),
		"template_var_1": wiki_set[7],
		"template_var_2": wiki_set[8],
		"template_var_3": wiki_set[9],
	}
	return Api_wiki_set_result{Response: tool.Api_status_ok, Data: data}
}

func Wiki_set_top_menu_with_base_path(value any) any {
	menu, ok := value.([][]string)
	if !ok {
		return value
	}
	converted := make([][]string, len(menu))
	for index, item := range menu {
		converted[index] = append([]string{}, item...)
		if len(converted[index]) >= 2 {
			converted[index][1] = tool.Url_with_base_path(converted[index][1])
		}
	}
	return converted
}

type Api_wiki_custom_result struct {
	Response tool.Api_status `json:"response"`
	Data     map[string]any  `json:"data"`
}

func Api_wiki_custom(config tool.Config) Api_wiki_custom_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	wiki_custom := tool.Get_wiki_custom(db, config.IP, config.Session, config.Cookies)
	data := map[string]any{
		"user_icon":    wiki_custom[2],
		"user_name":    wiki_custom[5],
		"user_admin":   wiki_custom[6],
		"user_ban":     wiki_custom[7],
		"notice_count": wiki_custom[8],
		"user_topic":   wiki_custom[11],
		"level":        wiki_custom[13],
	}
	return Api_wiki_custom_result{Response: tool.Api_status_ok, Data: data}
}
