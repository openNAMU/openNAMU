package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/acme/autocert"
	"opennamu/route/tool"
)

const (
	tls_auto_challenge         = "80"
	tls_auto_https             = "443"
	server_read_header_timeout = 10 * time.Second
	server_idle_timeout        = 120 * time.Second
)

func New_http_server(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: server_read_header_timeout,
		IdleTimeout:       server_idle_timeout,
	}
}

func Start_servers(handler http.Handler, host string, cliArgs []string) error {
	mode := tool.TLS_mode()
	if !tool.Is_valid_tls_mode(mode) {
		return fmt.Errorf("invalid TLS mode: %q (allowed: off, file, auto)", mode)
	}

	switch mode {
	case "file":
		return Run_file_tls(handler, host, cliArgs)
	case "auto":
		return Run_auto_tls(handler, host, cliArgs)
	default:
		return Run_off_http(handler, host, cliArgs)
	}
}

func Run_off_http(handler http.Handler, host string, cliArgs []string) error {
	addr := tool.TLS_bind_addr("off", host, cliArgs)
	log.Printf("Run in http://%s", addr)

	if err := Serve_off(addr, handler); err != nil {
		return fmt.Errorf("server failed: %w", err)
	}

	return nil
}

func Run_file_tls(handler http.Handler, host string, cliArgs []string) error {
	certFile := tool.TLS_setting("cert_file", "")
	keyFile := tool.TLS_setting("key_file", "")

	switch {
	case certFile == "":
		return fmt.Errorf("TLS_MODE=file requires NAMU_TLS_CERT_FILE (or data/set.json tls_cert_file)")
	case keyFile == "":
		return fmt.Errorf("TLS_MODE=file requires NAMU_TLS_KEY_FILE (or data/set.json tls_key_file)")
	}

	for _, f := range []string{certFile, keyFile} {
		if !tool.File_exist_check(f) {
			log.Printf("TLS certificate file not found: %s", f)
			return fmt.Errorf("TLS certificate file not found: %s", f)
		}
	}

	addr := tool.TLS_bind_addr("file", host, cliArgs)
	log.Printf("Run in https://%s (manual PEM)", addr)

	srv := New_http_server(addr, handler)
	if err := Serve_tls(srv, certFile, keyFile); err != nil {
		return fmt.Errorf("server failed: %w", err)
	}

	return nil
}

func Run_auto_tls(handler http.Handler, host string, cliArgs []string) error {
	domains := tool.Split_tls_domain(tool.TLS_setting("domain", ""))
	if len(domains) == 0 {
		return fmt.Errorf("TLS_MODE=auto requires NAMU_TLS_DOMAIN (comma-separated list of allowed domains)")
	}

	for _, d := range domains {
		if strings.ContainsAny(d, "/:") || strings.HasPrefix(d, "http://") || strings.HasPrefix(d, "https://") {
			return fmt.Errorf("invalid TLS domain: %q; expected a hostname such as example.com", d)
		}
	}

	manager := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(tool.TLS_cache_dir()),
		HostPolicy: autocert.HostWhitelist(domains...),
		Email:      tool.TLS_setting("email", ""),
	}

	override := false
	for _, arg := range cliArgs {
		if tool.TLS_has_positional_override(arg) {
			override = true
			break
		}
	}
	if override {
		log.Printf("WARNING: TLS auto mode uses fixed ports %s and %s; CLI port override is ignored", tls_auto_challenge, tls_auto_https)
	}

	if host == "127.0.0.1" {
		log.Printf("WARNING: TLS auto mode is bound to localhost.")
		log.Printf("Ports 80 (HTTP-01 and HTTP-to-HTTPS redirects) and 443 (TLS-ALPN-01 and HTTPS) are used for automatic issuance; they should normally be reachable from the Internet")
	}

	err_ch := make(chan error, 2)

	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				err_ch <- fmt.Errorf("https server panic: %v", recovered)
			}
		}()
		var err error
		srv := New_http_server(host+":"+tls_auto_https, handler)
		srv.TLSConfig = manager.TLSConfig()
		if err = Serve_tls(srv, "", ""); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("error: https server failed: %v", err)
		}

		err_ch <- err
	}()

	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				err_ch <- fmt.Errorf("http server panic: %v", recovered)
			}
		}()
		var err error
		challengeAddr := host + ":" + tls_auto_challenge
		if err = Serve_http_challenge(challengeAddr, manager); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("error: http server failed: %v", err)
		}

		err_ch <- err
	}()

	select {
	case err := <-err_ch:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		log.Printf("auto TLS server failed: %v", err)
		return fmt.Errorf("auto TLS server failed: %w", err)
	}

}

func Serve_off(addr string, handler http.Handler) error {
	srv := New_http_server(addr, handler)
	return srv.ListenAndServe()
}

func Serve_http_challenge(addr string, manager *autocert.Manager) error {
	srv := New_http_server(addr, manager.HTTPHandler(nil))
	return srv.ListenAndServe()
}

func Serve_tls(srv *http.Server, certFile, keyFile string) error {
	return srv.ListenAndServeTLS(certFile, keyFile)
}
