package test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-contrib/sessions"
)

type oauth_test_session struct {
	data map[interface{}]interface{}
}

func New_oauth_test_session() *oauth_test_session {
	return &oauth_test_session{data: map[interface{}]interface{}{}}
}

func (s *oauth_test_session) ID() string {
	return "oauth-test"
}

func (s *oauth_test_session) Get(key interface{}) interface{} {
	return s.data[key]
}

func (s *oauth_test_session) Set(key, value interface{}) {
	s.data[key] = value
}

func (s *oauth_test_session) Delete(key interface{}) {
	delete(s.data, key)
}

func (s *oauth_test_session) Clear() {
	s.data = map[interface{}]interface{}{}
}

func (s *oauth_test_session) AddFlash(value interface{}, vars ...string) {}

func (s *oauth_test_session) Flashes(vars ...string) []interface{} {
	return nil
}

func (s *oauth_test_session) Options(options sessions.Options) {}

func (s *oauth_test_session) Save() error {
	return nil
}

type oauth_test_round_trip_func func(*http.Request) (*http.Response, error)

func (f oauth_test_round_trip_func) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func Oauth_test_json_response(request *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

type oauth_test_provider struct {
	id                 string
	authorize_host     string
	authorize_path     string
	token_host         string
	token_path         string
	user_host          string
	user_path          string
	scope              string
	grant_type         bool
	token_state        bool
	token_redirect_uri bool
	user_body          string
}

func Oauth_test_providers() []oauth_test_provider {
	return []oauth_test_provider{
		{
			id:                 "github",
			authorize_host:     "github.com",
			authorize_path:     "/login/oauth/authorize",
			token_host:         "github.com",
			token_path:         "/login/oauth/access_token",
			user_host:          "api.github.com",
			user_path:          "/user",
			scope:              "read:user",
			token_redirect_uri: true,
			user_body:          `{"id":123456789,"login":"octocat"}`,
		},
		{
			id:                 "gitlab",
			authorize_host:     "gitlab.com",
			authorize_path:     "/oauth/authorize",
			token_host:         "gitlab.com",
			token_path:         "/oauth/token",
			user_host:          "gitlab.com",
			user_path:          "/api/v4/user",
			scope:              "read_user",
			grant_type:         true,
			token_redirect_uri: true,
			user_body:          `{"id":234567890,"username":"gluser"}`,
		},
		{
			id:                 "discord",
			authorize_host:     "discord.com",
			authorize_path:     "/oauth2/authorize",
			token_host:         "discord.com",
			token_path:         "/api/oauth2/token",
			user_host:          "discord.com",
			user_path:          "/api/users/@me",
			scope:              "identify",
			grant_type:         true,
			token_redirect_uri: true,
			user_body:          `{"id":"345678901234567890","username":"duser"}`,
		},
		{
			id:                 "kakao",
			authorize_host:     "kauth.kakao.com",
			authorize_path:     "/oauth/authorize",
			token_host:         "kauth.kakao.com",
			token_path:         "/oauth/token",
			user_host:          "kapi.kakao.com",
			user_path:          "/v2/user/me",
			scope:              "",
			grant_type:         true,
			token_redirect_uri: true,
			user_body:          `{"id":456789012,"kakao_account":{"profile":{"nickname":"kuser"}}}`,
		},
		{
			id:             "naver",
			authorize_host: "nid.naver.com",
			authorize_path: "/oauth2.0/authorize",
			token_host:     "nid.naver.com",
			token_path:     "/oauth2.0/token",
			user_host:      "openapi.naver.com",
			user_path:      "/v1/nid/me",
			scope:          "",
			grant_type:     true,
			token_state:    true,
			user_body:      `{"resultcode":"00","response":{"id":"naver-id-1","nickname":"nuser"}}`,
		},
	}
}

func Oauth_test_expected_identity(provider string) (string, string) {
	switch provider {
	case "github":
		return "123456789", "octocat"
	case "gitlab":
		return "234567890", "gluser"
	case "discord":
		return "345678901234567890", "duser"
	case "kakao":
		return "456789012", "kuser"
	case "naver":
		return "naver-id-1", "nuser"
	}
	return "", ""
}

func Oauth_test_extract_state(t *testing.T, provider oauth_test_provider, authorize_url string) string {
	t.Helper()
	parsed, err := url.Parse(authorize_url)
	if err != nil {
		t.Fatalf("parse authorize url %q: %v", authorize_url, err)
	}
	if parsed.Scheme != "https" || parsed.Host != provider.authorize_host || parsed.Path != provider.authorize_path {
		t.Fatalf("unexpected authorize url %q for %s", authorize_url, provider.id)
	}
	query := parsed.Query()
	if query.Get("client_id") != provider.id+"-client-id" || query.Get("redirect_uri") != "https://wiki.example.com/login/"+provider.id+"/callback" {
		t.Fatalf("unexpected authorize query %v for %s", query, provider.id)
	}
	if query.Get("response_type") != "code" {
		t.Fatalf("authorize response_type = %q for %s", query.Get("response_type"), provider.id)
	}
	if query.Get("scope") != provider.scope {
		t.Fatalf("authorize scope = %q, want %q for %s", query.Get("scope"), provider.scope, provider.id)
	}
	state := query.Get("state")
	if state == "" {
		t.Fatalf("authorize state is empty for %s", provider.id)
	}
	return state
}

func Test_oauth_login_flow(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	exec(`insert into alist (name, acl) values ('ip', 'login_available')`)
	exec(`insert into alist (name, acl) values ('user', 'login_available')`)
	providers := Oauth_test_providers()
	user_bodies := map[string]string{}
	for _, provider := range providers {
		prefix := "oauth_" + provider.id + "_"
		exec(`insert into other (name, data, coverage) values (?, ?, '')`, prefix+"client_id", provider.id+"-client-id")
		exec(`insert into other (name, data, coverage) values (?, ?, '')`, prefix+"client_secret", provider.id+"-client-secret")
		exec(`insert into other (name, data, coverage) values (?, ?, '')`, prefix+"redirect_uri", "https://wiki.example.com/login/"+provider.id+"/callback")
		user_bodies[provider.id] = provider.user_body
	}

	admin := Identifier_config("admin_ip")
	for _, name := range []string{"oauth_user", "oauth_user2"} {
		if api_err := route.Api_add_user(admin, name, "password123", "", ""); api_err != nil {
			t.Fatalf("add %s: %v", name, api_err)
		}
	}

	current_state := ""
	previous_transport := http.DefaultTransport
	http.DefaultTransport = oauth_test_round_trip_func(func(request *http.Request) (*http.Response, error) {
		for _, provider := range providers {
			if request.URL.Host == provider.token_host && request.URL.Path == provider.token_path {
				if request.Method != http.MethodPost {
					return nil, fmt.Errorf("unexpected token method %s for %s", request.Method, provider.id)
				}
				if err := request.ParseForm(); err != nil {
					return nil, err
				}
				if request.Form.Get("client_id") != provider.id+"-client-id" || request.Form.Get("client_secret") != provider.id+"-client-secret" || request.Form.Get("code") == "" {
					return nil, fmt.Errorf("unexpected token form %v for %s", request.Form, provider.id)
				}
				expect_redirect := ""
				if provider.token_redirect_uri {
					expect_redirect = "https://wiki.example.com/login/" + provider.id + "/callback"
				}
				if request.Form.Get("redirect_uri") != expect_redirect {
					return nil, fmt.Errorf("unexpected redirect_uri %q for %s", request.Form.Get("redirect_uri"), provider.id)
				}
				if provider.grant_type {
					if request.Form.Get("grant_type") != "authorization_code" {
						return nil, fmt.Errorf("missing grant_type for %s", provider.id)
					}
				} else if request.Form.Get("grant_type") != "" {
					return nil, fmt.Errorf("unexpected grant_type for %s", provider.id)
				}
				if provider.token_state {
					if request.Form.Get("state") != current_state || current_state == "" {
						return nil, fmt.Errorf("unexpected token state %q for %s", request.Form.Get("state"), provider.id)
					}
				} else if request.Form.Get("state") != "" {
					return nil, fmt.Errorf("unexpected token state for %s", provider.id)
				}
				if request.Header.Get("Accept") != "application/json" {
					return nil, fmt.Errorf("token request Accept = %q for %s", request.Header.Get("Accept"), provider.id)
				}
				return Oauth_test_json_response(request, http.StatusOK, fmt.Sprintf(`{"access_token":"token-%s","token_type":"bearer"}`, provider.id)), nil
			}
			if request.URL.Host == provider.user_host && request.URL.Path == provider.user_path {
				if request.Method != http.MethodGet {
					return nil, fmt.Errorf("unexpected user method %s for %s", request.Method, provider.id)
				}
				if request.Header.Get("Authorization") != "Bearer token-"+provider.id {
					return nil, fmt.Errorf("unexpected Authorization %q for %s", request.Header.Get("Authorization"), provider.id)
				}
				if request.Header.Get("User-Agent") == "" {
					return nil, fmt.Errorf("missing User-Agent for %s", provider.id)
				}
				return Oauth_test_json_response(request, http.StatusOK, user_bodies[provider.id]), nil
			}
		}
		return nil, fmt.Errorf("unexpected request %s %s", request.Method, request.URL.String())
	})
	t.Cleanup(func() { http.DefaultTransport = previous_transport })

	if _, api_err := route.Api_oauth_start(tool.Config{IP: "1.2.3.4", Session: New_oauth_test_session()}, "gitlab", "bogus"); api_err == nil {
		t.Fatalf("invalid mode must fail")
	}
	if _, api_err := route.Api_oauth_start(tool.Config{IP: "1.2.3.4", Session: New_oauth_test_session()}, "unknown", "login"); api_err == nil {
		t.Fatalf("unknown provider must fail")
	}
	if _, api_err := route.Api_oauth_start(tool.Config{IP: "1.2.3.4", Session: New_oauth_test_session()}, "github", "link"); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous link start error = %v, want require auth", api_err)
	}
	if api_err := route.Api_oauth_unlink(tool.Config{IP: "1.2.3.4", Session: New_oauth_test_session()}, "github"); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous unlink error = %v, want require auth", api_err)
	}

	login_session := New_oauth_test_session()
	anon := tool.Config{IP: "1.2.3.4", Session: login_session}
	login_page := route.View_login_login(anon)
	for _, provider := range providers {
		if !strings.Contains(login_page, `href="/login/`+provider.id+`"`) {
			t.Fatalf("login page lacks %s link", provider.id)
		}
	}
	user_page_before := route.View_user_setting(tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}, nil)
	for _, provider := range providers {
		if !strings.Contains(user_page_before, `href="/login/`+provider.id+`/link"`) {
			t.Fatalf("user settings page lacks %s link action", provider.id)
		}
	}

	for _, provider := range providers {
		session := New_oauth_test_session()
		user_config := tool.Config{IP: "oauth_user", Session: session}
		start, api_err := route.Api_oauth_start(user_config, provider.id, "link")
		if api_err != nil || start.Response != tool.Api_status_ok {
			t.Fatalf("%s link start = %+v err %v", provider.id, start, api_err)
		}
		state := Oauth_test_extract_state(t, provider, start.Url)
		if stored, _ := session.Get("oauth_state").(string); stored != state {
			t.Fatalf("%s stored state = %q, want %q", provider.id, stored, state)
		}
		if _, api_err := route.Api_oauth_callback(user_config, provider.id, "code-test", "wrong-state", ""); api_err == nil || api_err.Code != "oauth state error" {
			t.Fatalf("%s wrong state error = %v, want oauth state error", provider.id, api_err)
		}

		start, api_err = route.Api_oauth_start(user_config, provider.id, "link")
		if api_err != nil {
			t.Fatalf("%s link start 2: %v", provider.id, api_err)
		}
		state = Oauth_test_extract_state(t, provider, start.Url)
		current_state = state
		link_result, api_err := route.Api_oauth_callback(user_config, provider.id, "code-test", state, "")
		if api_err != nil || link_result.Next != "change" {
			t.Fatalf("%s link callback = %+v err %v", provider.id, link_result, api_err)
		}
		want_id, want_login := Oauth_test_expected_identity(provider.id)
		if got := tool.Get_user_set_data(db, "oauth_user", "oauth_"+provider.id+"_id"); got != want_id {
			t.Fatalf("%s linked id = %q, want %q", provider.id, got, want_id)
		}
		if got := tool.Get_user_set_data(db, "oauth_user", "oauth_"+provider.id+"_login"); got != want_login {
			t.Fatalf("%s linked login = %q, want %q", provider.id, got, want_login)
		}
		linked_page := route.View_user_setting(tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}, nil)
		if !strings.Contains(linked_page, `action="/login/`+provider.id+`/unlink"`) || !strings.Contains(linked_page, want_login) {
			t.Fatalf("%s linked settings page lacks unlink form or login", provider.id)
		}

		dup_session := New_oauth_test_session()
		dup_config := tool.Config{IP: "oauth_user2", Session: dup_session}
		start, api_err = route.Api_oauth_start(dup_config, provider.id, "link")
		if api_err != nil {
			t.Fatalf("%s duplicate start: %v", provider.id, api_err)
		}
		state = Oauth_test_extract_state(t, provider, start.Url)
		current_state = state
		if _, api_err := route.Api_oauth_callback(dup_config, provider.id, "code-test", state, ""); api_err == nil || api_err.Code != "oauth already linked" {
			t.Fatalf("%s duplicate link error = %v, want oauth already linked", provider.id, api_err)
		}
	}

	login_page_config := tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}
	login_page_after := route.View_user_setting(login_page_config, nil)
	if !strings.Contains(login_page_after, `action="/login/github/unlink"`) {
		t.Fatalf("user settings page does not show linked provider")
	}

	for _, provider := range providers {
		login_session := New_oauth_test_session()
		anon_login := tool.Config{IP: "1.2.3.4", Session: login_session}
		start, api_err := route.Api_oauth_start(anon_login, provider.id, "login")
		if api_err != nil {
			t.Fatalf("%s login start: %v", provider.id, api_err)
		}
		state := Oauth_test_extract_state(t, provider, start.Url)
		current_state = state
		login_result, api_err := route.Api_oauth_callback(anon_login, provider.id, "code-test", state, "")
		if api_err != nil || login_result.Next != "user" {
			t.Fatalf("%s login callback = %+v err %v", provider.id, login_result, api_err)
		}
		if id, _ := login_session.Get("id").(string); id != "oauth_user" {
			t.Fatalf("%s login session id = %q, want oauth_user", provider.id, id)
		}
	}

	exec(`insert into user_set (name, id, data) values ('2fa', 'oauth_user', 'on')`)
	twofa_session := New_oauth_test_session()
	twofa_config := tool.Config{IP: "1.2.3.4", Session: twofa_session}
	twofa_provider := providers[0]
	start, api_err := route.Api_oauth_start(twofa_config, twofa_provider.id, "login")
	if api_err != nil {
		t.Fatalf("2fa login start: %v", api_err)
	}
	state := Oauth_test_extract_state(t, twofa_provider, start.Url)
	current_state = state
	login_result, api_err := route.Api_oauth_callback(twofa_config, twofa_provider.id, "code-test", state, "")
	if api_err != nil || login_result.Next != "2fa" {
		t.Fatalf("2fa login callback = %+v err %v", login_result, api_err)
	}
	if id, _ := twofa_session.Get("id").(string); id != "" {
		t.Fatalf("2fa login set session id = %q", id)
	}
	if login_id, _ := twofa_session.Get("login_id").(string); login_id != "oauth_user" {
		t.Fatalf("2fa login login_id = %q, want oauth_user", login_id)
	}
	exec(`delete from user_set where name = '2fa' and id = 'oauth_user'`)

	user_bodies["github"] = `{"id":999999999,"login":"othercat"}`
	conflict_session := New_oauth_test_session()
	conflict_config := tool.Config{IP: "oauth_user", Session: conflict_session}
	start, api_err = route.Api_oauth_start(conflict_config, "github", "link")
	if api_err != nil {
		t.Fatalf("conflict link start: %v", api_err)
	}
	state = Oauth_test_extract_state(t, providers[0], start.Url)
	current_state = state
	if _, api_err := route.Api_oauth_callback(conflict_config, "github", "code-test", state, ""); api_err == nil || api_err.Code != "oauth link conflict" {
		t.Fatalf("link conflict error = %v, want oauth link conflict", api_err)
	}
	if got := tool.Get_user_set_data(db, "oauth_user", "oauth_github_id"); got != "123456789" {
		t.Fatalf("conflict changed linked github id = %q", got)
	}
	user_bodies["github"] = providers[0].user_body

	if _, api_err := route.Api_oauth_callback(anon, "github", "code-test", "state", "access_denied"); api_err == nil || api_err.Code != "oauth state error" {
		t.Fatalf("error state callback = %v, want oauth state error", api_err)
	}

	view_session := New_oauth_test_session()
	view_config := tool.Config{IP: "1.2.3.4", Session: view_session}
	view_start := route.View_login_oauth(view_config, "gitlab", "login")
	target, ok := tool.Get_redirect_target(view_start)
	if !ok {
		t.Fatalf("view start is not a redirect: %q", view_start)
	}
	gitlab_provider := providers[1]
	state = Oauth_test_extract_state(t, gitlab_provider, target)
	current_state = state
	view_callback := route.View_login_oauth_callback(view_config, "gitlab", "code-test", state, "")
	if target, ok := tool.Get_redirect_target(view_callback); !ok || target != "/user" {
		t.Fatalf("view callback redirect = %q ok=%v, want /user", target, ok)
	}
	if id, _ := view_session.Get("id").(string); id != "oauth_user" {
		t.Fatalf("view login session id = %q", id)
	}

	for _, provider := range providers {
		if api_err := route.Api_oauth_unlink(tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}, provider.id); api_err != nil {
			t.Fatalf("%s unlink = %v", provider.id, api_err)
		}
		if got := tool.Get_user_set_data(db, "oauth_user", "oauth_"+provider.id+"_id"); got != "" {
			t.Fatalf("%s unlinked id = %q", provider.id, got)
		}
	}

	unlinked_session := New_oauth_test_session()
	unlinked_config := tool.Config{IP: "1.2.3.4", Session: unlinked_session}
	start, api_err = route.Api_oauth_start(unlinked_config, "naver", "login")
	if api_err != nil {
		t.Fatalf("unlinked login start: %v", api_err)
	}
	state = Oauth_test_extract_state(t, providers[4], start.Url)
	current_state = state
	if _, api_err := route.Api_oauth_callback(unlinked_config, "naver", "code-test", state, ""); api_err == nil || api_err.Code != "oauth not linked" {
		t.Fatalf("unlinked login error = %v, want oauth not linked", api_err)
	}

	unlink_view := route.View_login_oauth_unlink(tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}, "github")
	if target, ok := tool.Get_redirect_target(unlink_view); !ok || target != "/change" {
		t.Fatalf("unlink view redirect = %q ok=%v, want /change", target, ok)
	}
}
