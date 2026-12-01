package tool

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	ext_host_check_batch_size     = 20
	ext_host_check_workers        = 4
	ext_host_check_timeout        = 10 * time.Second
	ext_host_check_batch_budget   = 60 * time.Second
	ext_host_check_active_pause   = time.Minute
	ext_host_check_idle_pause     = 5 * time.Minute
	ext_host_check_interval       = 24 * time.Hour
	ext_host_check_cleanup_limit  = 100
	ext_host_check_response_limit = 4 << 10
	ext_host_check_time_format    = "2006-01-02 15:04:05"
	ext_host_check_user_agent     = "openNAMU-link-checker"
)

// err_ext_host_check_blocked is returned by the dialer control when a host
// resolves to an address that must not be contacted (SSRF protection).
var err_ext_host_check_blocked = errors.New("external host check blocked a non-public address")

// ext_host_check_blocked_prefixes lists non-public ranges that must not be
// reachable from the link checker even though they are not covered by
// netip.Addr.IsPrivate.
var ext_host_check_blocked_prefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT shared address space
	netip.MustParsePrefix("192.0.0.0/24"),  // IETF protocol assignments
	netip.MustParsePrefix("198.18.0.0/15"), // benchmarking
}

type Ext_host_check_probe_result struct {
	Alive   bool
	Blocked bool
	Code    string
}

type ext_host_check_outcome struct {
	host   string
	result Ext_host_check_probe_result
}

// Ext_host_check_is_blocked reports whether err came from the SSRF dial guard.
func Ext_host_check_is_blocked(err error) bool {
	return errors.Is(err, err_ext_host_check_blocked)
}

// Ext_host_check_public_addr reports whether addr may be contacted by the link
// checker. Only globally routable unicast addresses are allowed.
func Ext_host_check_public_addr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	if addr.Is4In6() {
		addr = addr.Unmap()
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsUnspecified() ||
		addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
		return false
	}
	if !addr.IsGlobalUnicast() {
		return false
	}
	for _, prefix := range ext_host_check_blocked_prefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

// Ext_host_check_dial_control rejects connections whose resolved address is not
// public, so a document link cannot turn the checker into an internal network
// scanner (including DNS-rebinding style names).
func Ext_host_check_dial_control(_ string, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err_ext_host_check_blocked
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return err_ext_host_check_blocked
	}
	if !Ext_host_check_public_addr(addr) {
		return err_ext_host_check_blocked
	}
	return nil
}

// Ext_host_check_client builds the outbound client used by the checker.
// Redirects are not followed (the response itself proves the host is alive),
// proxies from the environment are ignored, and dial targets are validated by
// Ext_host_check_dial_control.
func Ext_host_check_client() *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   Ext_host_check_dial_control,
	}
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 64 << 10,
		MaxIdleConns:           8,
		MaxIdleConnsPerHost:    1,
		IdleConnTimeout:        30 * time.Second,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  8 * time.Second,
		ExpectContinueTimeout:  time.Second,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   ext_host_check_timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func Ext_host_check_error_code(err error) string {
	if Ext_host_check_is_blocked(err) {
		return "blocked"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "timeout"
	}
	var net_err net.Error
	if errors.As(err, &net_err) && net_err.Timeout() {
		return "timeout"
	}
	var dns_err *net.DNSError
	if errors.As(err, &dns_err) {
		return "dns"
	}
	var cert_err *tls.CertificateVerificationError
	if errors.As(err, &cert_err) {
		return "tls"
	}
	var unknown_authority x509.UnknownAuthorityError
	if errors.As(err, &unknown_authority) {
		return "tls"
	}
	var hostname_err x509.HostnameError
	if errors.As(err, &hostname_err) {
		return "tls"
	}
	var invalid_cert x509.CertificateInvalidError
	if errors.As(err, &invalid_cert) {
		return "tls"
	}
	return "connect"
}

// Ext_host_check_probe sends one HEAD request and treats any HTTP response as
// proof that the host is reachable. Servers that reject HEAD with 405/501 get a
// single GET fallback.
func Ext_host_check_probe(ctx context.Context, client *http.Client, base_url string) Ext_host_check_probe_result {
	result, retry := ext_host_check_probe_method(ctx, client, base_url, http.MethodHead)
	if !retry {
		return result
	}
	result, _ = ext_host_check_probe_method(ctx, client, base_url, http.MethodGet)
	return result
}

func ext_host_check_probe_method(ctx context.Context, client *http.Client, base_url string, method string) (Ext_host_check_probe_result, bool) {
	req, err := http.NewRequestWithContext(ctx, method, base_url, nil)
	if err != nil {
		return Ext_host_check_probe_result{Code: "request"}, false
	}
	req.Header.Set("User-Agent", ext_host_check_user_agent)
	if method == http.MethodGet {
		req.Header.Set("Range", "bytes=0-0")
	}

	resp, err := client.Do(req)
	if err != nil {
		return Ext_host_check_probe_result{
			Blocked: Ext_host_check_is_blocked(err),
			Code:    Ext_host_check_error_code(err),
		}, false
	}

	code := strconv.Itoa(resp.StatusCode)
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, ext_host_check_response_limit))
	_ = resp.Body.Close()

	if method == http.MethodHead && (resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented) {
		return Ext_host_check_probe_result{Code: code}, true
	}
	return Ext_host_check_probe_result{Alive: true, Code: code}, false
}

