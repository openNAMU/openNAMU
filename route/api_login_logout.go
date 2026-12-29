package route

import "opennamu/route/tool"

func Api_login_logout(config tool.Config) *tool.Api_error {
	if err := tool.Destroy_session(config.Session); err != nil {
		return tool.Api_error_general("session delete error")
	}

	return nil
}
