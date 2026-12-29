package route

import (
	"database/sql"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"opennamu/route/tool"
)

type Oauth_provider struct {
	id                 string
	authorize_url      string
	token_url          string
	user_url           string
	scope              string
	use_grant_type     bool
	token_state        bool
	token_redirect_uri bool
}

var oauth_provider_list = []Oauth_provider{
	{
		id:                 "github",
		authorize_url:      "https://github.com/login/oauth/authorize",
		token_url:          "https://github.com/login/oauth/access_token",
		user_url:           "https://api.github.com/user",
		scope:              "read:user",
		token_redirect_uri: true,
	},
	{
		id:                 "gitlab",
		authorize_url:      "https://gitlab.com/oauth/authorize",
		token_url:          "https://gitlab.com/oauth/token",
		user_url:           "https://gitlab.com/api/v4/user",
		scope:              "read_user",
		use_grant_type:     true,
		token_redirect_uri: true,
	},
	{
		id:                 "discord",
		authorize_url:      "https://discord.com/oauth2/authorize",
		token_url:          "https://discord.com/api/oauth2/token",
		user_url:           "https://discord.com/api/users/@me",
		scope:              "identify",
		use_grant_type:     true,
		token_redirect_uri: true,
	},
	{
		id:                 "kakao",
		authorize_url:      "https://kauth.kakao.com/oauth/authorize",
		token_url:          "https://kauth.kakao.com/oauth/token",
		user_url:           "https://kapi.kakao.com/v2/user/me",
		scope:              "",
		use_grant_type:     true,
		token_redirect_uri: true,
	},
	{
		id:             "naver",
		authorize_url:  "https://nid.naver.com/oauth2.0/authorize",
		token_url:      "https://nid.naver.com/oauth2.0/token",
		user_url:       "https://openapi.naver.com/v1/nid/me",
		scope:          "",
		use_grant_type: true,
		token_state:    true,
	},
}

var (
	err_oauth_linked_other  = errors.New("oauth account already linked to another user")
	err_oauth_link_conflict = errors.New("oauth link conflict")
)

func Oauth_provider_ids() []string {
	ids := make([]string, 0, len(oauth_provider_list))
	for _, provider := range oauth_provider_list {
		ids = append(ids, provider.id)
	}
	return ids
}

func Oauth_provider_find(provider string) (Oauth_provider, bool) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	for _, item := range oauth_provider_list {
		if item.id == provider {
			return item, true
		}
	}
	return Oauth_provider{}, false
}

type Oauth_provider_settings struct {
	client_id     string
	client_secret string
	redirect_uri  string
}

func Oauth_provider_settings_load(db *sql.DB, provider string) Oauth_provider_settings {
	prefix := "oauth_" + provider + "_"
	settings := Oauth_provider_settings{
		client_id:     strings.TrimSpace(tool.Get_setting_value_exact(db, prefix+"client_id", "", "")),
		client_secret: strings.TrimSpace(tool.Get_setting_value_exact(db, prefix+"client_secret", "", "")),
		redirect_uri:  strings.TrimSpace(tool.Get_setting_value_exact(db, prefix+"redirect_uri", "", "")),
	}
	if provider == "github" {
		if settings.client_id == "" {
			settings.client_id = strings.TrimSpace(tool.Get_setting_value_exact(db, "oauth_client_id", "", ""))
		}
		if settings.client_secret == "" {
			settings.client_secret = strings.TrimSpace(tool.Get_setting_value_exact(db, "oauth_client_secret", "", ""))
		}
		if settings.redirect_uri == "" {
			settings.redirect_uri = strings.TrimSpace(tool.Get_setting_value_exact(db, "oauth_redirect_uri", "", ""))
		}
	}
	return settings
}

func Oauth_provider_settings_ready(settings Oauth_provider_settings) bool {
	return settings.client_id != "" && settings.client_secret != "" && settings.redirect_uri != ""
}

func Oauth_provider_configured(db *sql.DB, provider string) bool {
	if _, ok := Oauth_provider_find(provider); !ok {
		return false
	}
	return Oauth_provider_settings_ready(Oauth_provider_settings_load(db, provider))
}

type Api_oauth_start_result struct {
	Response tool.Api_status `json:"response"`
	Url      string          `json:"url,omitempty"`
}