// Ext_host_check_valid_host accepts the lowercase DNS host form stored in the
// external backlink index. It rejects anything that could alter the request URL
// (legacy or manually inserted rows included).
func Ext_host_check_valid_host(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.Index(host, ".") < 0 || host[0] == '.' || host[len(host)-1] == '.' || strings.Contains(host, "..") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for index := 0; index < len(label); index++ {
			char := label[index]
			if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' {
				continue
			}
			return false
		}
	}
	return true
}

// Ext_host_check_one probes https first and falls back to http. Blocked hosts
// are reported immediately so the second attempt cannot repeat the same SSRF
// check.
func Ext_host_check_one(ctx context.Context, client *http.Client, host string) Ext_host_check_probe_result {
	host = strings.ToLower(strings.TrimSpace(host))
	if !Ext_host_check_valid_host(host) {
		return Ext_host_check_probe_result{Blocked: true, Code: "invalid"}
	}

	last := Ext_host_check_probe_result{Code: "connect"}
	for _, scheme := range []string{"https", "http"} {
		attempt_ctx, cancel := context.WithTimeout(ctx, ext_host_check_timeout)
		result := Ext_host_check_probe(attempt_ctx, client, scheme+"://"+host+"/")
		cancel()
		if result.Alive || result.Blocked {
			return result
		}
		if ctx.Err() != nil {
			break
		}
		last = result
	}
	return last
}

// Ext_host_check_next_status applies the consecutive-failure rule. A host is
// only marked dead after it has failed continuously for dead_days.
func Ext_host_check_next_status(prev_fail_since string, result_status string, now time.Time, dead_days int) (string, string) {
	switch result_status {
	case "alive":
		return "alive", ""
	case "blocked":
		return "blocked", ""
	}

	fail_since := prev_fail_since
	if fail_since == "" {
		fail_since = now.Format(ext_host_check_time_format)
	}
	if Ext_host_check_dead_since(fail_since, now, dead_days) {
		return "dead", fail_since
	}
	return "fail", fail_since
}

// Ext_host_check_dead_since reports whether fail_since is at least dead_days
// before now.
func Ext_host_check_dead_since(fail_since string, now time.Time, dead_days int) bool {
	if dead_days < 1 {
		dead_days = 1
	}
	parsed, err := time.ParseInLocation(ext_host_check_time_format, fail_since, time.Local)
	if err != nil {
		return false
	}
	return !now.Before(parsed.AddDate(0, 0, dead_days))
}

func Ext_host_check_dead_days(db *sql.DB) int {
	days := Str_to_int(Get_setting_value(db, "ext_link_check_dead_days", "", "7"))
	if days < 1 {
		days = 1
	}
	if days > 365 {
		days = 365
	}
	return days
}

func Ext_host_check_save(tx *sql.Tx, host string, result Ext_host_check_probe_result, now time.Time, dead_days int) error {
	prev_fail_since := ""
	exists := QueryRow_DB(
		tx,
		"select fail_since from external_host_check where host = ? limit 1",
		[]any{&prev_fail_since},
		host,
	)

	result_status := "fail"
	if result.Alive {
		result_status = "alive"
	} else if result.Blocked {
		result_status = "blocked"
	}
	status, fail_since := Ext_host_check_next_status(prev_fail_since, result_status, now, dead_days)
	last_checked := now.Format(ext_host_check_time_format)

	if exists {
		_, err := tx.Exec(
			DB_change("update external_host_check set status = ?, fail_since = ?, last_checked = ?, last_code = ? where host = ?"),
			status,
			fail_since,
			last_checked,
			result.Code,
			host,
		)
		return err
	}

	_, err := tx.Exec(
		DB_change("insert into external_host_check (host, status, fail_since, last_checked, last_code) values (?, ?, ?, ?, ?)"),
		host,
		status,
		fail_since,
		last_checked,
		result.Code,
	)
	return err
}

