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

func Oauth_test_extract_state(t *testing.T, redirect_url string) string {
	t.Helper()
	parsed, err := url.Parse(redirect_url)
	if err != nil {
		t.Fatalf("parse authorize url %q: %v", redirect_url, err)
	}
	if parsed.Scheme != "https" || parsed.Host != "github.com" || parsed.Path != "/login/oauth/authorize" {
		t.Fatalf("unexpected authorize url %q", redirect_url)
	}
	query := parsed.Query()
	if query.Get("client_id") != "oauth-client-id" || query.Get("redirect_uri") != "https://wiki.example.com/login/github/callback" {
		t.Fatalf("unexpected authorize query %v", query)
	}
	if query.Get("scope") != "read:user" {
		t.Fatalf("authorize scope = %q, want read:user", query.Get("scope"))
	}
	state := query.Get("state")
	if state == "" {
		t.Fatalf("authorize state is empty")
	}
	return state
}

func Test_oauth_github_flow(t *testing.T) {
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
	exec(`insert into other (name, data, coverage) values ('oauth_client_id', 'oauth-client-id', '')`)
	exec(`insert into other (name, data, coverage) values ('oauth_client_secret', 'oauth-client-secret', '')`)
	exec(`insert into other (name, data, coverage) values ('oauth_redirect_uri', 'https://wiki.example.com/login/github/callback', '')`)

	admin := Identifier_config("admin_ip")
	if api_err := route.Api_add_user(admin, "oauth_user", "password123", "", ""); api_err != nil {
		t.Fatalf("add oauth_user: %v", api_err)
	}
	if api_err := route.Api_add_user(admin, "oauth_user2", "password123", "", ""); api_err != nil {
		t.Fatalf("add oauth_user2: %v", api_err)
	}

	github_id := int64(123456789)
	github_login := "octocat"
	previous_transport := http.DefaultTransport
	http.DefaultTransport = oauth_test_round_trip_func(func(request *http.Request) (*http.Response, error) {
		switch {
		case request.URL.Scheme == "https" && request.URL.Host == "github.com" && request.URL.Path == "/login/oauth/access_token":
			if err := request.ParseForm(); err != nil {
				return nil, err
			}
			if request.Method != http.MethodPost || request.Form.Get("client_id") != "oauth-client-id" || request.Form.Get("client_secret") != "oauth-client-secret" || request.Form.Get("redirect_uri") != "https://wiki.example.com/login/github/callback" || request.Form.Get("code") == "" {
				return nil, fmt.Errorf("unexpected token request form %v", request.Form)
			}
			if request.Header.Get("Accept") != "application/json" {
				return nil, fmt.Errorf("token request Accept = %q", request.Header.Get("Accept"))
			}
			return Oauth_test_json_response(request, http.StatusOK, `{"access_token":"github-token","token_type":"bearer","scope":"read:user"}`), nil
		case request.URL.Scheme == "https" && request.URL.Host == "api.github.com" && request.URL.Path == "/user":
			if request.Header.Get("Authorization") != "Bearer github-token" {
				return nil, fmt.Errorf("unexpected Authorization %q", request.Header.Get("Authorization"))
			}
			if request.Header.Get("User-Agent") == "" {
				return nil, fmt.Errorf("missing User-Agent")
			}
			return Oauth_test_json_response(request, http.StatusOK, fmt.Sprintf(`{"id":%d,"login":%q}`, github_id, github_login)), nil
		default:
			return nil, fmt.Errorf("unexpected request %s %s", request.Method, request.URL.String())
		}
	})
	t.Cleanup(func() { http.DefaultTransport = previous_transport })

	if api_err := route.Api_oauth_github_unlink(tool.Config{IP: "1.2.3.4", Session: New_oauth_test_session()}); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous unlink error = %v, want require auth", api_err)
	}
	if _, api_err := route.Api_oauth_github_start(tool.Config{IP: "1.2.3.4", Session: New_oauth_test_session()}, "bogus"); api_err == nil {
		t.Fatalf("invalid mode must fail")
	}
	if _, api_err := route.Api_oauth_github_start(tool.Config{IP: "1.2.3.4", Session: New_oauth_test_session()}, "link"); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("anonymous link start error = %v, want require auth", api_err)
	}

	login_session := New_oauth_test_session()
	anon := tool.Config{IP: "1.2.3.4", Session: login_session}
	page := route.View_login_login(anon)
	if !strings.Contains(page, `href="/login/github"`) {
		t.Fatalf("login page lacks GitHub login link")
	}

	start, api_err := route.Api_oauth_github_start(anon, "login")
	if api_err != nil || start.Response != tool.Api_status_ok {
		t.Fatalf("login start = %+v err %v", start, api_err)
	}
	state := Oauth_test_extract_state(t, start.Url)
	if stored, _ := login_session.Get("oauth_github_state").(string); stored != state {
		t.Fatalf("stored state = %q, want %q", stored, state)
	}
	if _, api_err := route.Api_oauth_github_callback(anon, "code-1", "wrong-state", ""); api_err == nil || api_err.Code != "oauth state error" {
		t.Fatalf("wrong state error = %v, want oauth state error", api_err)
	}
	if _, api_err := route.Api_oauth_github_callback(anon, "code-1", state, ""); api_err == nil || api_err.Code != "oauth state error" {
		t.Fatalf("consumed state error = %v, want oauth state error", api_err)
	}

	start, api_err = route.Api_oauth_github_start(anon, "login")
	if api_err != nil {
		t.Fatalf("login start 2: %v", api_err)
	}
	state = Oauth_test_extract_state(t, start.Url)
	if _, api_err := route.Api_oauth_github_callback(anon, "code-1", state, ""); api_err == nil || api_err.Code != "oauth github not linked" {
		t.Fatalf("unlinked callback error = %v, want oauth github not linked", api_err)
	}

	link_session := New_oauth_test_session()
	user_config := tool.Config{IP: "oauth_user", Session: link_session}
	if page := route.View_user_setting(user_config, nil); !strings.Contains(page, `href="/login/github/link"`) {
		t.Fatalf("user settings page lacks GitHub link action")
	}
	start, api_err = route.Api_oauth_github_start(user_config, "link")
	if api_err != nil {
		t.Fatalf("link start = %+v err %v", start, api_err)
	}
	state = Oauth_test_extract_state(t, start.Url)
	link_result, api_err := route.Api_oauth_github_callback(user_config, "code-1", state, "")
	if api_err != nil || link_result.Next != "change" {
		t.Fatalf("link callback = %+v err %v", link_result, api_err)
	}
	if got := tool.Get_user_set_data(db, "oauth_user", "oauth_github_id"); got != "123456789" {
		t.Fatalf("linked github id = %q", got)
	}
	if got := tool.Get_user_set_data(db, "oauth_user", "oauth_github_login"); got != "octocat" {
		t.Fatalf("linked github login = %q", got)
	}
	user_config2 := tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}
	if page := route.View_user_setting(user_config2, nil); !strings.Contains(page, `action="/login/github/unlink"`) || !strings.Contains(page, "octocat") {
		t.Fatalf("linked user settings page lacks unlink form or login")
	}

	user2_config := tool.Config{IP: "oauth_user2", Session: New_oauth_test_session()}
	start, api_err = route.Api_oauth_github_start(user2_config, "link")
	if api_err != nil {
		t.Fatalf("second user link start: %v", api_err)
	}
	state = Oauth_test_extract_state(t, start.Url)
	if _, api_err := route.Api_oauth_github_callback(user2_config, "code-1", state, ""); api_err == nil || api_err.Code != "oauth github already linked" {
		t.Fatalf("duplicate link error = %v, want oauth github already linked", api_err)
	}

	github_id = 987654321
	github_login = "othercat"
	start, api_err = route.Api_oauth_github_start(user_config, "link")
	if api_err != nil {
		t.Fatalf("conflict link start: %v", api_err)
	}
	state = Oauth_test_extract_state(t, start.Url)
	if _, api_err := route.Api_oauth_github_callback(user_config, "code-1", state, ""); api_err == nil || api_err.Code != "oauth github link conflict" {
		t.Fatalf("link conflict error = %v, want oauth github link conflict", api_err)
	}
	if got := tool.Get_user_set_data(db, "oauth_user", "oauth_github_id"); got != "123456789" {
		t.Fatalf("conflict changed linked github id = %q", got)
	}
	github_id = 123456789
	github_login = "octocat"

	login_session2 := New_oauth_test_session()
	anon2 := tool.Config{IP: "1.2.3.4", Session: login_session2}
	start, api_err = route.Api_oauth_github_start(anon2, "login")
	if api_err != nil {
		t.Fatalf("login start 3: %v", api_err)
	}
	state = Oauth_test_extract_state(t, start.Url)
	login_result, api_err := route.Api_oauth_github_callback(anon2, "code-1", state, "")
	if api_err != nil || login_result.Next != "user" {
		t.Fatalf("login callback = %+v err %v", login_result, api_err)
	}
	if id, _ := login_session2.Get("id").(string); id != "oauth_user" {
		t.Fatalf("login session id = %q, want oauth_user", id)
	}

	exec(`insert into user_set (name, id, data) values ('2fa', 'oauth_user', 'on')`)
	login_session3 := New_oauth_test_session()
	anon3 := tool.Config{IP: "1.2.3.4", Session: login_session3}
	start, api_err = route.Api_oauth_github_start(anon3, "login")
	if api_err != nil {
		t.Fatalf("2fa login start: %v", api_err)
	}
	state = Oauth_test_extract_state(t, start.Url)
	login_result, api_err = route.Api_oauth_github_callback(anon3, "code-1", state, "")
	if api_err != nil || login_result.Next != "2fa" {
		t.Fatalf("2fa login callback = %+v err %v", login_result, api_err)
	}
	if id, _ := login_session3.Get("id").(string); id != "" {
		t.Fatalf("2fa login set session id = %q", id)
	}
	if login_id, _ := login_session3.Get("login_id").(string); login_id != "oauth_user" {
		t.Fatalf("2fa login login_id = %q, want oauth_user", login_id)
	}
	exec(`delete from user_set where name = '2fa' and id = 'oauth_user'`)

	view_session := New_oauth_test_session()
	view_config := tool.Config{IP: "1.2.3.4", Session: view_session}
	view_start := route.View_login_github(view_config, "login")
	target, ok := tool.Get_redirect_target(view_start)
	if !ok {
		t.Fatalf("view start is not a redirect: %q", view_start)
	}
	view_state := Oauth_test_extract_state(t, target)
	view_callback := route.View_login_github_callback(view_config, "code-1", view_state, "")
	if target, ok := tool.Get_redirect_target(view_callback); !ok || target != "/user" {
		t.Fatalf("view callback redirect = %q ok=%v, want /user", target, ok)
	}
	if id, _ := view_session.Get("id").(string); id != "oauth_user" {
		t.Fatalf("view login session id = %q", id)
	}

	if _, api_err := route.Api_oauth_github_start(user_config2, "login"); api_err == nil || api_err.Status != tool.Api_status_require_auth {
		t.Fatalf("logged in login start error = %v, want require auth", api_err)
	}

	if api_err := route.Api_oauth_github_unlink(tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}); api_err != nil {
		t.Fatalf("unlink = %v", api_err)
	}
	if got := tool.Get_user_set_data(db, "oauth_user", "oauth_github_id"); got != "" {
		t.Fatalf("unlinked github id = %q", got)
	}
	if page := route.View_user_setting(tool.Config{IP: "oauth_user", Session: New_oauth_test_session()}, nil); !strings.Contains(page, `href="/login/github/link"`) {
		t.Fatalf("unlinked user settings page lacks link action")
	}

}
