package test

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"opennamu/route/tool"
)

type ext_host_check_round_trip struct {
	target      *url.URL
	transport   http.RoundTripper
	fail_scheme string
}

func (round_trip *ext_host_check_round_trip) RoundTrip(request *http.Request) (*http.Response, error) {
	if round_trip.fail_scheme != "" && request.URL.Scheme == round_trip.fail_scheme {
		return nil, errors.New("scheme disabled for test")
	}
	clone := request.Clone(request.Context())
	clone.URL.Scheme = round_trip.target.Scheme
	clone.URL.Host = round_trip.target.Host
	return round_trip.transport.RoundTrip(clone)
}

func ext_host_check_test_client(t *testing.T, server *httptest.Server) *http.Client {
	t.Helper()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse test server url: %v", err)
	}
	return &http.Client{
		Transport: &ext_host_check_round_trip{target: target, transport: &http.Transport{Proxy: nil}},
		Timeout:   5 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func ext_host_check_seed_host(t *testing.T, db *sql.DB, host string, doc_name string) {
	t.Helper()
	if _, err := db.Exec("insert into data (title, data, type) values (?, 'content', '')", doc_name); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	if _, err := db.Exec("insert into back (title, link, type, data) values (?, ?, 'external', '')", host, doc_name); err != nil {
		t.Fatalf("seed external backlink: %v", err)
	}
}

func ext_host_check_force_due(t *testing.T, db *sql.DB, host string) {
	t.Helper()
	if _, err := db.Exec("update external_host_check set last_checked = '2000-01-01 00:00:00' where host = ?", host); err != nil {
		t.Fatalf("force host due: %v", err)
	}
}

func Test_Ext_host_check_probe_treats_http_response_as_alive(t *testing.T) {
	for _, status := range []int{200, 404, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				writer.WriteHeader(status)
			}))
			defer server.Close()

			result := tool.Ext_host_check_probe(context.Background(), ext_host_check_test_client(t, server), "https://example.test/")
			if !result.Alive {
				t.Fatalf("probe result = %+v, want alive", result)
			}
			if result.Code != strconv.Itoa(status) {
				t.Fatalf("probe code = %q, want %d", result.Code, status)
			}
		})
	}
}

func Test_Ext_host_check_probe_falls_back_to_get_on_head_405(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodHead {
			writer.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	result := tool.Ext_host_check_probe(context.Background(), ext_host_check_test_client(t, server), "https://example.test/")
	if !result.Alive || result.Code != "200" {
		t.Fatalf("probe result = %+v, want alive 200 after GET fallback", result)
	}
}

func Test_Ext_host_check_probe_does_not_follow_redirect(t *testing.T) {
	var redirected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/redirected" {
			redirected.Add(1)
			writer.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(writer, request, "/redirected", http.StatusFound)
	}))
	defer server.Close()

	result := tool.Ext_host_check_probe(context.Background(), ext_host_check_test_client(t, server), "https://example.test/")
	if !result.Alive || result.Code != "302" {
		t.Fatalf("probe result = %+v, want alive 302", result)
	}
	if redirected.Load() != 0 {
		t.Fatal("probe followed a redirect")
	}
}

func Test_Ext_host_check_probe_reports_timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(200 * time.Millisecond)
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := ext_host_check_test_client(t, server)
	client.Timeout = 50 * time.Millisecond

	result := tool.Ext_host_check_probe(context.Background(), client, "https://example.test/")
	if result.Alive {
		t.Fatalf("probe result = %+v, want failure", result)
	}
	if result.Code != "timeout" {
		t.Fatalf("probe code = %q, want timeout", result.Code)
	}
}

func Test_Ext_host_check_one_falls_back_to_http(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse test server url: %v", err)
	}
	client := &http.Client{
		Transport: &ext_host_check_round_trip{
			target:      target,
			transport:   &http.Transport{Proxy: nil},
			fail_scheme: "https",
		},
		Timeout: 5 * time.Second,
	}

	result := tool.Ext_host_check_one(context.Background(), client, "example.test")
	if !result.Alive || result.Code != "200" {
		t.Fatalf("probe result = %+v, want alive 200 via http fallback", result)
	}
}

func Test_Ext_host_check_public_addr(t *testing.T) {
	test_cases := []struct {
		address string
		want    bool
	}{
		{"8.8.8.8", true},
		{"1.1.1.1", true},
		{"2606:4700:4700::1111", true},
		{"127.0.0.1", false},
		{"10.1.2.3", false},
		{"172.16.0.1", false},
		{"192.168.0.1", false},
		{"169.254.1.1", false},
		{"100.64.0.1", false},
		{"198.18.0.1", false},
		{"0.0.0.0", false},
		{"::1", false},
		{"fe80::1", false},
		{"fc00::1", false},
		{"::ffff:127.0.0.1", false},
	}
	for _, test_case := range test_cases {
		address, err := netip.ParseAddr(test_case.address)
		if err != nil {
			t.Fatalf("parse address %q: %v", test_case.address, err)
		}
		if got := tool.Ext_host_check_public_addr(address); got != test_case.want {
			t.Errorf("Ext_host_check_public_addr(%s) = %v, want %v", test_case.address, got, test_case.want)
		}
	}
}

func Test_Ext_host_check_valid_host(t *testing.T) {
	test_cases := []struct {
		host string
		want bool
	}{
		{"example.com", true},
		{"sub.example.com", true},
		{"xn--9t4b11yi5a.example", true},
		{"example", false},
		{"example.com:8080", false},
		{"https://example.com", false},
		{"example.com/path", false},
		{"user@example.com", false},
		{"example..com", false},
		{".example.com", false},
		{"example.com.", false},
		{"-example.com", false},
		{"example-.com", false},
		{"exa_mple.com", false},
		{"", false},
	}
	for _, test_case := range test_cases {
		if got := tool.Ext_host_check_valid_host(test_case.host); got != test_case.want {
			t.Errorf("Ext_host_check_valid_host(%q) = %v, want %v", test_case.host, got, test_case.want)
		}
	}
}