func Api_oauth_start(config tool.Config, provider string, mode string) (Api_oauth_start_result, *tool.Api_error) {
	return_data := Api_oauth_start_result{}
	provider_def, ok := Oauth_provider_find(provider)
	if !ok {
		return return_data, tool.Api_error_general("invalid data")
	}
	mode = strings.TrimSpace(mode)
	if mode != "login" && mode != "link" {
		return return_data, tool.Api_error_general("invalid data")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Get_auth_info(db, config.IP)["login_available"] {
		return return_data, tool.Api_error_general("ban")
	}
	if mode == "link" {
		if tool.IP_or_user(config.IP) || !tool.Get_user_set_exists(db, config.IP, "pw") {
			return return_data, tool.Api_error_require_auth("")
		}
	} else if !tool.IP_or_user(config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	settings := Oauth_provider_settings_load(db, provider_def.id)
	if !Oauth_provider_settings_ready(settings) {
		return return_data, tool.Api_error_general("oauth not configured")
	}
	if config.Session == nil {
		return return_data, tool.Api_error_general("error")
	}

	state := tool.Get_random_key(32)
	config.Session.Set("oauth_state", state)
	config.Session.Set("oauth_provider", provider_def.id)
	config.Session.Set("oauth_mode", mode)
	if mode == "link" {
		config.Session.Set("oauth_link_user", config.IP)
	} else {
		config.Session.Delete("oauth_link_user")
	}
	if err := config.Session.Save(); err != nil {
		return return_data, tool.Api_error_general("session save error")
	}

	query := url.Values{}
	query.Set("client_id", settings.client_id)
	query.Set("redirect_uri", settings.redirect_uri)
	query.Set("response_type", "code")
	query.Set("state", state)
	if provider_def.scope != "" {
		query.Set("scope", provider_def.scope)
	}
	if provider_def.id == "github" {
		query.Set("allow_signup", "true")
	}

	return Api_oauth_start_result{
		Response: tool.Api_status_ok,
		Url:      provider_def.authorize_url + "?" + query.Encode(),
	}, nil
}

type Api_oauth_callback_result struct {
	Response tool.Api_status `json:"response"`
	Next     string          `json:"next,omitempty"`
}

type oauth_token_response struct {
	Access_token      string `json:"access_token"`
	Error             string `json:"error"`
	Error_description string `json:"error_description"`
}

func Oauth_exchange_code(provider Oauth_provider, settings Oauth_provider_settings, code string, state string) (string, error) {
	form := url.Values{}
	form.Set("client_id", settings.client_id)
	form.Set("client_secret", settings.client_secret)
	form.Set("code", code)
	if provider.token_redirect_uri {
		form.Set("redirect_uri", settings.redirect_uri)
	}
	if provider.use_grant_type {
		form.Set("grant_type", "authorization_code")
	}
	if provider.token_state {
		form.Set("state", state)
	}

	request, err := http.NewRequest(http.MethodPost, provider.token_url, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("User-Agent", "openNAMU")

	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("oauth token status: %s", response.Status)
	}

	data := oauth_token_response{}
	if err := stdjson.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&data); err != nil {
		return "", err
	}
	if data.Error != "" || strings.TrimSpace(data.Access_token) == "" {
		return "", fmt.Errorf("oauth token error: %s", data.Error)
	}

	return data.Access_token, nil
}

func Oauth_user_get(provider Oauth_provider, access_token string) (string, string, error) {
	request, err := http.NewRequest(http.MethodGet, provider.user_url, nil)
	if err != nil {
		return "", "", err
	}
	request.Header.Set("Authorization", "Bearer "+access_token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "openNAMU")

	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", "", fmt.Errorf("oauth user status: %s", response.Status)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", "", err
	}

	return Oauth_user_parse(provider.id, body)
}

