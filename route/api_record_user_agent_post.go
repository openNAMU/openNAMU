package route

import "opennamu/route/tool"

func Api_record_user_agent_post(config tool.Config, user_name string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	tool.Record_user_agent(db, user_name, config.IP, config.UserAgent, tool.Get_time())

	return nil
}
