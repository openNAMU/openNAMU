package route

import (
	stdjson "encoding/json"
	"strings"

	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

type Api_w_render_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
	Js_data  string          `json:"js_data"`
}

func Api_w_render(config tool.Config, doc_name string, raw_data string, render_type string, option string) (Api_w_render_result, *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if render_type == "backlink" {
		auth_info := config.Auth_info
		if auth_info == nil {
			auth_info = tool.Get_auth_info(db, config.IP)
		}
		if !tool.Check_acl_with_auth(db, doc_name, "", "document_edit", config.IP, auth_info) {
			return Api_w_render_result{}, tool.Api_error_require_auth("")
		}
	}

	parameter_data := map[string]any{}
	if option != "" {
		_ = stdjson.Unmarshal([]byte(option), &parameter_data)
	}
	if parameter_data == nil {
		parameter_data = map[string]any{}
	}
	parameter_data["__opennamu_skin_set"] = Get_render_setting_parameter(db, config)
	if strings.Contains(strings.ToLower(raw_data), "[username") {
		parameter_data["ip"] = config.IP
	}

	if render_type == "backlink" {
		backlink_mutex.Lock()
		defer backlink_mutex.Unlock()

		saved_data := ""
		if !tool.Query_row_DB(db, "select data from data where "+tool.Exact_binary_eq("title"), []any{&saved_data}, doc_name) {
			return Api_w_render_result{}, tool.Api_error_not_exist("")
		}
		raw_data = saved_data
	}

	data := markup.Get_render_with_requester(db, doc_name, raw_data, render_type, parameter_data, config.IP)
	if render_type != "backlink" {
		rendered_data := data["data"]
		rendered_data = Apply_render_setting_data(db, config, rendered_data)
		data["data"] = Get_render_setting_css(db, config) + rendered_data
	}
	return Api_w_render_result{Response: tool.Api_status_ok, Data: data["data"], Js_data: data["js_data"]}, nil
}
