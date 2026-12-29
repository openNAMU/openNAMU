package route

import "opennamu/route/tool"

func View_setting_sitemap(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_sitemap", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	data := `<form method="post"><button id="opennamu_save_button" type="submit">` + tool.Get_language(db, "create", true) + `</button></form>`
	return Setting_page(db, config, tool.Get_language(db, "sitemap_manual_create", true), data, "setting/sitemap_set")
}
