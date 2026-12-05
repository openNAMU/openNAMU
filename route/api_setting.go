package route

import (
	"opennamu/route/tool"
)

var bbs_global_acl_fields = []string{
	"bbs_view_acl_all",
	"bbs_acl_all",
	"bbs_edit_acl_all",
	"bbs_comment_acl_all",
}

func Setting_list() map[string]string {
	setting_acl := map[string]string{}

	setting_acl["manage_404_page"] = ""
	setting_acl["manage_404_page_content"] = ""

	setting_acl["bbs_view_acl_all"] = ""
	setting_acl["bbs_acl_all"] = ""
	setting_acl["bbs_edit_acl_all"] = ""
	setting_acl["bbs_comment_acl_all"] = ""

	setting_acl["rankup_condition"] = ""

	return setting_acl
}

// Api_setting_result는 설정 값 조회 결과다.
type Api_setting_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data,omitempty"`
}

func Api_setting(config tool.Config, set_name string, coverage string) (Api_setting_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	setting_acl := Setting_list()
	return_data := Api_setting_result{}

	if val, ok := setting_acl[set_name]; ok {
		if val != "" {
			if !tool.Check_permission(db, "setting_manage", config.IP) {
				return return_data, tool.Api_error_require_auth("")
			}
		}

		return_data.Response = tool.Api_status_ok
		setting_data := tool.Get_setting(db, set_name, coverage)
		if len(setting_data) == 0 {
			default_value := ""
			if set_name == "manage_404_page" {
				default_value = "404_page"
			}
			setting_data = [][]string{{default_value, coverage}}
		}
		return_data.Data = setting_data

		return return_data, nil
	}

	return return_data, tool.Api_error_general("not exist")
}
