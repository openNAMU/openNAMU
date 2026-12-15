package test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	_ "modernc.org/sqlite"
)

type fakeSession struct {
	id   string
	data map[string]interface{}
}

func (f *fakeSession) ID() string { return "" }
func (f *fakeSession) Get(key interface{}) interface{} {
	k, ok := key.(string)
	if !ok {
		return nil
	}
	if f.data != nil {
		if v, p := f.data[k]; p {
			return v
		}
	}
	if k == "id" {
		return f.id
	}
	return nil
}
func (f *fakeSession) Set(key interface{}, val interface{}) {
	k, ok := key.(string)
	if !ok {
		return
	}
	if f.data == nil {
		f.data = map[string]interface{}{}
	}
	f.data[k] = val
}
func (f *fakeSession) Delete(key interface{})                 {}
func (f *fakeSession) Clear()                                 { f.data = nil }
func (f *fakeSession) AddFlash(v interface{}, vars ...string) {}
func (f *fakeSession) Flashes(vars ...string) []interface{}   { return nil }
func (f *fakeSession) Options(o sessions.Options)             {}
func (f *fakeSession) Save() error                            { return nil }

func Ip_context(remote string, headers map[string]string, authID string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = &http.Request{
		Method:     "GET",
		URL:        &url.URL{Path: "/"},
		RemoteAddr: remote,
		Header:     Header_from_map(headers),
	}

	c.Set(sessions.DefaultKey, &fakeSession{id: authID})
	return c
}

func Header_from_map(m map[string]string) http.Header {
	h := http.Header{}
	for k, v := range m {
		h.Add(k, v)
	}
	return h
}

func New_ip_db(t *testing.T) *sql.DB {
	t.Helper()
	db := New_test_db(t, filepath.Join(t.TempDir(), "ipsecurity.db"))

	if _, err := db.Exec(`create table if not exists html_filter (kind, plus, plus_t, coverage)`); err != nil {
		t.Fatalf("create html_filter: %v", err)
	}
	return db
}

func Load_setting(t *testing.T, db *sql.DB, name, value string) {
	t.Helper()
	if _, err := db.Exec(`delete from other where name = ?`, name); err != nil {
		t.Fatalf("delete other %s: %v", name, err)
	}
	if _, err := db.Exec(`insert into other (name,data,coverage) values (?,?,?)`, name, value, ""); err != nil {
		t.Fatalf("insert other %s: %v", name, err)
	}
}

func Seed_groups(t *testing.T, db *sql.DB, groups ...string) {
	t.Helper()
	for _, g := range []string{"owner", "admin", "user", "ip", "ban", "ban_without_site", "ban_without_login"} {
		if _, err := db.Exec(`delete from alist where name = ?`, g); err != nil {
			t.Fatalf("delete alist %s: %v", g, err)
		}
	}
	if _, err := db.Exec(`insert into alist (name,acl) values ('ban_without_site','nothing')`); err != nil {
		t.Fatalf("insert alist ban_without_site: %v", err)
	}
	for _, g := range []string{"owner", "admin", "user", "ip", "ban", "ban_without_login"} {
		if _, err := db.Exec(`insert into alist (name,acl) values (?,?)`, g, g); err != nil {
			t.Fatalf("insert alist %s: %v", g, err)
		}
	}
	for _, g := range groups {
		if _, err := db.Exec(`delete from alist where name = ?`, g); err != nil {
			t.Fatalf("delete alist %s: %v", g, err)
		}
		if _, err := db.Exec(`insert into alist (name,acl) values (?,?)`, g, g); err != nil {
			t.Fatalf("insert alist %s: %v", g, err)
		}
	}
}

func Grant(t *testing.T, db *sql.DB, id, group string) {
	t.Helper()
	if _, err := db.Exec(`delete from user_set where id = ? and name = 'acl'`, id); err != nil {
		t.Fatalf("delete user_set %s: %v", id, err)
	}
	if _, err := db.Exec(`insert into user_set (name,id,data) values ('acl',?,?)`, id, group); err != nil {
		t.Fatalf("insert user_set %s: %v", id, err)
	}
}

