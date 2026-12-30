package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

func View_setting_external(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_external", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	return View_setting_external_data(db, config, Setting_load_fields(db, Setting_external_fields()))
}

func Setting_external_fields() []setting_field {
	fields := []setting_field{
		{name: "recaptcha"},
		{name: "sec_re"},
		{name: "altcha_sec_re"},
		{name: "smtp_server"},
		{name: "smtp_port"},
		{name: "smtp_security"},
		{name: "smtp_auth", default_value: "auth"},
		{name: "smtp_email"},
		{name: "smtp_pass"},
		{name: "smtp_from"},
		{name: "recaptcha_ver"},
		{name: "ai_enable"},
		{name: "ai_provider", default_value: "ollama"},
		{name: "ollama_url", default_value: ollama_default_url},
		{name: "ai_model"},
		{name: "ai_category_auto"},
		{name: "openai_api_key"},
		{name: "google_api_key"},
		{name: "openrouter_url", default_value: openrouter_default_url},
		{name: "openrouter_max_tokens", default_value: "1024"},
		{name: "openrouter_reasoning", default_value: "default"},
		{name: "openrouter_timeout", default_value: "120"},
		{name: "openrouter_max_concurrency", default_value: "1"},
		{name: "openrouter_api_key"},
		{name: "email_have"},
	}
	for _, provider := range Oauth_provider_ids() {
		prefix := "oauth_" + provider + "_"
		fields = append(fields,
			setting_field{name: prefix + "client_id"},
			setting_field{name: prefix + "client_secret"},
			setting_field{name: prefix + "redirect_uri"},
		)
	}
	return fields
}

