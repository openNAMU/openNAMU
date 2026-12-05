package route

import (
	"opennamu/route/tool"
	"opennamu/route/tool/markup"
)

// Api_list_markup_result는 문법 목록 결과다.
type Api_list_markup_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_list_markup(config tool.Config) Api_list_markup_result {
	data := markup.List_markup()

	return Api_list_markup_result{Response: tool.Api_status_ok, Data: data}
}
