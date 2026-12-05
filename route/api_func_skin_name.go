package route

import (
	"path/filepath"

	"opennamu/route/tool"
)

// Api_func_skin_name_result는 스킨 이름 결과다.
type Api_func_skin_name_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_func_skin_name(config tool.Config, set_n string) Api_func_skin_name_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	skin_name := tool.Get_use_skin_name_session(db, config.IP, config.Session)

	new_data := Api_func_skin_name_result{Response: tool.Api_status_ok, Data: skin_name}
	if set_n == "0" {
		new_data.Data = filepath.Join("views", skin_name, "index.html")
	}

	return new_data
}
