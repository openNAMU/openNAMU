package test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"opennamu/route"
	"opennamu/route/tool"
)

func Email_session_test_router(t *testing.T) (*gin.Engine, *httptest.Server) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(tool.Session_middleware())
	config := func(c *gin.Context) tool.Config {
		return tool.Config{
			IP:      tool.Get_IP(c),
			Cookies: tool.Get_Cookies(c),
			Session: tool.Get_session(c),
		}
	}
	router.POST("/test/login", func(c *gin.Context) {
		if err := c.Request.ParseForm(); err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		result, api_err := route.Api_login_post(config(c), c.PostForm("id"), c.PostForm("password"), "")
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, result)
	})
	router.POST("/test/logout", func(c *gin.Context) {
		api_err := route.Api_login_logout(config(c))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.Status(http.StatusNoContent)
	})
	router.GET("/test/identity", func(c *gin.Context) {
		c.String(http.StatusOK, tool.Get_IP(c))
	})
	router.POST("/test/login/find", func(c *gin.Context) {
		if err := c.Request.ParseForm(); err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		body := route.View_login_find(config(c), c.Request.PostForm)
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(body))
	})
	router.POST("/test/login/find/key", func(c *gin.Context) {
		if err := c.Request.ParseForm(); err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		body := route.View_login_find_key(config(c), c.Request.PostForm)
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(body))
	})
	router.GET("/test/session/set_expired", func(c *gin.Context) {
		session := tool.Get_session(c)
		session.Set("reset_id", "email_session_victim")
		session.Set("reset_time", time.Now().Add(-20*time.Minute).Unix())
		if err := session.Save(); err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusNoContent)
	})
	router.GET("/test/session/init", func(c *gin.Context) {
		session := tool.Get_session(c)
		session.Set("initialized", "1")
		if err := session.Save(); err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusNoContent)
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return router, server
}

func Email_session_test_client() (*http.Client, *cookiejar.Jar) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client, jar
}

func Email_session_test_request(t *testing.T, client *http.Client, method string, target_url string, form url.Values) (*http.Response, string) {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	request, err := http.NewRequest(method, target_url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, target_url, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response, string(data)
}

func Email_session_test_cookie_value(response *http.Response, name string) string {
	value := ""
	for _, cookie := range response.Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			value = cookie.Value
		}
	}
	return value
}

func Email_session_test_identity(t *testing.T, client *http.Client, target_url string) string {
	t.Helper()
	response, body := Email_session_test_request(t, client, http.MethodGet, target_url+"/test/identity", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("identity status = %d", response.StatusCode)
	}
	return body
}

