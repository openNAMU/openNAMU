package test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"opennamu/route"
	"opennamu/route/tool"
)

// Setup_bot_key_db creates a wiki database with one named user (bot_owner).
func Setup_bot_key_db(t *testing.T) *sql.DB {
	t.Helper()

	db := Setup_raw_test_db(t)
	if _, err := db.Exec("insert into user_set (name, id, data) values ('pw', 'bot_owner', 'x')"); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	return db
}

// Bot_key_router builds a tiny router with the bot key middleware, so the
// identity it establishes can be observed without the whole site.
func Bot_key_router(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	// Get_IP reads the session, so the production middleware order is kept:
	// sessions first, then the bot key.
	store := cookie.NewStore([]byte("0123456789abcdef0123456789abcdef"))
	router.Use(sessions.Sessions("opennamu", store))
	router.Use(tool.Bot_key_middleware())
	router.GET("/api/echo", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ip": tool.Get_IP(c)})
	})
	router.POST("/api/echo", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ip": tool.Get_IP(c)})
	})
	router.GET("/web/echo", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ip": tool.Get_IP(c)})
	})

	return router
}

// Bot_key_request sends one request and returns the status and body.
func Bot_key_request(t *testing.T, router *gin.Engine, method string, path string, headers map[string]string) (int, string) {
	t.Helper()

	request := httptest.NewRequest(method, path, nil)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	return recorder.Code, recorder.Body.String()
}

// Test_bot_key_storage checks that only the hash is stored and the plain key is
// returned once.
func Test_bot_key_storage(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	key, response := tool.Bot_key_make(db, "bot_owner", "ci", false)
	if response != "ok" {
		t.Fatalf("make response = %q", response)
	}
	if !strings.HasPrefix(key, "onb_") {
		t.Fatalf("key = %q", key)
	}

	_, secret, valid := tool.Bot_key_parse(key)
	if !valid {
		t.Fatalf("key is not parseable: %q", key)
	}

	prefix, _, _ := tool.Bot_key_parse(key)
	data := ""
	if err := db.QueryRow("select data from user_set where id = ? and name = 'bot_key'", prefix).Scan(&data); err != nil {
		t.Fatalf("stored row: %v", err)
	}
	if strings.Contains(data, secret) {
		t.Fatalf("stored data contains the plain secret: %q", data)
	}

	record := map[string]any{}
	if err := json.Unmarshal([]byte(data), &record); err != nil {
		t.Fatalf("stored data is not json: %v", err)
	}
	if record["hash"] != tool.Bot_key_hash(secret) {
		t.Fatalf("stored hash mismatch")
	}
	if record["owner"] != "bot_owner" {
		t.Fatalf("stored owner = %v", record["owner"])
	}
	if record["label"] != "ci" {
		t.Fatalf("label = %v", record["label"])
	}
}

// Test_bot_key_middleware checks the identity switch on API paths only.
func Test_bot_key_middleware(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)
	router := Bot_key_router(t)

	key, response := tool.Bot_key_make(db, "bot_owner", "", false)
	if response != "ok" {
		t.Fatalf("make response = %q", response)
	}

	status, body := Bot_key_request(t, router, http.MethodGet, "/api/echo", map[string]string{
		"Authorization": "Bearer " + key,
	})
	if status != http.StatusOK || !strings.Contains(body, "bot_owner") {
		t.Fatalf("authorization header: status=%d body=%s", status, body)
	}

	// The bot key header is accepted as well.
	status, body = Bot_key_request(t, router, http.MethodGet, "/api/echo", map[string]string{
		"X-OpenNAMU-Bot-Key": key,
	})
	if status != http.StatusOK || !strings.Contains(body, "bot_owner") {
		t.Fatalf("bot key header: status=%d body=%s", status, body)
	}

	// Web paths ignore the key, so the identity stays the client IP.
	status, body = Bot_key_request(t, router, http.MethodGet, "/web/echo", map[string]string{
		"Authorization": "Bearer " + key,
	})
	if status != http.StatusOK || strings.Contains(body, "bot_owner") {
		t.Fatalf("web path changed identity: status=%d body=%s", status, body)
	}

	// An unknown key is rejected instead of silently falling back.
	status, body = Bot_key_request(t, router, http.MethodGet, "/api/echo", map[string]string{
		"Authorization": "Bearer onb_deadbeef_unknownsecret",
	})
	if status != http.StatusUnauthorized || !strings.Contains(body, "require auth") {
		t.Fatalf("unknown key: status=%d body=%s", status, body)
	}

	// No key at all keeps the existing behaviour.
	status, body = Bot_key_request(t, router, http.MethodGet, "/api/echo", nil)
	if status != http.StatusOK || strings.Contains(body, "bot_owner") {
		t.Fatalf("no key: status=%d body=%s", status, body)
	}
}