func Test_Ext_host_check_client_blocks_loopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := tool.Ext_host_check_client()
	response, err := client.Get(server.URL)
	if err == nil {
		response.Body.Close()
		t.Fatal("loopback request unexpectedly succeeded")
	}
	if !tool.Ext_host_check_is_blocked(err) {
		t.Fatalf("error = %v, want blocked error", err)
	}
}

func Test_Ext_host_check_next_status(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)

	status, fail_since := tool.Ext_host_check_next_status("", "alive", now, 7)
	if status != "alive" || fail_since != "" {
		t.Fatalf("alive status = (%q, %q), want (alive, empty)", status, fail_since)
	}

	status, fail_since = tool.Ext_host_check_next_status("2026-11-20 12:00:00", "alive", now, 7)
	if status != "alive" || fail_since != "" {
		t.Fatalf("alive reset status = (%q, %q), want (alive, empty)", status, fail_since)
	}

	status, fail_since = tool.Ext_host_check_next_status("", "fail", now, 7)
	if status != "fail" || fail_since != "2026-11-30 12:00:00" {
		t.Fatalf("first failure status = (%q, %q), want fail with now", status, fail_since)
	}

	status, fail_since = tool.Ext_host_check_next_status("2026-11-24 12:00:00", "fail", now, 7)
	if status != "fail" || fail_since != "2026-11-24 12:00:00" {
		t.Fatalf("six-day failure status = (%q, %q), want fail with original fail_since", status, fail_since)
	}

	status, fail_since = tool.Ext_host_check_next_status("2026-11-23 12:00:00", "fail", now, 7)
	if status != "dead" || fail_since != "2026-11-23 12:00:00" {
		t.Fatalf("7 days exactly status = (%q, %q), want dead at the boundary", status, fail_since)
	}

	status, fail_since = tool.Ext_host_check_next_status("2026-11-22 12:00:00", "fail", now, 7)
	if status != "dead" || fail_since != "2026-11-22 12:00:00" {
		t.Fatalf("eight-day failure status = (%q, %q), want dead with original fail_since", status, fail_since)
	}

	status, fail_since = tool.Ext_host_check_next_status("2026-11-20 12:00:00", "blocked", now, 7)
	if status != "blocked" || fail_since != "" {
		t.Fatalf("blocked status = (%q, %q), want (blocked, empty)", status, fail_since)
	}
}

func Test_Ext_host_check_batch_saves_alive_and_dead(t *testing.T) {
	db := audit_setup(t, "sqlite")
	audit_seed_auth(db, t)

	ext_host_check_seed_host(t, db, "example.test", "AliveDoc")

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	checked, err := tool.Ext_host_check_batch(db, ext_host_check_test_client(t, server))
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if checked != 1 {
		t.Fatalf("checked = %d, want 1", checked)
	}

	status := ""
	last_checked := ""
	if !tool.QueryRow_DB(db, "select status, last_checked from external_host_check where host = ?", []any{&status, &last_checked}, "example.test") {
		t.Fatal("check row was not saved")
	}
	if status != "alive" || last_checked == "" {
		t.Fatalf("row = (%q, %q), want alive with last_checked", status, last_checked)
	}

	// A host that keeps failing is promoted to dead only after the threshold.
	ext_host_check_seed_host(t, db, "dead.test", "DeadDoc")
	fail_since := time.Now().AddDate(0, 0, -8).Format("2006-01-02 15:04:05")
	if _, err := db.Exec(
		"insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, 'fail', ?, '2000-01-01 00:00:00', 'connect')",
		"dead.test",
		fail_since,
	); err != nil {
		t.Fatalf("seed failing host: %v", err)
	}

	failing_client := &http.Client{
		Transport: round_trip_func(func(request *http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
		}),
		Timeout: 2 * time.Second,
	}
	checked, err = tool.Ext_host_check_batch(db, failing_client)
	if err != nil {
		t.Fatalf("failing batch: %v", err)
	}
	if checked != 1 {
		t.Fatalf("checked = %d, want 1", checked)
	}
	if !tool.QueryRow_DB(db, "select status from external_host_check where host = ?", []any{&status}, "dead.test") {
		t.Fatal("failing host row missing")
	}
	if status != "dead" {
		t.Fatalf("failing host status = %q, want dead", status)
	}
}

type round_trip_func func(*http.Request) (*http.Response, error)

func (function round_trip_func) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

func Test_Ext_host_check_cleanup_removes_stale_hosts(t *testing.T) {
	db := audit_setup(t, "sqlite")
	audit_seed_auth(db, t)

	ext_host_check_seed_host(t, db, "alive.test", "Doc")
	for _, host := range []string{"alive.test", "gone.test"} {
		if _, err := db.Exec(
			"insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, 'alive', '', '', '200')",
			host,
		); err != nil {
			t.Fatalf("seed check row: %v", err)
		}
	}

	removed, err := tool.Ext_host_check_cleanup(db)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}

	var count int
	if err := db.QueryRow("select count(*) from external_host_check where host = ?", "alive.test").Scan(&count); err != nil {
		t.Fatalf("count alive host: %v", err)
	}
	if count != 1 {
		t.Fatal("cleanup removed a host that is still referenced")
	}
	if err := db.QueryRow("select count(*) from external_host_check where host = ?", "gone.test").Scan(&count); err != nil {
		t.Fatalf("count stale host: %v", err)
	}
	if count != 0 {
		t.Fatal("cleanup left a stale host row")
	}
}