func Ext_host_check_candidates(db *sql.DB, now time.Time, limit int) ([]string, error) {
	cutoff := now.Add(-ext_host_check_interval).Format(ext_host_check_time_format)
	rows := Query_DB(
		db,
		`select b.host from (
			select distinct title as host from back where type = 'external' and title != ''
		) b
		left join external_host_check c on c.host = b.host
		where c.host is null or c.last_checked = '' or c.last_checked < ?
		order by case when c.host is null then 0 else 1 end, coalesce(c.last_checked, '') asc
		limit ?`,
		cutoff,
		limit,
	)
	defer rows.Close()

	hosts := []string{}
	for rows.Next() {
		host := ""
		if err := rows.Scan(&host); err != nil {
			return nil, err
		}
		if host != "" {
			hosts = append(hosts, host)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return hosts, nil
}

// Ext_host_check_batch checks at most ext_host_check_batch_size hosts that were
// never checked, or last checked more than ext_host_check_interval ago. It is
// bounded by ext_host_check_batch_budget so the maintenance lock is not held
// for long.
func Ext_host_check_batch(db *sql.DB, client *http.Client) (int, error) {
	now := time.Now()
	hosts, err := Ext_host_check_candidates(db, now, ext_host_check_batch_size)
	if err != nil {
		return 0, err
	}
	if len(hosts) == 0 {
		return 0, nil
	}

	dead_days := Ext_host_check_dead_days(db)
	ctx, cancel := context.WithTimeout(context.Background(), ext_host_check_batch_budget)
	defer cancel()

	outcomes := make([]ext_host_check_outcome, 0, len(hosts))
	var outcomes_lock sync.Mutex
	sem := make(chan struct{}, ext_host_check_workers)
	var wait sync.WaitGroup

	for _, host := range hosts {
		if ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}

		wait.Add(1)
		go func(host string) {
			defer wait.Done()
			defer func() { <-sem }()

			result := Ext_host_check_one(ctx, client, host)
			outcomes_lock.Lock()
			outcomes = append(outcomes, ext_host_check_outcome{host: host, result: result})
			outcomes_lock.Unlock()
		}(host)
	}
	wait.Wait()

	if len(outcomes) == 0 {
		return 0, ctx.Err()
	}
	if err := DB_transaction(db, func(tx *sql.Tx) error {
		for _, outcome := range outcomes {
			if err := Ext_host_check_save(tx, outcome.host, outcome.result, now, dead_days); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(outcomes), nil
}

// Ext_host_check_cleanup removes status rows for hosts that no longer appear in
// the external backlink index. It is bounded per call.
func Ext_host_check_cleanup(db *sql.DB) (int, error) {
	if !DB_column_exists(db, "external_host_check", "host") {
		return 0, nil
	}

	rows := Query_DB(
		db,
		`select host from external_host_check
		where host not like '`+Ext_video_check_key_prefix+`%'
		and host not in (select distinct title from back where type = 'external' and title != '')
		limit ?`,
		ext_host_check_cleanup_limit,
	)
	defer rows.Close()

	hosts := []string{}
	for rows.Next() {
		host := ""
		if err := rows.Scan(&host); err != nil {
			return 0, err
		}
		hosts = append(hosts, host)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(hosts) == 0 {
		return 0, nil
	}

	if err := DB_transaction(db, func(tx *sql.Tx) error {
		for _, host := range hosts {
			if _, err := tx.Exec(DB_change("delete from external_host_check where host = ?"), host); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(hosts), nil
}

// Start_ext_host_check starts the asynchronous external host checker. It is
// intentionally separate from Start_auto_backup_and_maintenance so scheduler
// tests and builds that only need backup/maintenance do not open extra DB
// connections or make outbound requests.
func Start_ext_host_check() {
	state_dir, err := Auto_state_dir()
	if err != nil {
		log.Printf("[EXT LINK] state path failed: %v", err)
		return
	}

	start_ext_host_check_loop(state_dir)
}

// start_ext_host_check_loop runs the host checker asynchronously so it never
// blocks requests, backups, or daily maintenance. A separate lock file keeps
// multiple processes from checking the same hosts at once.
func start_ext_host_check_loop(state_dir string) {
	lock_path := filepath.Join(state_dir, ".opennamu_ext_host_check_lock")

	go func() {
		client := Ext_host_check_client()
		for {
			enabled := false
			video_enabled := false
			checked := 0

			run_err := Run_auto_scheduled_task(func() error {
				db := DB_connect()
				defer DB_close(db)

				enabled = Get_setting_value(db, "ext_link_check", "", "") != ""
				video_enabled = Get_setting_value(db, "ext_video_check", "", "") != ""
				if !enabled && !video_enabled {
					return nil
				}

				lock, lock_err := Acquire_auto_maintenance_lock(lock_path)
				if lock_err != nil {
					return nil
				}
				defer lock.Release()

				if enabled {
					host_checked, batch_err := Ext_host_check_batch(db, client)
					checked += host_checked
					if batch_err != nil {
						return batch_err
					}
				}
				if video_enabled {
					video_checked, video_err := Ext_video_check_batch(db, client, time.Now())
					checked += video_checked
					if video_err != nil {
						return video_err
					}
					if _, cleanup_err := Ext_video_check_cleanup(db); cleanup_err != nil {
						return cleanup_err
					}
				}
				return nil
			})
			if run_err != nil {
				log.Printf("[EXT LINK] check failed: %v", run_err)
			}

			switch {
			case !enabled && !video_enabled:
				time.Sleep(time.Minute)
			case checked > 0:
				time.Sleep(ext_host_check_active_pause)
			default:
				time.Sleep(ext_host_check_idle_pause)
			}
		}
	}()
}