const (
	forgedIP = "198.51.100.10"
	actualIP = "203.0.113.20"
	peerIPv6 = "2001:db8:85a3::8a2e:370:7334"
	trustV6  = "2001:db8:85a3:0:0:0:0:0/48"
)

func Resolve_ip(t *testing.T, db *sql.DB, mode, trusted string, remote string, headers map[string]string, authID string) string {
	t.Helper()
	tool.Get_ip_select(db)
	tool.Get_trusted_proxies(db)
	return tool.Get_IP(Ip_context(remote, headers, authID))
}

func Test_TRP_01_default_untrusted_header_ignored(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "default", "", actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("default untrusted: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_02_untrusted_cf_header_ignored(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "default", "", actualIP, map[string]string{"CF-Connecting-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("default cf untrusted: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_03_remote_addr_ignores_headers(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "REMOTE_ADDR")
	Load_setting(t, db, "trusted_proxies", actualIP)
	ip := Resolve_ip(t, db, "REMOTE_ADDR", actualIP, actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("REMOTE_ADDR: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_04_default_no_header(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "default", "", actualIP, nil, "")
	if ip != actualIP {
		t.Fatalf("default no header: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_05_real_ip_trusted_honored(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "HTTP_X_REAL_IP")
	Load_setting(t, db, "trusted_proxies", actualIP)
	ip := Resolve_ip(t, db, "HTTP_X_REAL_IP", actualIP, actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != forgedIP {
		t.Fatalf("X-Real-IP trusted: got %q, want %q", ip, forgedIP)
	}
}

func Test_TRP_06_real_ip_trusted_no_header(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "HTTP_X_REAL_IP")
	Load_setting(t, db, "trusted_proxies", actualIP)
	ip := Resolve_ip(t, db, "HTTP_X_REAL_IP", actualIP, actualIP, nil, "")
	if ip != actualIP {
		t.Fatalf("X-Real-IP trusted no header: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_07_real_ip_untrusted(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "HTTP_X_REAL_IP")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "HTTP_X_REAL_IP", "", actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("X-Real-IP untrusted: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_08_cf_trusted_honored(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "HTTP_CF_CONNECTING_IP")
	Load_setting(t, db, "trusted_proxies", actualIP)
	ip := Resolve_ip(t, db, "HTTP_CF_CONNECTING_IP", actualIP, actualIP, map[string]string{"CF-Connecting-IP": forgedIP}, "")
	if ip != forgedIP {
		t.Fatalf("CF-Connecting-IP trusted: got %q, want %q", ip, forgedIP)
	}
}

func Test_TRP_09_cf_untrusted(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "HTTP_CF_CONNECTING_IP")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "HTTP_CF_CONNECTING_IP", "", actualIP, map[string]string{"CF-Connecting-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("CF-Connecting-IP untrusted: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_10_default_trusted_honored(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", actualIP)
	ip := Resolve_ip(t, db, "default", actualIP, actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != forgedIP {
		t.Fatalf("default trusted: got %q, want %q", ip, forgedIP)
	}
}

func Test_TRP_11_default_trusted_no_header(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", actualIP)
	ip := Resolve_ip(t, db, "default", actualIP, actualIP, nil, "")
	if ip != actualIP {
		t.Fatalf("default trusted no header: got %q, want %q", ip, actualIP)
	}
}

func Test_TRP_12_comma_separated(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", actualIP+",203.0.113.21")
	ip := Resolve_ip(t, db, "default", actualIP+",203.0.113.21", actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != forgedIP {
		t.Fatalf("comma trusted: got %q, want %q", ip, forgedIP)
	}
	ip = Resolve_ip(t, db, "default", actualIP+",203.0.113.21", "203.0.113.99", map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != "203.0.113.99" {
		t.Fatalf("comma untrusted: got %q, want %q", ip, "203.0.113.99")
	}
}

func Test_TRP_13_invalid_remote_addr_fail_closed(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "default", "", "not-an-ip", nil, "")
	if ip != "invalid_remote_address" {
		t.Fatalf("invalid remote addr: got %q, want invalid_remote_address", ip)
	}
}

func Test_TRP_14_ipv4_cidr_trust(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "203.0.113.0/24")
	ip := Resolve_ip(t, db, "default", "203.0.113.0/24", "203.0.113.20", map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != forgedIP {
		t.Fatalf("ipv4 cidr trusted: got %q, want %q", ip, forgedIP)
	}
	ip = Resolve_ip(t, db, "default", "203.0.113.0/24", "203.0.114.5", map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != "203.0.114.5" {
		t.Fatalf("ipv4 cidr untrusted: got %q, want %q", ip, "203.0.114.5")
	}
}

func Test_TRP_15_ipv6_cidr_trust(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", trustV6)
	ip := Resolve_ip(t, db, "default", trustV6, peerIPv6, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != forgedIP {
		t.Fatalf("ipv6 cidr trusted: got %q, want %q", ip, forgedIP)
	}
}

func Test_TRP_16_ipv4_mapped_v6_vs_v4_prefix(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "203.0.113.0/24")
	mapped := "::ffff:203.0.113.20"
	ip := Resolve_ip(t, db, "default", "203.0.113.0/24", mapped, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != forgedIP {
		t.Fatalf("v4-mapped v6 vs v4 prefix: got %q, want %q", ip, forgedIP)
	}
}

func Test_TRP_17_empty_trusted(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "default", "", actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("empty trusted: got %q, want %q (caught)", ip, actualIP)
	}
}

func Test_TRP_18_reject_catch_all_0_0_0_0(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "0.0.0.0/0")
	ip := Resolve_ip(t, db, "default", "0.0.0.0/0", actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("catch-all 0.0.0.0/0: got %q, want %q (caught)", ip, actualIP)
	}
}

func Test_TRP_19_reject_catch_all_double_colon(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "::/0")
	ip := Resolve_ip(t, db, "default", "::/0", actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("catch-all ::/0: got %q, want %q (caught)", ip, actualIP)
	}
}

func Test_TRP_20_reject_mixed_values(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", actualIP+",not-an-ip")
	ip := Resolve_ip(t, db, "default", actualIP+",not-an-ip", actualIP, map[string]string{"X-Real-IP": forgedIP}, "")
	if ip != actualIP {
		t.Fatalf("mixed valid+invalid: got %q, want %q (caught)", ip, actualIP)
	}
	if err := tool.Validate_trusted_proxies("203.0.113.0/24,not-an-ip"); err == nil {
		t.Fatalf("Validate_trusted_proxies accepted mixed value")
	}
}

func Test_TRP_21_authenticated_session_bypasses(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	ip := Resolve_ip(t, db, "default", "", actualIP, map[string]string{"X-Real-IP": forgedIP}, "alice")
	if ip != "alice" {
		t.Fatalf("authenticated: got %q, want alice", ip)
	}
}

func Test_TRP_22_ban_identity_decision(t *testing.T) {
	db := New_ip_db(t)
	Seed_groups(t, db)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	Grant(t, db, actualIP, "ban_without_site")
	tool.Get_ip_select(db)
	tool.Get_trusted_proxies(db)
	ip := tool.Get_IP(Ip_context(actualIP, map[string]string{"X-Real-IP": forgedIP}, ""))
	if ip != actualIP {
		t.Fatalf("ban: resolved identity got %q, want %q", ip, actualIP)
	}
	if tool.Check_permission(db, "site_view", ip) {
		t.Fatalf("banned actual peer must be denied")
	}
	if !tool.Check_permission(db, "site_view", forgedIP) {
		t.Fatalf("forged unbanned IP should be allowed")
	}
}

func Test_TRP_23_permission_identity_decision(t *testing.T) {
	db := New_ip_db(t)
	Seed_groups(t, db)
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	Grant(t, db, forgedIP, "admin")
	tool.Get_ip_select(db)
	tool.Get_trusted_proxies(db)
	ip := tool.Get_IP(Ip_context(actualIP, map[string]string{"X-Real-IP": forgedIP}, ""))
	if ip != actualIP {
		t.Fatalf("permission: resolved identity got %q, want %q", ip, actualIP)
	}
	if tool.Check_permission(db, "admin", ip) {
		t.Fatalf("actual peer must not inherit forged admin")
	}
	if !tool.Check_permission(db, "admin", forgedIP) {
		t.Fatalf("forged admin IP should be allowed")
	}
}

func Test_TRP_24_document_acl_identity_decision(t *testing.T) {
	doc := "secret_doc"
	db := New_ip_db(t)
	Seed_groups(t, db, "restricted_group")

	if _, err := db.Exec(`delete from alist where name = 'restricted_group'`); err != nil {
		t.Fatalf("delete restricted_group: %v", err)
	}
	if _, err := db.Exec(`insert into alist (name,acl) values ('restricted_group','ip')`); err != nil {
		t.Fatalf("insert restricted_group: %v", err)
	}
	Load_setting(t, db, "load_ip_select", "default")
	Load_setting(t, db, "trusted_proxies", "")
	if _, err := db.Exec(`delete from acl`); err != nil {
		t.Fatalf("delete acl: %v", err)
	}
	if _, err := db.Exec(`insert into acl (title,data,type) values (?,?,?)`, doc, "restricted_group", "view"); err != nil {
		t.Fatalf("insert acl doc: %v", err)
	}
	Grant(t, db, forgedIP, "restricted_group")
	tool.Get_ip_select(db)
	tool.Get_trusted_proxies(db)
	ip := tool.Get_IP(Ip_context(actualIP, map[string]string{"X-Real-IP": forgedIP}, ""))
	if ip != actualIP {
		t.Fatalf("doc acl: resolved identity got %q, want %q", ip, actualIP)
	}
	if tool.Check_acl(db, doc, "", "render", ip) {
		t.Fatalf("actual peer must be denied doc ACL")
	}
	if !tool.Check_acl(db, doc, "", "render", forgedIP) {
		t.Fatalf("forged IP in group should be allowed")
	}
}

func Route_db(t *testing.T) (dir string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	os.Setenv("NAMU_DB", dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")
	tool.DB_init()
	return
}

func First_setting(db *sql.DB, name string) string {
	var v string
	row := db.QueryRow(`select data from other where name = ?`, name)
	if row.Scan(&v) == nil {
		return v
	}
	return ""
}

func Test_TRP_25_settings_api_validation(t *testing.T) {
	_ = Route_db(t)
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if _, err := db.Exec(`insert into alist (name,acl) values ('owner','owner')`); err != nil {
		t.Fatalf("insert owner: %v", err)
	}
	if _, err := db.Exec(`insert into user_set (name,id,data) values ('acl','admin-9','owner')`); err != nil {
		t.Fatalf("grant owner: %v", err)
	}

	cfg := tool.Config{IP: "admin-9"}

	if r := route.Api_setting_main_post(cfg, map[string]string{"trusted_proxies": "203.0.113.0/24"}); r != nil {
		t.Fatalf("valid trusted_proxies rejected: %v", r)
	}
	if got := First_setting(db, "trusted_proxies"); got != "203.0.113.0/24" {
		t.Fatalf("valid value not persisted: %q", got)
	}

	if r := route.Api_setting_main_post(cfg, map[string]string{"trusted_proxies": "0.0.0.0/0"}); r == nil || r.Status != tool.Api_status_error {
		t.Fatalf("catch-all accepted: %v", r)
	}
	if got := First_setting(db, "trusted_proxies"); got != "203.0.113.0/24" {
		t.Fatalf("previous value not preserved after catch-all: %q", got)
	}

	if r := route.Api_setting_main_post(cfg, map[string]string{"trusted_proxies": "not-an-ip"}); r == nil || r.Status != tool.Api_status_error {
		t.Fatalf("malformed accepted: %v", r)
	}
	if got := First_setting(db, "trusted_proxies"); got != "203.0.113.0/24" {
		t.Fatalf("previous value not preserved after malformed: %q", got)
	}
}

func Test_TRP_Is_https_trusted_proxy(t *testing.T) {
	db := New_ip_db(t)
	Seed_groups(t, db)
	Load_setting(t, db, "trusted_proxies", actualIP)
	tool.Get_trusted_proxies(db)

	c := Ip_context(actualIP+":443", map[string]string{"X-Forwarded-Proto": "https"}, "")
	if !tool.Is_https(c) {
		t.Fatalf("trusted peer + https header: expected true")
	}

	Load_setting(t, db, "trusted_proxies", "10.0.0.1")
	tool.Get_trusted_proxies(db)
	c2 := Ip_context(actualIP+":443", map[string]string{"X-Forwarded-Proto": "https"}, "")
	if tool.Is_https(c2) {
		t.Fatalf("untrusted peer + https header: expected false")
	}

	Load_setting(t, db, "trusted_proxies", actualIP)
	tool.Get_trusted_proxies(db)
	c3 := Ip_context(actualIP+":8080", nil, "")
	if tool.Is_https(c3) {
		t.Fatalf("trusted peer without https header: expected false")
	}
}

func Test_TRP_validate_trusted_proxies(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"empty", "", true},
		{"single v4", "203.0.113.20", true},
		{"v4 prefix", "203.0.113.0/24", true},
		{"v6", "2001:db8::1", true},
		{"v6 prefix", trustV6, true},
		{"comma list", actualIP + ",203.0.113.21", true},
		{"catch-all v4", "0.0.0.0/0", false},
		{"catch-all v6", "::/0", false},
		{"malformed", "not-an-ip", false},
		{"mixed", "203.0.113.0/24,not-an-ip", false},
	}
	for _, tc := range cases {
		err := tool.Validate_trusted_proxies(tc.raw)
		if (err == nil) != tc.want {
			t.Fatalf("Validate_trusted_proxies(%s): valid=%v want valid=%v", tc.name, err == nil, tc.want)
		}
	}
}

func Test_TRP_trusted_prefix_count(t *testing.T) {
	db := New_ip_db(t)
	Load_setting(t, db, "trusted_proxies", "")
	tool.Get_trusted_proxies(db)
	if n := tool.Trusted_prefix_count(); n != 0 {
		t.Fatalf("empty: count=%d want 0", n)
	}
	Load_setting(t, db, "trusted_proxies", actualIP+",203.0.113.21")
	tool.Get_trusted_proxies(db)
	if n := tool.Trusted_prefix_count(); n != 2 {
		t.Fatalf("two prefixes: count=%d want 2", n)
	}
	Load_setting(t, db, "trusted_proxies", "0.0.0.0/0")
	tool.Get_trusted_proxies(db)
	if n := tool.Trusted_prefix_count(); n != 0 {
		t.Fatalf("catch-all: count=%d want 0", n)
	}
}

func Test_TRP_netip_parse_contract(t *testing.T) {

	a, err := netip.ParseAddr("::ffff:203.0.113.20")
	if err != nil || !a.Is4In6() {
		t.Fatalf("ParseAddr(::ffff:203.0.113.20): err=%v is4in6=%v", err, a.Is4In6())
	}
	px, perr := netip.ParsePrefix("203.0.113.0/24")
	if perr != nil {
		t.Fatalf("ParsePrefix: %v", perr)
	}
	if !px.Contains(a.Unmap()) {
		t.Fatalf("v4 prefix must contain 203.0.113.20 after Unmap")
	}

	if ca, cerr := netip.ParsePrefix("0.0.0.0/0"); cerr != nil || ca.Bits() != 0 {
		t.Fatalf("catch-all v4: err=%v bits=%d", cerr, ca.Bits())
	}
	if ca6, cerr := netip.ParsePrefix("::/0"); cerr != nil || ca6.Bits() != 0 {
		t.Fatalf("catch-all v6: err=%v bits=%d", cerr, ca6.Bits())
	}

	if _, err := netip.ParseAddr("203.0.113.20:80"); err == nil {
		t.Fatalf("ParseAddr should reject 203.0.113.20:80")
	}
}

func Check_invalid_peer_db(t *testing.T) *sql.DB {
	t.Helper()
	db := New_ip_db(t)
	Seed_groups(t, db)

	if _, err := db.Exec(`insert into data (title,data,type) values (?,?,?)`,
		"sentinel_doc", "", "normal"); err != nil {
		t.Fatalf("insert document: %v", err)
	}

	Grant(t, db, "alice", "user")
	Grant(t, db, "bob", "admin")
	Grant(t, db, "carol", "owner")

	Grant(t, db, "198.51.100.50", "ban")

	Load_setting(t, db, "load_ip_select", "REMOTE_ADDR")
	Load_setting(t, db, "trusted_proxies", "")
	tool.Get_ip_select(db)
	tool.Get_trusted_proxies(db)
	return db
}

func Test_TRP_26_malformed_remote_addr_denied_by_site_view_middleware(t *testing.T) {
	db := Check_invalid_peer_db(t)
	c := Ip_context("garbage:8080", nil, "")

	user_id := tool.Get_IP(c)
	if user_id != tool.Invalid_remote_address {
		t.Fatalf("invalid peer resolved to %q; want sentinel", user_id)
	}
	if tool.Get_auth_info(db, user_id)["site_view"] {
		t.Fatalf("the site_view_middleware must deny the invalid peer (got site_view=true)")
	}
}

func Test_TRP_27_invalid_identity_has_no_effective_user_permissions(t *testing.T) {
	db := Check_invalid_peer_db(t)
	info := tool.Get_auth_info(db, tool.Invalid_remote_address)
	for _, perm := range []string{"site_view", "view", "edit", "bbs_use", "bbs_edit",
		"bbs_comment", "document_edit", "document_delete", "image_edit", "admin",
		"owner"} {
		if info[perm] {
			t.Fatalf("invalid identity must not grant %q, got %v", perm, info[perm])
		}
	}

	for _, perm := range []string{"site_view", "view", "edit"} {
		if tool.Check_permission(db, perm, tool.Invalid_remote_address) {
			t.Fatalf("Check_permission(%q, sentinel) must be false, got true", perm)
		}
	}

	if info["site_view"] {
		t.Fatalf("site_view must be false for the sentinel")
	}
}

func Test_TRP_28_invalid_identity_denied_from_document_and_protected_api(t *testing.T) {
	db := Check_invalid_peer_db(t)
	sentinel := tool.Invalid_remote_address
	if tool.Check_acl(db, "sentinel_doc", "", "render", sentinel) {
		t.Fatalf("invalid identity must not view a document (Check_acl render=true)")
	}
	if tool.Check_acl(db, "sentinel_doc", "", "document_edit", sentinel) {
		t.Fatalf("invalid identity must not edit a document (Check_acl document_edit=true)")
	}

	if tool.Check_permission(db, "site_view", "198.51.100.50") {
		t.Fatalf("banned IP 198.51.100.50 must not have site_view")
	}
}

func Test_TRP_29_valid_anonymous_ipv4_ipv6_unchanged(t *testing.T) {
	db := Check_invalid_peer_db(t)

	c4 := Ip_context("203.0.113.20:8080", nil, "")
	id4 := tool.Get_IP(c4)
	if id4 != "203.0.113.20" {
		t.Fatalf("valid IPv4 Get_IP: got %q, want 203.0.113.20", id4)
	}
	info4 := tool.Get_auth_info(db, id4)
	if !info4["site_view"] || !info4["view"] || !info4["bbs_use"] {
		t.Fatalf("valid IPv4 must keep ip-level perms (site_view=%v view=%v bbs_use=%v)",
			info4["site_view"], info4["view"], info4["bbs_use"])
	}

	c6 := Ip_context("2001:db8:85a3::8a2e:370:7334", nil, "")
	id6 := tool.Get_IP(c6)
	if id6 != "2001:db8:85a3::8a2e:370:7334" {
		t.Fatalf("valid IPv6 Get_IP: got %q, want 2001:db8:85a3::8a2e:370:7334", id6)
	}
	info6 := tool.Get_auth_info(db, id6)
	if !info6["site_view"] || !info6["view"] || !info6["bbs_use"] {
		t.Fatalf("valid IPv6 must keep ip-level perms (site_view=%v view=%v bbs_use=%v)",
			info6["site_view"], info6["view"], info6["bbs_use"])
	}
}

func Test_TRP_30_valid_authenticated_session_unchanged(t *testing.T) {
	db := Check_invalid_peer_db(t)
	c := Ip_context("203.0.113.20:8080", nil, "alice")
	id := tool.Get_IP(c)
	if id != "alice" {
		t.Fatalf("authenticated Get_IP: got %q, want alice", id)
	}
	info := tool.Get_auth_info(db, id)
	if !info["site_view"] || !info["edit"] {
		t.Fatalf("authenticated user must keep site_view+edit (site_view=%v edit=%v)",
			info["site_view"], info["edit"])
	}
}

func Test_TRP_31_trusted_proxy_header_handling_unaffected(t *testing.T) {
	db := Check_invalid_peer_db(t)
	Load_setting(t, db, "load_ip_select", "X-Real-IP")
	Load_setting(t, db, "trusted_proxies", "203.0.113.0/24")
	tool.Get_ip_select(db)
	tool.Get_trusted_proxies(db)

	c := Ip_context("203.0.113.20:8080", map[string]string{"X-Real-IP": "198.51.100.10"}, "")
	id := tool.Get_IP(c)
	if id != "198.51.100.10" {
		t.Fatalf("trusted peer must honor the header, got %q", id)
	}

	c2 := Ip_context("garbage:8080", nil, "")
	id2 := tool.Get_IP(c2)
	if id2 != tool.Invalid_remote_address {
		t.Fatalf("malformed peer must still fail closed, got %q", id2)
	}
}

func Test_TRP_32_untrusted_forwarding_headers_remain_ignored(t *testing.T) {
	db := Check_invalid_peer_db(t)
	Load_setting(t, db, "load_ip_select", "X-Real-IP")
	Load_setting(t, db, "trusted_proxies", "")
	tool.Get_ip_select(db)
	tool.Get_trusted_proxies(db)

	c := Ip_context("203.0.113.20:8080", map[string]string{"X-Real-IP": "198.51.100.10"}, "")
	id := tool.Get_IP(c)
	if id != "203.0.113.20" {
		t.Fatalf("untrusted X-Real-IP must be ignored, got %q", id)
	}

	c2 := Ip_context("2001:db8:85a3::8a2e:370:7334",
		map[string]string{"CF-Connecting-IP": "198.51.100.10"}, "")
	id2 := tool.Get_IP(c2)
	if id2 != "2001:db8:85a3::8a2e:370:7334" {
		t.Fatalf("untrusted CF-Connecting-IP must be ignored, got %q", id2)
	}
}
