package route

import (
	"opennamu/route/tool"
	"strings"
)

type Api_ai_prompt_post_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
}

func Api_ai_prompt_post(config tool.Config, prompt string, model string) Api_ai_prompt_post_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "ai_use", config.IP) {
		return Api_ai_prompt_post_result{Response: tool.Api_status_require_auth}
	}

	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return Api_ai_prompt_post_result{Response: tool.Api_status_invalid}
	}
	if tool.Get_len(prompt) > 1000 {
		prompt = tool.Get_slice(prompt, 0, 1000)
	}
	if !Ai_enabled(db) {
		return Api_ai_prompt_post_result{Response: tool.Api_status_error, Data: "ai disabled"}
	}

	model = Ai_model_value(db, model)
	answer, err := Api_ai_stream(db, model, prompt)
	if err != nil {
		return Api_ai_prompt_post_result{Response: tool.Api_status_error, Data: "ai"}
	}

	return Api_ai_prompt_post_result{Response: tool.Api_status_ok, Data: answer}
}
