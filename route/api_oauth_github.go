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

const (
	github_oauth_authorize_url = "https://github.com/login/oauth/authorize"
	github_oauth_token_url     = "https://github.com/login/oauth/access_token"
	github_oauth_user_url      = "https://api.github.com/user"
)

var (
	err_github_oauth_linked_other  = errors.New("github oauth already linked to another user")
	err_github_oauth_link_conflict = errors.New("github oauth link conflict")
)

type Github_oauth_settings struct {
	client_id     string
	client_secret string
	redirect_uri  string
}

func Github_oauth_settings_load(db *sql.DB) Github_oauth_settings {
	return Github_oauth_settings{
		client_id:     strings.TrimSpace(tool.Get_setting_value_exact(db, "oauth_client_id", "", "")),
		client_secret: strings.TrimSpace(tool.Get_setting_value_exact(db, "oauth_client_secret", "", "")),
		redirect_uri:  strings.TrimSpace(tool.Get_setting_value_exact(db, "oauth_redirect_uri", "", "")),
	}
}

func Github_oauth_settings_ready(settings Github_oauth_settings) bool {
	return settings.client_id != "" && settings.client_secret != "" && settings.redirect_uri != ""
}

func Github_oauth_configured(db *sql.DB) bool {
	return Github_oauth_settings_ready(Github_oauth_settings_load(db))
}

type Api_oauth_github_start_result struct {
	Response tool.Api_status `json:"response"`
	Url      string          `json:"url,omitempty"`
}

func Api_oauth_github_start(config tool.Config, mode string) (Api_oauth_github_start_result, *tool.Api_error) {
	return_data := Api_oauth_github_start_result{}
	mode = strings.TrimSpace(mode)
	if mode != "login" && mode != "link" {
		return return_data, tool.Api_error_general("invalid data")
	}

	db := tool.DB_connect()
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

	settings := Github_oauth_settings_load(db)
	if !Github_oauth_settings_ready(settings) {
		return return_data, tool.Api_error_general("oauth not configured")
	}
	if config.Session == nil {
		return return_data, tool.Api_error_general("error")
	}

	state := tool.Get_random_key(32)
	config.Session.Set("oauth_github_state", state)
	config.Session.Set("oauth_github_mode", mode)
	if mode == "link" {
		config.Session.Set("oauth_github_link_user", config.IP)
	} else {
		config.Session.Delete("oauth_github_link_user")
	}
	if err := config.Session.Save(); err != nil {
		return return_data, tool.Api_error_general("session save error")
	}

	query := url.Values{}
	query.Set("client_id", settings.client_id)
	query.Set("redirect_uri", settings.redirect_uri)
	query.Set("scope", "read:user")
	query.Set("state", state)
	query.Set("allow_signup", "true")

	return Api_oauth_github_start_result{
		Response: tool.Api_status_ok,
		Url:      github_oauth_authorize_url + "?" + query.Encode(),
	}, nil
}

type Api_oauth_github_callback_result struct {
	Response tool.Api_status `json:"response"`
	Next     string          `json:"next,omitempty"`
}

type github_oauth_token_response struct {
	Access_token      string `json:"access_token"`
	Error             string `json:"error"`
	Error_description string `json:"error_description"`
}

type github_oauth_user_response struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

func Github_oauth_exchange_code(settings Github_oauth_settings, code string) (string, error) {
	form := url.Values{}
	form.Set("client_id", settings.client_id)
	form.Set("client_secret", settings.client_secret)
	form.Set("code", code)
	form.Set("redirect_uri", settings.redirect_uri)

	request, err := http.NewRequest(http.MethodPost, github_oauth_token_url, strings.NewReader(form.Encode()))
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
		return "", fmt.Errorf("github token status: %s", response.Status)
	}

	data := github_oauth_token_response{}
	if err := stdjson.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&data); err != nil {
		return "", err
	}
	if data.Error != "" || strings.TrimSpace(data.Access_token) == "" {
		return "", fmt.Errorf("github token error: %s", data.Error)
	}

	return data.Access_token, nil
}

func Github_oauth_user_get(access_token string) (string, string, error) {
	request, err := http.NewRequest(http.MethodGet, github_oauth_user_url, nil)
	if err != nil {
		return "", "", err
	}
	request.Header.Set("Authorization", "Bearer "+access_token)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "openNAMU")

	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", "", fmt.Errorf("github user status: %s", response.Status)
	}

	data := github_oauth_user_response{}
	if err := stdjson.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&data); err != nil {
		return "", "", err
	}
	data.Login = strings.TrimSpace(data.Login)
	if data.ID <= 0 || data.Login == "" {
		return "", "", errors.New("github user response is incomplete")
	}

	return strconv.FormatInt(data.ID, 10), data.Login, nil
}