// Test_bot_key_read_only checks that a read only key cannot use POST APIs.
func Test_bot_key_read_only(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)
	router := Bot_key_router(t)

	key, response := tool.Bot_key_make(db, "bot_owner", "", true)
	if response != "ok" {
		t.Fatalf("make response = %q", response)
	}

	status, body := Bot_key_request(t, router, http.MethodGet, "/api/echo", map[string]string{
		"Authorization": "Bearer " + key,
	})
	if status != http.StatusOK || !strings.Contains(body, "bot_owner") {
		t.Fatalf("read only GET: status=%d body=%s", status, body)
	}

	status, body = Bot_key_request(t, router, http.MethodPost, "/api/echo", map[string]string{
		"Authorization": "Bearer " + key,
	})
	if status != http.StatusForbidden || !strings.Contains(body, "read only") {
		t.Fatalf("read only POST: status=%d body=%s", status, body)
	}
}

// Test_bot_key_revoke checks that a revoked key stops working immediately.
func Test_bot_key_revoke(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)
	router := Bot_key_router(t)

	key, _ := tool.Bot_key_make(db, "bot_owner", "", false)
	_, secret, _ := tool.Bot_key_parse(key)

	list := tool.Get_bot_key_list(db, "bot_owner")
	if len(list) != 1 {
		t.Fatalf("keys = %d, want 1", len(list))
	}

	if removed := tool.Bot_key_revoke(db, "bot_owner", list[0].Hash); removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if removed := tool.Bot_key_revoke(db, "bot_owner", list[0].Hash); removed != 0 {
		t.Fatalf("second revoke removed %d", removed)
	}

	status, _ := Bot_key_request(t, router, http.MethodGet, "/api/echo", map[string]string{
		"Authorization": "Bearer " + key,
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("revoked key status = %d, want 401", status)
	}

	// Another user's key is untouched by a revoke that names a different owner.
	other, _ := tool.Bot_key_make(db, "bot_owner", "", false)
	_, other_secret, _ := tool.Bot_key_parse(other)
	if other_secret == secret {
		t.Fatalf("two keys share a secret")
	}
	if removed := tool.Bot_key_revoke(db, "someone_else", ""); removed != 0 {
		t.Fatalf("foreign revoke removed %d", removed)
	}
	if status, _ := Bot_key_request(t, router, http.MethodGet, "/api/echo", map[string]string{
		"Authorization": "Bearer " + other,
	}); status != http.StatusOK {
		t.Fatalf("unrelated key revoked: status=%d", status)
	}
}

// Test_bot_key_permissions checks that a bot follows the owner's permissions.
func Test_bot_key_permissions(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	key, _ := tool.Bot_key_make(db, "bot_owner", "", false)
	user_id, read_only, valid := tool.Bot_key_verify(db, key)
	if !valid || user_id != "bot_owner" || read_only {
		t.Fatalf("verify = %q %v %v", user_id, read_only, valid)
	}

	// The owner has no edit permission in this fresh wiki, so neither does the bot.
	if tool.Check_permission(db, "edit", user_id) {
		t.Fatalf("unexpected edit permission for the test user")
	}

	// A key of a user that does have permissions inherits them.
	if _, err := db.Exec("insert into user_set (name, id, data) values ('pw', 'bot_admin', 'x')"); err != nil {
		t.Fatalf("seed admin user: %v", err)
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'bot_admin', 'owner')"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}
	admin_key, _ := tool.Bot_key_make(db, "bot_admin", "", false)
	admin_id, _, admin_valid := tool.Bot_key_verify(db, admin_key)
	if !admin_valid || admin_id != "bot_admin" {
		t.Fatalf("admin verify = %q %v", admin_id, admin_valid)
	}
	if !tool.Check_permission(db, "edit", admin_id) {
		t.Fatalf("owner bot lost its permissions")
	}
}

