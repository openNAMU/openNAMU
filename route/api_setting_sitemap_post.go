package route

import (
	"errors"

	"opennamu/route/tool"
)

// Api_setting_sitemap_result는 사이트맵 생성 결과다.
type Api_setting_sitemap_result struct {
	Response       tool.Api_status `json:"response"`
	Sitemap_count  int             `json:"sitemap_count"`
	Document_count int             `json:"document_count"`
}

func Api_setting_sitemap_post(config tool.Config) (Api_setting_sitemap_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_setting_sitemap_result{}
	if !tool.Check_permission(db, "setting_sitemap", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	sitemap_count, document_count, err := tool.Make_sitemap(db)
	if err != nil {
		if errors.Is(err, tool.Err_sitemap_domain_require) {
			return return_data, tool.Api_error_general("sitemap domain require")
		}

		if !errors.Is(err, tool.Err_sitemap_file_write) && !errors.Is(err, tool.Err_sitemap_file_remove) {
			panic(err)
		}

		return return_data, tool.Api_error_general(err.Error())
	}

	return_data.Response = tool.Api_status_ok
	return_data.Sitemap_count = sitemap_count
	return_data.Document_count = document_count

	return return_data, nil
}
