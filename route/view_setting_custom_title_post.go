package route

import (
	"strings"

	"opennamu/route/tool"
)

func View_setting_custom_title_post(config tool.Config, form map[string]string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	action := strings.TrimSpace(form["action"])
	var api_err *tool.Api_error
	if action == "grant" || action == "revoke" || action == "clear" {
		api_err = Api_custom_title_grant_post(config, form)
	} else {
		api_err = Api_custom_title_post(config, form)
	}
	if api_err != nil && (api_err.Code == "custom title configuration" || api_err.Code == "custom title grant") {
		return tool.Get_error_page(db, config, api_err.Code)
	}
	return tool.Api_post_redirect_error(db, config, api_err, "/setting/custom_title")
}