// Test_bot_key_last_used checks the throttled last_used update.
func Test_bot_key_last_used(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	key, _ := tool.Bot_key_make(db, "bot_owner", "", false)
	if _, _, valid := tool.Bot_key_verify(db, key); !valid {
		t.Fatalf("verify failed")
	}

	list := tool.Get_bot_key_list(db, "bot_owner")
	if len(list) != 1 || list[0].Last_used == "" {
		t.Fatalf("last_used not recorded: %+v", list)
	}

	// A second verification within the interval does not rewrite the row.
	key_prefix, _, _ := tool.Bot_key_parse(key)
	before := ""
	if err := db.QueryRow("select data from user_set where id = ? and name = 'bot_key'", key_prefix).Scan(&before); err != nil {
		t.Fatalf("read row: %v", err)
	}
	if _, _, valid := tool.Bot_key_verify(db, key); !valid {
		t.Fatalf("second verify failed")
	}
	after := ""
	if err := db.QueryRow("select data from user_set where id = ? and name = 'bot_key'", key_prefix).Scan(&after); err != nil {
		t.Fatalf("read row: %v", err)
	}
	if before != after {
		t.Fatalf("row rewritten within the throttle interval")
	}
}

// Test_api_bot_key covers the API surface used by the settings page.
func Test_api_bot_key(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	// IP users have no account, so the API refuses them.
	if response, _ := route.Api_bot_key_list(Identifier_config("1.2.3.4"))["response"].(string); response != "require auth" {
		t.Fatalf("ip list response = %q", response)
	}

	config := Identifier_config("bot_owner")
	created := route.Api_bot_key_post(config, "make", "ci", "", false)
	if response, _ := created["response"].(string); response != "ok" {
		t.Fatalf("make response = %q", response)
	}
	key, _ := created["key"].(string)
	if !strings.HasPrefix(key, "onb_") {
		t.Fatalf("created key = %q", key)
	}

	list_data := route.Api_bot_key_list(config)
	list, _ := list_data["data"].([][]string)
	if len(list) != 1 || list[0][1] != "ci" {
		t.Fatalf("list = %v", list)
	}

	revoked := route.Api_bot_key_post(config, "revoke", "", list[0][0], false)
	if response, _ := revoked["response"].(string); response != "ok" {
		t.Fatalf("revoke response = %q", response)
	}
	if _, _, valid := tool.Bot_key_verify(db, key); valid {
		t.Fatalf("revoked key still verifies")
	}
}

// Test_view_bot_key checks the settings page renders the key list and that the
// user settings page links to it.
func Test_view_bot_key(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	// The pongo2 filters are registered by an init in this test package.
	config := Identifier_config("bot_owner")

	empty_page := route.View_bot_key(config, nil)
	if !strings.Contains(empty_page, `name="make"`) || !strings.Contains(empty_page, "bot_key") && !strings.Contains(empty_page, "봇 키") {
		t.Fatalf("bot key page misses the create form")
	}

	key, response := tool.Bot_key_make(db, "bot_owner", "ci-label", false)
	if response != "ok" {
		t.Fatalf("make response = %q", response)
	}
	_, _, valid := tool.Bot_key_parse(key)
	if !valid {
		t.Fatalf("key not parseable")
	}

	page := route.View_bot_key(config, nil)
	if !strings.Contains(page, "ci-label") {
		t.Fatalf("bot key page misses the key label")
	}
	// The page must not leak the secret itself.
	_, secret, _ := tool.Bot_key_parse(key)
	if strings.Contains(page, secret) {
		t.Fatalf("bot key page leaks the secret")
	}

	// A newly created key is shown once in the response of the create POST.
	created_page := route.View_bot_key(config, url.Values{"make": {"1"}, "label": {"second"}})
	if !strings.Contains(created_page, "onb_") {
		t.Fatalf("created key is not shown on the create response")
	}

	if !strings.Contains(route.View_user_setting(config, nil), `href="/bot_key"`) {
		t.Fatalf("user settings page misses the bot key link")
	}
}

