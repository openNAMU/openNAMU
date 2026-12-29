package test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_base_path_http_integration(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	if _, err := db.Exec("insert into other (name, data, coverage) values ('domain', 'example.com', '')"); err != nil {
		t.Fatalf("seed domain: %v", err)
	}
	if _, err := db.Exec("insert into data (title, data) values (?, ?)", "IntegrationDoc", "[[PublicDoc]]\n\n[[PublicDoc|label]]"); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	if _, err := db.Exec("insert into alist (name, acl) values ('user', 'login_available')"); err != nil {
		t.Fatalf("seed user permission: %v", err)
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', '127.0.0.1', 'owner')"); err != nil {
		t.Fatalf("seed local test client permission: %v", err)
	}
	if api_err := route.Api_add_user(tool.Config{IP: "admin_ip"}, "integration_login", "password123", "", ""); api_err != nil {
		t.Fatalf("add integration user: %v", api_err)
	}

	t.Chdir(t.TempDir())
	sitemap_data := `<?xml version="1.0" encoding="UTF-8"?><sitemapindex></sitemapindex>`
	if err := os.WriteFile("sitemap.xml", []byte(sitemap_data), 0644); err != nil {
		t.Fatalf("seed sitemap: %v", err)
	}

	prev_mode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(prev_mode) })

	router := gin.New()
	router.Use(tool.Session_middleware())
	router.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, route.Get_frontpage_url())
	})
	router.GET("/w/*doc_name", func(c *gin.Context) {
		data, status_code := route.View_w(c, route.Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"), "")
		route.Write_data(c, status_code, "text/html; charset=utf-8", []byte(data))
	})
	router.GET("/login", func(c *gin.Context) {
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_login(route.Make_route_config(c))))
	})
	router.POST("/login", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		data := route.View_login_login_post_full(route.Make_route_config(c), c.PostForm("id"), c.PostForm("password"), "")
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})
	router.GET("/register", func(c *gin.Context) {
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_register(route.Make_route_config(c))))
	})
	router.GET("/user", func(c *gin.Context) {
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_safe(route.Make_route_config(c), "")))
	})
	router.GET("/edit/*doc_name", func(c *gin.Context) {
		data := route.View_edit(route.Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"), "")
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})
	router.POST("/edit/*doc_name", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		doc_name := strings.TrimPrefix(c.Param("doc_name"), "/")
		preview := c.PostForm("preview")
		if preview == "normal" || preview == "dark" {
			data := route.View_edit_preview(route.Make_route_config(c), doc_name, c.PostForm("content"), preview, c.PostForm("send"))
			route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
			return
		}
		data := route.View_edit_post(
			route.Make_route_config(c),
			doc_name,
			c.PostForm("content"),
			c.PostForm("send"),
			c.PostForm("copyright_agreement"),
			"",
			c.PostForm("ver"),
			c.PostForm("merge_note"),
		)
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})
	router.GET("/change", func(c *gin.Context) {
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_setting(route.Make_route_config(c), nil)))
	})
	router.GET("/change/skin_set", func(c *gin.Context) {
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_skin_set(route.Make_route_config(c))))
	})
	router.GET("/login/:provider/callback", func(c *gin.Context) {
		data := route.View_login_oauth_callback(route.Make_route_config(c), c.Param("provider"), c.Query("code"), c.Query("state"), c.Query("error"))
		route.Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})
	router.GET("/robots.txt", func(c *gin.Context) {
		data := route.View_robots_txt(route.Make_route_config(c), c.Request.Host)
		route.Write_data(c, http.StatusOK, "text/plain; charset=utf-8", []byte(data))
	})
	router.GET("/rss/recent", func(c *gin.Context) {
		data := route.View_rss_recent(route.Make_route_config(c), c.Request.Host)
		route.Write_data(c, http.StatusOK, "application/rss+xml; charset=utf-8", []byte(data))
	})
	router.GET("/api/recent_change/:limit", func(c *gin.Context) {
		data := route.Api_list_recent_change(route.Make_route_config(c), "normal", c.Param("limit"), "1")
		c.JSON(http.StatusOK, data)
	})
	router.GET("/views/*name", route.View_view_file)
	route.Register_sitemap_file_routes(router)

	handler, err := route.Base_path_handler(router, "/wiki")
	if err != nil {
		t.Fatalf("base path handler: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	no_redirect := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	do_request := func(client *http.Client, method string, path string, values url.Values) (*http.Response, string) {
		t.Helper()
		var body io.Reader
		if values != nil {
			body = strings.NewReader(values.Encode())
		}
		req, err := http.NewRequest(method, server.URL+path, body)
		if err != nil {
			t.Fatalf("new request %s %s: %v", method, path, err)
		}
		if values != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request %s %s: %v", method, path, err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("read response %s %s: %v", method, path, err)
		}
		return resp, string(data)
	}

	resp, _ := do_request(no_redirect, http.MethodGet, "/wiki", nil)
	if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "/wiki/" {
		t.Fatalf("GET /wiki = %d %q, want 308 /wiki/", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, _ = do_request(no_redirect, http.MethodGet, "/wiki?x=1", nil)
	if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "/wiki/?x=1" {
		t.Fatalf("GET /wiki?x=1 = %d %q, want 308 /wiki/?x=1", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, _ = do_request(no_redirect, http.MethodGet, "/w/IntegrationDoc", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /w/IntegrationDoc outside prefix = %d, want 404", resp.StatusCode)
	}
	resp, _ = do_request(no_redirect, http.MethodGet, "/wiki/", nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/wiki/w/FrontPage" {
		t.Fatalf("GET /wiki/ = %d %q, want 302 /wiki/w/FrontPage", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, body := do_request(no_redirect, http.MethodGet, "/wiki/w/IntegrationDoc", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /wiki/w/IntegrationDoc = %d", resp.StatusCode)
	}
	for _, needle := range []string{
		`href="/wiki/w/PublicDoc"`,
		`href="/wiki/edit/IntegrationDoc"`,
		`href="/wiki/views/main_css/css/main.css.cache_v297"`,
		`window.OpenNAMUBasePath="/wiki"`,
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("document page missing %q", needle)
		}
	}
	if strings.Contains(body, `href="/w/`) {
		t.Fatalf("document page still has unprefixed root link")
	}

	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/edit/IntegrationDoc", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `action="/wiki/edit/IntegrationDoc"`) {
		t.Fatalf("GET /wiki/edit/IntegrationDoc = %d, missing base path form action", resp.StatusCode)
	}
	resp, body = do_request(no_redirect, http.MethodPost, "/wiki/edit/IntegrationDoc", url.Values{"content": {"[[PublicDoc]] preview"}, "preview": {"normal"}, "send": {"preview test"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `href="/wiki/w/PublicDoc"`) {
		t.Fatalf("POST /wiki/edit/IntegrationDoc preview = %d, missing base path preview link", resp.StatusCode)
	}
	current_rev := tool.Get_document_revision(db, "IntegrationDoc")
	resp, _ = do_request(no_redirect, http.MethodPost, "/wiki/edit/IntegrationDoc", url.Values{
		"content":             {"[[PublicDoc]] updated"},
		"send":                {"integration edit"},
		"copyright_agreement": {"yes"},
		"ver":                 {current_rev},
	})
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/wiki/w/IntegrationDoc" {
		t.Fatalf("POST /wiki/edit/IntegrationDoc save = %d %q, want 302 /wiki/w/IntegrationDoc", resp.StatusCode, resp.Header.Get("Location"))
	}
	var updated_data string
	if err := db.QueryRow("select data from data where title = ?", "IntegrationDoc").Scan(&updated_data); err != nil || updated_data != "[[PublicDoc]] updated" {
		t.Fatalf("integration edit did not save document: %q err=%v", updated_data, err)
	}

	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/login", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `href="/wiki/user"`) || !strings.Contains(body, `window.OpenNAMUBasePath="/wiki"`) {
		t.Fatalf("GET /wiki/login = %d, missing base path menu/helper", resp.StatusCode)
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/register", nil)
	if resp.StatusCode != http.StatusOK || strings.Contains(body, `href="/w/`) {
		t.Fatalf("GET /wiki/register = %d, unexpected root link", resp.StatusCode)
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/change/skin_set", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `href="/wiki/change/skin_set/main"`) || !strings.Contains(body, `src="/wiki/views/ringo/js/sidebar.js.cache_v9"`) {
		t.Fatalf("GET /wiki/change/skin_set = %d, missing base path menu/assets", resp.StatusCode)
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/login/github/callback", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `window.OpenNAMUBasePath="/wiki"`) {
		t.Fatalf("GET /wiki/login/github/callback = %d, missing base path error page", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "" && !strings.HasPrefix(loc, "/wiki/") {
		t.Fatalf("OAuth callback redirect %q lacks base path", loc)
	}

	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/robots.txt", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /wiki/robots.txt = %d", resp.StatusCode)
	}
	for _, needle := range []string{
		"Disallow: /wiki/\n",
		"Allow: /wiki/w/\n",
		"Sitemap: http://example.com/wiki/sitemap.xml",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("robots.txt missing %q:\n%s", needle, body)
		}
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/rss/recent", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "http://example.com/wiki/recent_change") {
		t.Fatalf("GET /wiki/rss/recent = %d, missing base path feed link", resp.StatusCode)
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/sitemap.xml", nil)
	if resp.StatusCode != http.StatusOK || body != sitemap_data {
		t.Fatalf("GET /wiki/sitemap.xml = %d %q", resp.StatusCode, body)
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/api/recent_change/10", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "application/json") || !strings.Contains(body, `"response"`) {
		t.Fatalf("GET /wiki/api/recent_change/10 = %d %q %q", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/views/main_css/css/main.css.cache_v297", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "url(../file/icon/tool.svg)") {
		t.Fatalf("GET /wiki main.css = %d", resp.StatusCode)
	}
	resp, body = do_request(no_redirect, http.MethodGet, "/wiki/views/ringo/js/sidebar.js.cache_v9", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "ringo_do_url") {
		t.Fatalf("GET /wiki sidebar.js = %d", resp.StatusCode)
	}

	jar, _ := cookiejar.New(nil)
	login_client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, _ = do_request(login_client, http.MethodPost, "/wiki/login", url.Values{"id": {"integration_login"}, "password": {"password123"}})
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/wiki/user" {
		t.Fatalf("POST /wiki/login = %d %q, want 302 /wiki/user", resp.StatusCode, resp.Header.Get("Location"))
	}
	found_session_cookie := false
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "opennamu_session" {
			found_session_cookie = true
			if cookie.Path != "/wiki" {
				t.Fatalf("session cookie path = %q, want /wiki", cookie.Path)
			}
		}
	}
	if !found_session_cookie {
		t.Fatalf("login response did not set session cookie")
	}
	resp, body = do_request(login_client, http.MethodGet, "/wiki/user", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "integration_login") {
		t.Fatalf("GET /wiki/user after login = %d, missing logged-in user", resp.StatusCode)
	}
}

func Test_base_path_upload_and_oauth_help(t *testing.T) {
	t.Cleanup(func() {
		_ = tool.Set_base_path("")
	})
	if err := tool.Set_base_path("/wiki"); err != nil {
		t.Fatalf("set base path: %v", err)
	}

	db := Audit_setup(t, "sqlite")
	Audit_seed_auth(db, t)
	config := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	external_page := route.View_setting_external(config)
	if !strings.Contains(external_page, "/wiki/login/github/callback") {
		t.Fatalf("OAuth settings help missing base path callback URL")
	}
	if strings.Contains(external_page, "(/login/github/callback)") {
		t.Fatalf("OAuth settings help still contains unprefixed callback URL")
	}

	file_dir := filepath.Join(t.TempDir(), "images")
	if err := os.MkdirAll(file_dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into other (name, data, coverage) values ('image_where', ?, '')", file_dir); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("insert into html_filter (html, kind, plus, plus_t) values ('png', 'extension', '', '')"); err != nil {
		t.Fatal(err)
	}

	output := route.View_edit_file_upload_post(config, []route.Upload_file_data{{
		File_name: "BasePathUpload",
		File_ext:  "png",
		License:   "direct_input",
		File_data: []byte("base path upload"),
	}})
	redirect_target, redirected := tool.Get_redirect_target(output)
	want_redirect := "/wiki/w/" + tool.Url_parser("file:BasePathUpload.png")
	if !redirected || redirect_target != want_redirect {
		t.Fatalf("upload output = %q, want redirect to %q", output, want_redirect)
	}
	var stored_data string
	if err := db.QueryRow("select data from data where title = ?", "file:BasePathUpload.png").Scan(&stored_data); err != nil || stored_data == "" {
		t.Fatalf("uploaded file document not stored: %v", err)
	}
}

func Test_base_path_handler_rejects_unsafe_paths(t *testing.T) {
	for _, path := range []string{
		"/wiki/../w/Doc",
		"/wiki/%2e%2e/w/Doc",
		"/wiki/w/../Doc",
		"/wiki/%2e%2e/",
		"/wiki//w/Doc",
		"/wiki/w%5c..%5cDoc",
		"/wiki/w/Doc/..",
	} {
		called := false
		test_handler, test_err := route.Base_path_handler(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			called = true
			writer.WriteHeader(http.StatusNoContent)
		}), "/wiki")
		if test_err != nil {
			t.Fatalf("base path handler: %v", test_err)
		}
		request := httptest.NewRequest(http.MethodGet, path, nil)
		recorder := httptest.NewRecorder()
		test_handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound || called {
			t.Fatalf("path %q = %d called=%v, want 404 without next handler", path, recorder.Code, called)
		}
	}
}
