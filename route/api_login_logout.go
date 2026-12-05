package route

import "opennamu/route/tool"

func Api_login_logout(config tool.Config) *tool.Api_error {
	config.Session.Delete("id")

	if err := config.Session.Save(); err != nil {
		return tool.Api_error_general("session delete error")
	}

	return nil
}