// Test_api_bot_key_admin checks the owner-only list and revocation of other
// users' keys.
func Test_api_bot_key_admin(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	// bot_owner is not an owner, so the admin API refuses it.
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'bot_owner', 'admin')"); err != nil {
		t.Fatalf("seed admin acl: %v", err)
	}
	if response, _ := route.Api_bot_key_admin_list(Identifier_config("bot_owner"))["response"].(string); response != "require auth" {
		t.Fatalf("admin response = %q, want require auth", response)
	}

	// An owner can list and revoke every key.
	if _, err := db.Exec("insert into user_set (name, id, data) values ('pw', 'bot_root', 'x')"); err != nil {
		t.Fatalf("seed root user: %v", err)
	}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'bot_root', 'owner')"); err != nil {
		t.Fatalf("seed owner acl: %v", err)
	}
	config := Identifier_config("bot_root")

	owner_key, _ := tool.Bot_key_make(db, "bot_owner", "ci", false)
	second_key, _ := tool.Bot_key_make(db, "bot_owner", "ci2", true)

	list_data := route.Api_bot_key_admin_list(config)
	if response, _ := list_data["response"].(string); response != "ok" {
		t.Fatalf("owner list response = %q", response)
	}
	list, _ := list_data["data"].([][]string)
	if len(list) != 2 || list[0][0] != "bot_owner" {
		t.Fatalf("admin list = %v", list)
	}

	// The manager menu needs the embedded version data the server sets.
	if version_data, err := os.ReadFile(filepath.Join("..", "version.json")); err == nil {
		tool.Set_builtin_version_data(version_data)
	}

	// The manager menu shows the admin page link only for owners.
	if !strings.Contains(route.View_main_manager(config), "/bot_key_admin") {
		t.Fatalf("owner manager menu misses the bot key admin link")
	}
	if strings.Contains(route.View_main_manager(Identifier_config("bot_owner")), "/bot_key_admin") {
		t.Fatalf("non-owner manager menu shows the bot key admin link")
	}

	// The owner page renders the list and revoke buttons while keys exist.
	page := route.View_bot_key_admin(config, nil)
	if !strings.Contains(page, `name="prefix"`) || !strings.Contains(page, "bot_owner") {
		t.Fatalf("admin page misses the revoke form")
	}

	// Revoke one key of another user by prefix.
	revoked := route.Api_bot_key_admin_post(config, "bot_owner", list[0][1])
	if response, _ := revoked["response"].(string); response != "ok" {
		t.Fatalf("admin revoke response = %q", response)
	}
	verified := false
	for _, key := range []string{owner_key, second_key} {
		if _, _, valid := tool.Bot_key_verify(db, key); valid {
			verified = true
		}
	}
	if !verified {
		t.Fatalf("every key was revoked, one should remain")
	}

	// An empty prefix removes the rest for that user.
	if response, _ := route.Api_bot_key_admin_post(config, "bot_owner", "")["response"].(string); response != "ok" {
		t.Fatalf("admin revoke all response = %q", response)
	}
	if len(tool.Get_bot_key_list(db, "bot_owner")) != 0 {
		t.Fatalf("keys remain after revoke all")
	}

}

// Test_bot_key_removed_account checks that a key stops working when the account
// behind it disappears, so it cannot fall back to anonymous permissions.
func Test_bot_key_removed_account(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)
	router := Bot_key_router(t)

	key, response := tool.Bot_key_make(db, "bot_owner", "", false)
	if response != "ok" {
		t.Fatalf("make response = %q", response)
	}
	if _, _, valid := tool.Bot_key_verify(db, key); !valid {
		t.Fatalf("key should be valid before the account is removed")
	}

	if _, err := db.Exec("delete from user_set where id = 'bot_owner'"); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	if _, _, valid := tool.Bot_key_verify(db, key); valid {
		t.Fatalf("key of a removed account is still valid")
	}
	status, _ := Bot_key_request(t, router, http.MethodGet, "/api/echo", map[string]string{
		"Authorization": "Bearer " + key,
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("removed account key status = %d, want 401", status)
	}
}

// Test_bot_key_label checks label cleanup and that a key needs an existing user.
func Test_bot_key_label(t *testing.T) {
	db := Setup_bot_key_db(t)
	defer tool.DB_close(db)

	if _, response := tool.Bot_key_make(db, "no_such_user", "x", false); response != "not exist" {
		t.Fatalf("make for a missing user = %q, want not exist", response)
	}

	key, response := tool.Bot_key_make(db, "bot_owner", "  ci\nlabel\t "+strings.Repeat("a", 80), false)
	if response != "ok" {
		t.Fatalf("make response = %q", response)
	}
	_, _, valid := tool.Bot_key_parse(key)
	if !valid {
		t.Fatalf("key not parseable")
	}

	list := tool.Get_bot_key_list(db, "bot_owner")
	if len(list) != 1 {
		t.Fatalf("keys = %d", len(list))
	}
	label := list[0].Label
	if len([]rune(label)) > 64 {
		t.Fatalf("label not truncated: %d", len([]rune(label)))
	}
	if strings.ContainsAny(label, "\n\r\t") {
		t.Fatalf("label keeps control characters: %q", label)
	}
}
