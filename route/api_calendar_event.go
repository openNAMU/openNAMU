package route

import (
	"opennamu/route/tool"
)

// Api_calendar_event_result는 일정 조회 결과다.
type Api_calendar_event_result struct {
	Response tool.Api_status   `json:"response"`
	Data     map[string]string `json:"data,omitempty"`
	Editable bool              `json:"editable"`
}

func Api_calendar_event(config tool.Config, id string, code string) (Api_calendar_event_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_calendar_event_result{}
	if !Calendar_view_allowed(db, config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	id, id_ok := Calendar_id_normalize(id)
	code, code_ok := Calendar_code_normalize(code)
	if !id_ok || !code_ok {
		return return_data, tool.Api_error_not_exist("event")
	}

	event_data, event_exists := Calendar_event_get(db, id, code)
	if !event_exists {
		return return_data, tool.Api_error_not_exist("event")
	}

	calendar_data, calendar_exists := Calendar_meta_get(db, id)
	if !calendar_exists {
		return return_data, tool.Api_error_not_exist("calendar")
	}

	if event_data["user"] != "" {
		event_data["user_render"] = tool.Get_user_profile_image_ui(db, event_data["user"]) + tool.IP_parser(db, event_data["user"], config.IP)
	}

	return_data.Response = tool.Api_status_ok
	return_data.Data = event_data
	return_data.Editable = Calendar_manage_allowed(db, config, calendar_data["owner"], event_data["user"])
	return return_data, nil
}