func View_setting_external_data(db *sql.DB, config tool.Config, values map[string]string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	recaptcha_labels := map[string]string{
		"v2":            "reCAPTCHA v2",
		"v3":            "reCAPTCHA v3",
		"h":             "hCAPTCHA",
		"cf":            "Turnstile",
		"altcha_low":    "ALTCHA Low",
		"altcha_medium": "ALTCHA Medium",
		"altcha_high":   "ALTCHA High",
	}

	data := strings.Builder{}
	data.WriteString(`<form method="post">`)
	data.WriteString(`<h2>` + lang("captcha") + `</h2>`)
	data.WriteString(`<a href="https://www.google.com/recaptcha/">(` + lang("recaptcha") + `)</a> <a href="https://www.hcaptcha.com/">(` + lang("hcaptcha") + `)</a> <a href="https://altcha.org/">(ALTCHA)</a>` + Main_hr())
	captcha_config, captcha_config_err := tool.Captcha_config_resolve(db)
	provider_selection := captcha_config.Provider
	if captcha_config_err != nil || provider_selection == "" {
		data.WriteString(`<p role="alert">` + lang("captcha_config_error") + `</p>` + Main_hr())
	}
	data.WriteString(`<p>` + lang("altcha_info") + `</p>` + Main_hr())
	data.WriteString(`<label for="recaptcha">` + lang("recaptcha") + ` ` + lang("public_key") + `</label>` + Main_hr())
	data.WriteString(Setting_input("recaptcha", values["recaptcha"], "text") + Main_hr())
	data.WriteString(`<label for="sec_re">` + lang("recaptcha") + ` ` + lang("secret_key") + `</label>` + Main_hr())
	data.WriteString(Setting_input("sec_re", "", "password") + Main_hr())
	data.WriteString(`<label for="altcha_sec_re">` + lang("altcha_secret_key") + `</label>` + Main_hr())
	data.WriteString(Setting_input("altcha_sec_re", "", "password") + Main_hr())
	data.WriteString(`<label for="recaptcha_ver">` + lang("version") + `</label>` + Main_hr())
	provider_options := ""
	if provider_selection == "" {
		provider_options = `<option value="" selected="selected" disabled="disabled">` + tool.HTML_escape(lang("captcha_provider_invalid")) + `</option>`
	}
	provider_options += Setting_options(provider_selection, []string{"v2", "v3", "h", "cf", "altcha_low", "altcha_medium", "altcha_high"}, recaptcha_labels)
	data.WriteString(`<select id="recaptcha_ver" name="recaptcha_ver">` + provider_options + `</select>` + Main_hr())

	data.WriteString(`<h2>` + lang("local_ai") + `</h2>`)
	data.WriteString(`<p>` + lang("ai_external_warning") + `</p>` + Main_hr())
	data.WriteString(`<label><input type="checkbox" name="ai_enable" ` + Setting_checked(values["ai_enable"]) + `> ` + lang("ai_enable") + `</label>` + Main_hr())
	data.WriteString(`<p>` + lang("ai_enable_description") + `</p>` + Main_hr())
	data.WriteString(`<label for="ai_provider">` + lang("ai_provider") + `</label>` + Main_hr())
	data.WriteString(`<select id="ai_provider" name="ai_provider">` + Setting_options(values["ai_provider"], []string{"ollama", "openai", "google", "openrouter"}, map[string]string{
		"ollama":     "Ollama",
		"openai":     "OpenAI",
		"google":     "Google Gemini",
		"openrouter": lang("openai_compatible"),
	}) + `</select>` + Main_hr())
	data.WriteString(`<label for="ollama_url">` + lang("ollama_url") + `</label>` + Main_hr())
	data.WriteString(Setting_input("ollama_url", values["ollama_url"], "text", ollama_default_url) + Main_hr())
	data.WriteString(`<p>` + lang("ollama_url_description") + `</p>` + Main_hr())
	ai_model := values["ai_model"]
	if ai_model == "" {
		ai_model = Ai_default_model(values["ai_provider"])
	}
	data.WriteString(`<label for="ai_model">` + lang("ai_model") + `</label>` + Main_hr())
	data.WriteString(Setting_input("ai_model", ai_model, "text") + Main_hr())
	data.WriteString(`<label><input type="checkbox" name="ai_category_auto" ` + Setting_checked(values["ai_category_auto"]) + `> ` + lang("ai_category_auto") + `</label>` + Main_hr())
	data.WriteString(`<p>` + lang("ai_category_auto_description") + `</p>` + Main_hr())
	data.WriteString(`<label for="openai_api_key">` + lang("openai_api_key") + `</label>` + Main_hr())
	data.WriteString(Setting_input("openai_api_key", "", "password") + Main_hr())
	data.WriteString(`<label for="google_api_key">` + lang("google_api_key") + `</label>` + Main_hr())
	data.WriteString(Setting_input("google_api_key", "", "password") + Main_hr())
	data.WriteString(`<label for="openrouter_url">` + lang("openrouter_url") + `</label>` + Main_hr())
	data.WriteString(Setting_input("openrouter_url", values["openrouter_url"], "text", openrouter_default_url) + Main_hr())
	data.WriteString(`<p>` + lang("openrouter_url_description") + `</p>` + Main_hr())
	data.WriteString(`<label for="openrouter_max_tokens">` + lang("openrouter_max_tokens") + `</label>` + Main_hr())
	data.WriteString(Setting_input("openrouter_max_tokens", values["openrouter_max_tokens"], "text") + Main_hr())
	data.WriteString(`<p>` + lang("openrouter_max_tokens_description") + `</p>` + Main_hr())
	data.WriteString(`<label for="openrouter_reasoning">` + lang("openrouter_reasoning") + `</label>` + Main_hr())
	data.WriteString(`<select id="openrouter_reasoning" name="openrouter_reasoning">` + Setting_options(values["openrouter_reasoning"], []string{"default", "off", "low", "medium", "xhigh"}, map[string]string{
		"default": lang("openrouter_reasoning_default"),
		"off":     lang("openrouter_reasoning_off"),
		"low":     lang("openrouter_reasoning_low"),
		"medium":  lang("openrouter_reasoning_medium"),
		"xhigh":   lang("openrouter_reasoning_xhigh"),
	}) + `</select>` + Main_hr())
	data.WriteString(`<p>` + lang("openrouter_reasoning_description") + `</p>` + Main_hr())
	data.WriteString(`<label for="openrouter_timeout">` + lang("openrouter_timeout") + `</label>` + Main_hr())
	data.WriteString(Setting_input("openrouter_timeout", values["openrouter_timeout"], "text") + Main_hr())
	data.WriteString(`<p>` + lang("openrouter_timeout_description") + `</p>` + Main_hr())
	data.WriteString(`<label for="openrouter_max_concurrency">` + lang("openrouter_max_concurrency") + `</label>` + Main_hr())
	data.WriteString(Setting_input("openrouter_max_concurrency", values["openrouter_max_concurrency"], "text") + Main_hr())
	data.WriteString(`<p>` + lang("openrouter_max_concurrency_description") + `</p>` + Main_hr())
	data.WriteString(`<label for="openrouter_api_key">` + lang("openrouter_api_key") + `</label>` + Main_hr())
	data.WriteString(Setting_input("openrouter_api_key", "", "password") + Main_hr())
	data.WriteString(`<p>` + lang("openrouter_api_key_description") + `</p>` + Main_hr())

	data.WriteString(`<h2>` + lang("email_setting") + `</h2>`)
	data.WriteString(`<a href="/setting/phrase#s-6">(` + lang("text_setting") + `)</a>` + Main_hr())
	data.WriteString(`<label><input type="checkbox" name="email_have" ` + Setting_checked(values["email_have"]) + `> ` + lang("email_required") + `</label>` + Main_hr())
	smtp_auth_value, smtp_auth_ok := tool.Smtp_auth_normalize(values["smtp_auth"])
	if !smtp_auth_ok {
		smtp_auth_value = "auth"
	}

	data.WriteString(`<h3>` + lang("smtp_setting") + `</h3>`)
	data.WriteString(`<a href="https://support.google.com/mail/answer/7126229">(Google)</a>` + Main_hr())
	data.WriteString(`<a href="/setting/email_test">(` + lang("test") + `)</a>` + Main_hr())
	data.WriteString(`<label for="smtp_server">` + lang("smtp_server") + `</label>` + Main_hr())
	data.WriteString(Setting_input("smtp_server", values["smtp_server"], "text") + Main_hr())
	data.WriteString(`<label for="smtp_port">` + lang("smtp_port") + `</label>` + Main_hr())
	data.WriteString(Setting_input("smtp_port", values["smtp_port"], "text") + Main_hr())
	data.WriteString(`<label for="smtp_security">` + lang("smtp_security") + `</label>` + Main_hr())
	data.WriteString(`<select id="smtp_security" name="smtp_security">` + Setting_options(values["smtp_security"], []string{"tls", "starttls", "plain"}, nil) + `</select>` + Main_hr())
	data.WriteString(`<label for="smtp_auth">` + lang("smtp_auth") + `</label>` + Main_hr())
	data.WriteString(`<select id="smtp_auth" name="smtp_auth">` + Setting_options(smtp_auth_value, []string{"auth", "none"}, map[string]string{"auth": lang("smtp_auth_auth"), "none": lang("smtp_auth_none")}) + `</select>` + Main_hr())
	data.WriteString(`<p>` + lang("smtp_auth_help") + `</p>` + Main_hr())
	data.WriteString(`<label for="smtp_email">` + lang("smtp_username") + `</label>` + Main_hr())
	data.WriteString(Setting_input("smtp_email", values["smtp_email"], "text") + Main_hr())
	data.WriteString(`<label for="smtp_pass">` + lang("smtp_password") + `</label>` + Main_hr())
	data.WriteString(Setting_input("smtp_pass", "", "password") + Main_hr())
	data.WriteString(`<label for="smtp_from">` + lang("smtp_from") + `</label>` + Main_hr())
	data.WriteString(Setting_input("smtp_from", values["smtp_from"], "text") + Main_hr())
	data.WriteString(`<p>` + lang("smtp_from_help") + `</p>` + Main_hr())

	oauth_docs := map[string]string{
		"github":  "https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps",
		"gitlab":  "https://docs.gitlab.com/ee/api/oauth2.html",
		"discord": "https://discord.com/developers/docs/topics/oauth2",
		"kakao":   "https://developers.kakao.com/docs/latest/en/kakaologin/common",
		"naver":   "https://developers.naver.com/docs/login/api/api.md",
	}
	for _, provider := range Oauth_provider_ids() {
		prefix := "oauth_" + provider + "_"
		provider_name := lang("oauth_provider_" + provider)
		data.WriteString(`<h2>` + provider_name + ` ` + lang("oauth") + `</h2>`)
		data.WriteString(`<a href="` + oauth_docs[provider] + `">(` + provider_name + `)</a>` + Main_hr())
		data.WriteString(`<p>` + lang("oauth_help") + ` (` + tool.Url_with_base_path(`/login/`+provider+`/callback`) + `)</p>` + Main_hr())
		data.WriteString(`<label for="` + prefix + `client_id">` + lang("oauth_client_id") + `</label>` + Main_hr())
		data.WriteString(Setting_input(prefix+"client_id", values[prefix+"client_id"], "text") + Main_hr())
		data.WriteString(`<label for="` + prefix + `client_secret">` + lang("oauth_client_secret") + `</label>` + Main_hr())
		data.WriteString(Setting_input(prefix+"client_secret", "", "password") + Main_hr())
		data.WriteString(`<label for="` + prefix + `redirect_uri">` + lang("oauth_redirect_uri") + `</label>` + Main_hr())
		data.WriteString(Setting_input(prefix+"redirect_uri", values[prefix+"redirect_uri"], "text") + Main_hr())
	}
	data.WriteString(`<button id="opennamu_save_button" type="submit">` + lang("save") + `</button></form>`)

	return Setting_page(db, config, lang("ext_api_req_set"), data.String(), "setting")
}
