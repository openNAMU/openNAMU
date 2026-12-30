package route

import (
	"database/sql"
	"net/url"
	"strconv"
	"strings"
	"time"

	"opennamu/route/tool"
)

func Api_setting_external_post(config tool.Config, form map[string]string) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_external", config.IP) {
		return tool.Api_error_require_auth("")
	}
	provider_raw, provider_exists := form["recaptcha_ver"]
	provider, provider_supported := tool.Captcha_provider_normalize(provider_raw)
	if !provider_exists || !provider_supported {
		return tool.Api_error_general("captcha configuration")
	}
	if provider == "" {
		provider = "v2"
	}
	form["recaptcha_ver"] = provider

	for _, name := range []string{"recaptcha", "sec_re", "altcha_sec_re"} {
		value, exists := form[name]
		preserve_current := !exists || (name != "recaptcha" && strings.TrimSpace(value) == "")
		if !preserve_current {
			continue
		}
		current_value, err := tool.Captcha_setting_value_unique(db, name)
		if err != nil {
			return tool.Api_error_general("captcha configuration")
		}
		form[name] = current_value
	}
	if err := tool.Captcha_config_validate(provider, form["recaptcha"], form["sec_re"], form["altcha_sec_re"]); err != nil {
		return tool.Api_error_general("captcha configuration")
	}
	if form["ai_provider"] != "openai" && form["ai_provider"] != "google" && form["ai_provider"] != "openrouter" {
		form["ai_provider"] = "ollama"
	}
	if _, exists := form["ollama_url"]; !exists {
		form["ollama_url"] = tool.Get_setting_value(db, "ollama_url", "", "")
	}
	ollama_url, ollama_url_ok := Normalize_ollama_url(form["ollama_url"])
	if !ollama_url_ok {
		return tool.Api_error_general("invalid data")
	}
	form["ollama_url"] = ollama_url
	if _, exists := form["openrouter_url"]; !exists {
		form["openrouter_url"] = tool.Get_setting_value(db, "openrouter_url", "", "")
	}
	openrouter_url, openrouter_url_ok := Normalize_http_base_url(form["openrouter_url"])
	if !openrouter_url_ok {
		return tool.Api_error_general("invalid data")
	}
	form["openrouter_url"] = openrouter_url
	if _, exists := form["openrouter_max_tokens"]; !exists {
		form["openrouter_max_tokens"] = strconv.Itoa(Get_openrouter_max_tokens(db))
	}
	max_tokens, max_tokens_ok := Normalize_openrouter_max_tokens(form["openrouter_max_tokens"])
	if !max_tokens_ok {
		return tool.Api_error_general("invalid data")
	}
	form["openrouter_max_tokens"] = strconv.Itoa(max_tokens)
	if _, exists := form["openrouter_reasoning"]; !exists {
		form["openrouter_reasoning"] = Get_openrouter_reasoning(db)
	}
	reasoning, reasoning_ok := Normalize_openrouter_reasoning(form["openrouter_reasoning"])
	if !reasoning_ok {
		return tool.Api_error_general("invalid data")
	}
	form["openrouter_reasoning"] = reasoning
	if _, exists := form["openrouter_timeout"]; !exists {
		form["openrouter_timeout"] = strconv.Itoa(int(Get_openrouter_timeout(db) / time.Second))
	}
	timeout, timeout_ok := Normalize_openrouter_timeout(form["openrouter_timeout"])
	if !timeout_ok {
		return tool.Api_error_general("invalid data")
	}
	form["openrouter_timeout"] = strconv.Itoa(timeout)
	if _, exists := form["openrouter_max_concurrency"]; !exists {
		form["openrouter_max_concurrency"] = strconv.Itoa(Get_openrouter_max_concurrency(db))
	}
	max_concurrency, max_concurrency_ok := Normalize_openrouter_max_concurrency(form["openrouter_max_concurrency"])
	if !max_concurrency_ok {
		return tool.Api_error_general("invalid data")
	}
	form["openrouter_max_concurrency"] = strconv.Itoa(max_concurrency)
	for _, name := range []string{"openai_api_key", "google_api_key", "openrouter_api_key"} {
		if strings.TrimSpace(form[name]) == "" {
			form[name] = tool.Get_setting_value(db, name, "", "")
		}
	}
	for _, provider := range Oauth_provider_ids() {
		prefix := "oauth_" + provider + "_"
		secret_name := prefix + "client_secret"
		if strings.TrimSpace(form[secret_name]) == "" {
			form[secret_name] = tool.Get_setting_value(db, secret_name, "", "")
		}
		form[prefix+"client_id"] = strings.TrimSpace(form[prefix+"client_id"])
		form[prefix+"redirect_uri"] = strings.TrimSpace(form[prefix+"redirect_uri"])
		if form[prefix+"redirect_uri"] != "" {
			redirect_url, parse_err := url.Parse(form[prefix+"redirect_uri"])
			if parse_err != nil || (redirect_url.Scheme != "http" && redirect_url.Scheme != "https") || redirect_url.Host == "" {
				return tool.Api_error_general("invalid data")
			}
		}
	}
	smtp_auth_value, smtp_auth_ok := tool.Smtp_auth_normalize(form["smtp_auth"])
	if !smtp_auth_ok {
		return tool.Api_error_general("smtp configuration")
	}
	form["smtp_auth"] = smtp_auth_value
	form["smtp_server"] = strings.TrimSpace(form["smtp_server"])
	form["smtp_from"] = strings.TrimSpace(form["smtp_from"])
	if err := tool.Smtp_setting_validate(form["smtp_server"], form["smtp_auth"], form["smtp_from"]); err != nil {
		return tool.Api_error_general("smtp configuration")
	}
	if strings.TrimSpace(form["smtp_pass"]) == "" {
		form["smtp_pass"] = tool.Get_setting_value(db, "smtp_pass", "", "")
	}
	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		Setting_save_fields(tx, Setting_external_fields(), form)
		tool.Do_insert_auth_history(tx, config.IP, "edit_set (external)")
		return nil
	}); err != nil {
		panic(err)
	}
	return nil
}
