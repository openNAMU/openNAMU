package route

import (
	"opennamu/route/tool"
)

func Api_func_alarm_post(config tool.Config, from string, to string, data string) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	tool.Send_alarm(db, from, to, data)

	return nil
}