func Oauth_user_parse(provider_id string, body []byte) (string, string, error) {
	switch provider_id {
	case "github":
		data := struct {
			ID    int64  `json:"id"`
			Login string `json:"login"`
		}{}
		if err := stdjson.Unmarshal(body, &data); err != nil {
			return "", "", err
		}
		data.Login = strings.TrimSpace(data.Login)
		if data.ID <= 0 || data.Login == "" {
			return "", "", errors.New("github user response is incomplete")
		}
		return strconv.FormatInt(data.ID, 10), data.Login, nil
	case "gitlab":
		data := struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
		}{}
		if err := stdjson.Unmarshal(body, &data); err != nil {
			return "", "", err
		}
		data.Username = strings.TrimSpace(data.Username)
		if data.ID <= 0 || data.Username == "" {
			return "", "", errors.New("gitlab user response is incomplete")
		}
		return strconv.FormatInt(data.ID, 10), data.Username, nil
	case "discord":
		data := struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		}{}
		if err := stdjson.Unmarshal(body, &data); err != nil {
			return "", "", err
		}
		id := strings.TrimSpace(data.ID)
		login := strings.TrimSpace(data.Username)
		if id == "" || len(id) > 128 {
			return "", "", errors.New("discord user response is incomplete")
		}
		if login == "" {
			login = id
		}
		return id, login, nil
	case "kakao":
		data := struct {
			ID            int64 `json:"id"`
			Kakao_account struct {
				Profile struct {
					Nickname string `json:"nickname"`
				} `json:"profile"`
			} `json:"kakao_account"`
		}{}
		if err := stdjson.Unmarshal(body, &data); err != nil {
			return "", "", err
		}
		if data.ID <= 0 {
			return "", "", errors.New("kakao user response is incomplete")
		}
		id := strconv.FormatInt(data.ID, 10)
		login := strings.TrimSpace(data.Kakao_account.Profile.Nickname)
		if login == "" {
			login = id
		}
		return id, login, nil
	case "naver":
		data := struct {
			Resultcode string `json:"resultcode"`
			Response   struct {
				ID       string `json:"id"`
				Nickname string `json:"nickname"`
			} `json:"response"`
		}{}
		if err := stdjson.Unmarshal(body, &data); err != nil {
			return "", "", err
		}
		if data.Resultcode != "" && data.Resultcode != "00" {
			return "", "", fmt.Errorf("naver user result code: %s", data.Resultcode)
		}
		id := strings.TrimSpace(data.Response.ID)
		login := strings.TrimSpace(data.Response.Nickname)
		if id == "" || len(id) > 128 {
			return "", "", errors.New("naver user response is incomplete")
		}
		if login == "" {
			login = id
		}
		return id, login, nil
	default:
		return "", "", errors.New("unknown oauth provider")
	}
}

