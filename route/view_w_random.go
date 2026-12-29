package route

import (
	"opennamu/route/tool"
)

func View_w_random(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data := Api_w_random(config)
	if api_data.Response != tool.Api_status_ok {
		return tool.Get_error_page(db, config, "not found")
	}

	title := api_data.Data

	redirect := tool.Get_redirect("/w/" + tool.Url_parser(title))

	return redirect
}

func View_w_random_category(config tool.Config, category_name string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	api_data := Api_w_random_category(config, category_name)
	title := api_data.Data
	if title == "" {
		return tool.Get_redirect("/w/" + tool.Url_parser(category_name))
	}

	redirect := tool.Get_redirect("/w/" + tool.Url_parser(title))

	return redirect
}
