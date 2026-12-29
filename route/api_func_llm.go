package route

import (
	"opennamu/route/tool"
	"strings"
)

type Api_func_llm_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

func Api_func_llm(config tool.Config, prompt string) Api_func_llm_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return Api_func_llm_result{Response: tool.Api_status_require_auth}
	}

	api_key := User_value(db, config.IP, "llm_api_key")
	if strings.TrimSpace(api_key) == "" {
		return Api_func_llm_result{Response: tool.Api_status_error, Data: "invalid data"}
	}

	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return Api_func_llm_result{Response: tool.Api_status_invalid}
	}
	if tool.Get_len(prompt) > 1000 {
		prompt = tool.Get_slice(prompt, 0, 1000)
	}

	answer, err := Api_google("gemini-pro", prompt, api_key)
	if err != nil {
		return Api_func_llm_result{Response: tool.Api_status_error, Data: "ai"}
	}

	return Api_func_llm_result{Response: tool.Api_status_ok, Data: answer}
}