func Api_oauth_callback(config tool.Config, provider string, code string, state string, oauth_error string) (Api_oauth_callback_result, *tool.Api_error) {
	return_data := Api_oauth_callback_result{}
	provider_def, ok := Oauth_provider_find(provider)
	if !ok {
		return return_data, tool.Api_error_general("invalid data")
	}
	if config.Session == nil {
		return return_data, tool.Api_error_general("error")
	}

	stored_state, _ := config.Session.Get("oauth_state").(string)
	stored_provider, _ := config.Session.Get("oauth_provider").(string)
	mode, _ := config.Session.Get("oauth_mode").(string)
	link_user, _ := config.Session.Get("oauth_link_user").(string)
	config.Session.Delete("oauth_state")
	config.Session.Delete("oauth_provider")
	config.Session.Delete("oauth_mode")
	config.Session.Delete("oauth_link_user")
	_ = config.Session.Save()

	if stored_state == "" || state == "" || stored_state != state || stored_provider != provider_def.id || (mode != "login" && mode != "link") {
		return return_data, tool.Api_error_general("oauth state error")
	}
	if oauth_error != "" {
		return return_data, tool.Api_error_general("oauth error")
	}

	code = strings.TrimSpace(code)
	if code == "" {
		return return_data, tool.Api_error_general("oauth error")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	settings := Oauth_provider_settings_load(db, provider_def.id)
	if !Oauth_provider_settings_ready(settings) {
		return return_data, tool.Api_error_general("oauth not configured")
	}

	access_token, err := Oauth_exchange_code(provider_def, settings, code, state)
	if err != nil {
		log.Printf("[OAUTH] %s code exchange failed: %v", provider_def.id, err)
		return return_data, tool.Api_error_general("oauth error")
	}

	oauth_id, oauth_login, err := Oauth_user_get(provider_def, access_token)
	if err != nil {
		log.Printf("[OAUTH] %s user lookup failed: %v", provider_def.id, err)
		return return_data, tool.Api_error_general("oauth error")
	}

	id_set_name := "oauth_" + provider_def.id + "_id"
	login_set_name := "oauth_" + provider_def.id + "_login"

	if mode == "link" {
		if tool.IP_or_user(config.IP) || (link_user != "" && link_user != config.IP) || !tool.Get_user_set_exists(db, config.IP, "pw") {
			return return_data, tool.Api_error_require_auth("")
		}

		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			existing_id := ""
			if tool.Query_row_DB(tx, "select id from user_set where name = ? and data = ? limit 1", []any{&existing_id}, id_set_name, oauth_id) {
				if existing_id != config.IP {
					existing_pw := ""
					if tool.Query_row_DB(tx, "select id from user_set where id = ? and name = ?", []any{&existing_pw}, existing_id, "pw") {
						return err_oauth_linked_other
					}
					User_delete(tx, existing_id, id_set_name)
					User_delete(tx, existing_id, login_set_name)
				}
			}

			current_oauth_id := ""
			if tool.Query_row_DB(tx, "select data from user_set where id = ? and name = ? limit 1", []any{&current_oauth_id}, config.IP, id_set_name) {
				if current_oauth_id != "" && current_oauth_id != oauth_id {
					return err_oauth_link_conflict
				}
			}

			User_save(tx, config.IP, id_set_name, oauth_id)
			User_save(tx, config.IP, login_set_name, oauth_login)
			tool.Do_insert_auth_history(tx, config.IP, "oauth "+provider_def.id+" link")
			return nil
		}); err != nil {
			if errors.Is(err, err_oauth_linked_other) {
				return return_data, tool.Api_error_general("oauth already linked")
			}
			if errors.Is(err, err_oauth_link_conflict) {
				return return_data, tool.Api_error_general("oauth link conflict")
			}
			panic(err)
		}

		return Api_oauth_callback_result{Response: tool.Api_status_ok, Next: "change"}, nil
	}

	if !tool.Get_auth_info(db, config.IP)["login_available"] {
		return return_data, tool.Api_error_general("ban")
	}

	local_id, exists := tool.Get_user_set_id(db, id_set_name, oauth_id)
	if !exists || local_id == "" || !tool.Get_user_set_exists(db, local_id, "pw") {
		return return_data, tool.Api_error_general("oauth not linked")
	}
	if !tool.Get_auth_info(db, local_id)["login_available"] {
		return return_data, tool.Api_error_general("ban")
	}

	twofa := User_value(db, local_id, "2fa")
	if twofa != "" || User_value(db, local_id, "2fa_pw") != "" {
		if err := tool.Rotate_session(config.Session); err != nil {
			return return_data, tool.Api_error_general("session save error")
		}
		config.Session.Set("login_id", local_id)
		if err := config.Session.Save(); err != nil {
			return return_data, tool.Api_error_general("session save error")
		}
		if twofa == "email" {
			return_data.Next = "2fa_email"
		} else {
			return_data.Next = "2fa"
		}
		return_data.Response = tool.Api_status_ok
		return return_data, nil
	}

	if err := tool.Rotate_session(config.Session); err != nil {
		return return_data, tool.Api_error_general("session save error")
	}
	config.Session.Set("id", local_id)
	if err := config.Session.Save(); err != nil {
		return return_data, tool.Api_error_general("session save error")
	}
	Api_record_user_agent_post(config, local_id)

	return Api_oauth_callback_result{Response: tool.Api_status_ok, Next: "user"}, nil
}

func Api_oauth_unlink(config tool.Config, provider string) *tool.Api_error {
	provider_def, ok := Oauth_provider_find(provider)
	if !ok {
		return tool.Api_error_general("invalid data")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) || !tool.Get_user_set_exists(db, config.IP, "pw") {
		return tool.Api_error_require_auth("")
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		User_delete(tx, config.IP, "oauth_"+provider_def.id+"_id")
		User_delete(tx, config.IP, "oauth_"+provider_def.id+"_login")
		tool.Do_insert_auth_history(tx, config.IP, "oauth "+provider_def.id+" unlink")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