func Test_email_reset_session_state_is_cleared_and_bounded(t *testing.T) {
	db := Audit_setup(t, "sqlite")
	Audit_seed_auth(db, t)
	if _, err := db.Exec("insert into alist (name, acl) values ('ip', 'captcha_pass')"); err != nil {
		t.Fatalf("seed ip captcha permission: %v", err)
	}
	for _, user := range []struct {
		id   string
		pass string
	}{
		{"email_session_victim", "oldpass123"},
		{"email_session_attacker", "attackerpass"},
	} {
		password_hash := tool.Password_encode(db, user.pass, "sha3")
		for _, value := range [][2]string{
			{"pw", password_hash},
			{"acl", "user"},
			{"date", "2026-01-01 00:00:00"},
			{"encode", "sha3"},
		} {
			if _, err := db.Exec(
				"insert into user_set (id, name, data) values (?, ?, ?)",
				user.id,
				value[0],
				value[1],
			); err != nil {
				t.Fatalf("seed user %s %s: %v", user.id, value[0], err)
			}
		}
	}
	random_key := "email_session_known_random_key"
	if _, err := db.Exec(
		"insert into user_set (id, name, data) values (?, 'random_key', ?)",
		"email_session_victim",
		random_key,
	); err != nil {
		t.Fatalf("seed random_key: %v", err)
	}

	t.Setenv("NAMU_SESSION_KEY", "email_session_security_test_key")
	_, server := Email_session_test_router(t)
	base_url := server.URL

	t.Run("login_rotates_session_and_logout_invalidates_old_cookie", func(t *testing.T) {
		client, _ := Email_session_test_client()
		init_response, _ := Email_session_test_request(t, client, http.MethodGet, base_url+"/test/session/init", nil)
		if init_response.StatusCode != http.StatusNoContent {
			t.Fatalf("session init status = %d", init_response.StatusCode)
		}
		pre_login_cookie := ""
		base_parsed, _ := url.Parse(base_url)
		for _, cookie := range client.Jar.Cookies(base_parsed) {
			if cookie.Name == "opennamu_session" {
				pre_login_cookie = cookie.Value
			}
		}
		if pre_login_cookie == "" {
			t.Fatal("pre-login cookie not issued")
		}

		response, body := Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login", url.Values{
			"id":       {"email_session_victim"},
			"password": {"oldpass123"},
		})
		if response.StatusCode != http.StatusOK || !strings.Contains(body, `"response":"ok"`) {
			t.Fatalf("login response = %d %s", response.StatusCode, body)
		}
		authenticated_cookie := Email_session_test_cookie_value(response, "opennamu_session")
		if authenticated_cookie == "" {
			t.Fatal("login did not issue a new session cookie")
		}
		if Email_session_test_identity(t, client, base_url) != "email_session_victim" {
			t.Fatal("new session cookie did not authenticate")
		}

		old_client := &http.Client{}
		replay_request, _ := http.NewRequest(http.MethodGet, base_url+"/test/identity", nil)
		replay_request.AddCookie(&http.Cookie{Name: "opennamu_session", Value: pre_login_cookie})
		replay_response, err := old_client.Do(replay_request)
		if err != nil {
			t.Fatalf("replay pre-login cookie: %v", err)
		}
		replay_data, _ := io.ReadAll(replay_response.Body)
		replay_response.Body.Close()
		if string(replay_data) == "email_session_victim" {
			t.Fatal("pre-login session cookie still authenticates after rotation")
		}

		response, _ = Email_session_test_request(t, client, http.MethodPost, base_url+"/test/logout", nil)
		if response.StatusCode != http.StatusNoContent {
			t.Fatalf("logout status = %d", response.StatusCode)
		}
		if Email_session_test_identity(t, client, base_url) == "email_session_victim" {
			t.Fatal("session still authenticates after logout")
		}
		old_client = &http.Client{}
		replay_request, _ = http.NewRequest(http.MethodGet, base_url+"/test/identity", nil)
		replay_request.AddCookie(&http.Cookie{Name: "opennamu_session", Value: authenticated_cookie})
		replay_response, err = old_client.Do(replay_request)
		if err != nil {
			t.Fatalf("replay logged-out cookie: %v", err)
		}
		replay_data, _ = io.ReadAll(replay_response.Body)
		replay_response.Body.Close()
		if string(replay_data) == "email_session_victim" {
			t.Fatal("old authenticated session cookie still works after logout")
		}
	})

	t.Run("logout_clears_pending_password_reset", func(t *testing.T) {
		client, _ := Email_session_test_client()
		response, _ := Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login/find", url.Values{
			"key": {random_key},
		})
		if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/login/find/key" {
			t.Fatalf("find response = %d %s", response.StatusCode, response.Header.Get("Location"))
		}
		response, _ = Email_session_test_request(t, client, http.MethodPost, base_url+"/test/logout", nil)
		if response.StatusCode != http.StatusNoContent {
			t.Fatalf("logout status = %d", response.StatusCode)
		}
		response, _ = Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login/find/key", url.Values{
			"password":       {"changedpass"},
			"password_check": {"changedpass"},
		})
		if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/login/find" {
			t.Fatalf("reset after logout = %d %s", response.StatusCode, response.Header.Get("Location"))
		}
		if !tool.Password_check(db, "email_session_victim", "oldpass123") {
			t.Fatal("password changed after logout cleared pending reset")
		}
	})

	t.Run("other_login_clears_pending_password_reset", func(t *testing.T) {
		client, _ := Email_session_test_client()
		response, _ := Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login/find", url.Values{
			"key": {random_key},
		})
		if response.StatusCode != http.StatusFound {
			t.Fatalf("find response = %d", response.StatusCode)
		}
		response, body := Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login", url.Values{
			"id":       {"email_session_attacker"},
			"password": {"attackerpass"},
		})
		if response.StatusCode != http.StatusOK || !strings.Contains(body, `"response":"ok"`) {
			t.Fatalf("attacker login = %d %s", response.StatusCode, body)
		}
		response, _ = Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login/find/key", url.Values{
			"password":       {"attackerreset"},
			"password_check": {"attackerreset"},
		})
		if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/login/find" {
			t.Fatalf("reset after other login = %d %s", response.StatusCode, response.Header.Get("Location"))
		}
		if !tool.Password_check(db, "email_session_victim", "oldpass123") {
			t.Fatal("victim password changed after another account logged in")
		}
	})

	t.Run("valid_reset_and_expired_reset", func(t *testing.T) {
		client, _ := Email_session_test_client()
		response, _ := Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login/find", url.Values{
			"key": {random_key},
		})
		if response.StatusCode != http.StatusFound {
			t.Fatalf("find response = %d", response.StatusCode)
		}
		response, _ = Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login/find/key", url.Values{
			"password":       {"newpass123"},
			"password_check": {"newpass123"},
		})
		if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/login" {
			t.Fatalf("valid reset = %d %s", response.StatusCode, response.Header.Get("Location"))
		}
		if !tool.Password_check(db, "email_session_victim", "newpass123") {
			t.Fatal("valid password reset did not apply")
		}

		client, _ = Email_session_test_client()
		response, _ = Email_session_test_request(t, client, http.MethodGet, base_url+"/test/session/set_expired", nil)
		if response.StatusCode != http.StatusNoContent {
			t.Fatalf("set expired status = %d", response.StatusCode)
		}
		response, _ = Email_session_test_request(t, client, http.MethodPost, base_url+"/test/login/find/key", url.Values{
			"password":       {"expiredpass"},
			"password_check": {"expiredpass"},
		})
		if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/login/find" {
			t.Fatalf("expired reset = %d %s", response.StatusCode, response.Header.Get("Location"))
		}
		if !tool.Password_check(db, "email_session_victim", "newpass123") {
			t.Fatal("expired reset changed password")
		}
	})
}