func Api_oauth_github_callback(config tool.Config, code string, state string, oauth_error string) (Api_oauth_github_callback_result, *tool.Api_error) {
	return_data := Api_oauth_github_callback_result{}
	if config.Session == nil {
		return return_data, tool.Api_error_general("error")
	}

	stored_state, _ := config.Session.Get("oauth_github_state").(string)
	mode, _ := config.Session.Get("oauth_github_mode").(string)
	link_user, _ := config.Session.Get("oauth_github_link_user").(string)
	config.Session.Delete("oauth_github_state")
	config.Session.Delete("oauth_github_mode")
	config.Session.Delete("oauth_github_link_user")
	_ = config.Session.Save()

	if stored_state == "" || state == "" || stored_state != state || (mode != "login" && mode != "link") {
		return return_data, tool.Api_error_general("oauth state error")
	}
	if oauth_error != "" {
		return return_data, tool.Api_error_general("oauth github error")
	}

	code = strings.TrimSpace(code)
	if code == "" {
		return return_data, tool.Api_error_general("oauth github error")
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	settings := Github_oauth_settings_load(db)
	if !Github_oauth_settings_ready(settings) {
		return return_data, tool.Api_error_general("oauth not configured")
	}

	access_token, err := Github_oauth_exchange_code(settings, code)
	if err != nil {
		log.Printf("[OAUTH] github code exchange failed: %v", err)
		return return_data, tool.Api_error_general("oauth github error")
	}

	github_id, github_login, err := Github_oauth_user_get(access_token)
	if err != nil {
		log.Printf("[OAUTH] github user lookup failed: %v", err)
		return return_data, tool.Api_error_general("oauth github error")
	}

	if mode == "link" {
		if tool.IP_or_user(config.IP) || (link_user != "" && link_user != config.IP) || !tool.Get_user_set_exists(db, config.IP, "pw") {
			return return_data, tool.Api_error_require_auth("")
		}

		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			existing_id := ""
			if tool.Query_row_DB(tx, "select id from user_set where name = ? and data = ? limit 1", []any{&existing_id}, "oauth_github_id", github_id) {
				if existing_id != config.IP {
					existing_pw := ""
					if tool.Query_row_DB(tx, "select id from user_set where id = ? and name = ?", []any{&existing_pw}, existing_id, "pw") {
						return err_github_oauth_linked_other
					}
					User_delete(tx, existing_id, "oauth_github_id")
					User_delete(tx, existing_id, "oauth_github_login")
				}
			}

			current_github_id := ""
			if tool.Query_row_DB(tx, "select data from user_set where id = ? and name = ? limit 1", []any{&current_github_id}, config.IP, "oauth_github_id") {
				if current_github_id != "" && current_github_id != github_id {
					return err_github_oauth_link_conflict
				}
			}

			User_save(tx, config.IP, "oauth_github_id", github_id)
			User_save(tx, config.IP, "oauth_github_login", github_login)
			tool.Do_insert_auth_history(tx, config.IP, "oauth github link")
			return nil
		}); err != nil {
			if errors.Is(err, err_github_oauth_linked_other) {
				return return_data, tool.Api_error_general("oauth github already linked")
			}
			if errors.Is(err, err_github_oauth_link_conflict) {
				return return_data, tool.Api_error_general("oauth github link conflict")
			}
			panic(err)
		}

		return Api_oauth_github_callback_result{Response: tool.Api_status_ok, Next: "change"}, nil
	}

	if !tool.Get_auth_info(db, config.IP)["login_available"] {
		return return_data, tool.Api_error_general("ban")
	}

	local_id, exists := tool.Get_user_set_id(db, "oauth_github_id", github_id)
	if !exists || local_id == "" || !tool.Get_user_set_exists(db, local_id, "pw") {
		return return_data, tool.Api_error_general("oauth github not linked")
	}
	if !tool.Get_auth_info(db, local_id)["login_available"] {
		return return_data, tool.Api_error_general("ban")
	}

	twofa := User_value(db, local_id, "2fa")
	if twofa != "" || User_value(db, local_id, "2fa_pw") != "" {
		config.Session.Delete("login_2fa_key")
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

	config.Session.Set("id", local_id)
	if err := config.Session.Save(); err != nil {
		return return_data, tool.Api_error_general("session save error")
	}
	Api_record_user_agent_post(config, local_id)

	return Api_oauth_github_callback_result{Response: tool.Api_status_ok, Next: "user"}, nil
}

func Api_oauth_github_unlink(config tool.Config) *tool.Api_error {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) || !tool.Get_user_set_exists(db, config.IP, "pw") {
		return tool.Api_error_require_auth("")
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		User_delete(tx, config.IP, "oauth_github_id")
		User_delete(tx, config.IP, "oauth_github_login")
		tool.Do_insert_auth_history(tx, config.IP, "oauth github unlink")
		return nil
	}); err != nil {
		panic(err)
	}

	return nil
}
