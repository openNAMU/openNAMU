package test

import (
	"bufio"
	"database/sql"
	"encoding/base64"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

type email_local_relay_result struct {
	auth_line string
	mail_from string
	rcpt_to   string
	data      string
}

func Email_local_relay_backends() []string {
	return []string{"sqlite", "turso"}
}

func Email_local_relay_set_settings(t *testing.T, db *sql.DB, values map[string]string) {
	t.Helper()
	names := []string{"smtp_server", "smtp_port", "smtp_security", "smtp_auth", "smtp_from", "smtp_email", "smtp_pass", "domain", "name"}
	for _, name := range names {
		if _, err := db.Exec(`delete from other where name = ? and coverage = ''`, name); err != nil {
			t.Fatalf("clear setting %s: %v", name, err)
		}
		value, exists := values[name]
		if !exists {
			continue
		}
		if _, err := db.Exec(`insert into other (name, data, coverage) values (?, ?, '')`, name, value); err != nil {
			t.Fatalf("insert setting %s: %v", name, err)
		}
	}
}

func Email_local_relay_set_base_settings(t *testing.T, db *sql.DB, values map[string]string) {
	t.Helper()
	base := map[string]string{
		"domain": "example.com",
		"name":   "TestWiki",
	}
	for key, value := range values {
		base[key] = value
	}
	Email_local_relay_set_settings(t, db, base)
}

func Email_local_relay_extract_address(line string) string {
	start := strings.Index(line, "<")
	end := strings.LastIndex(line, ">")
	if start < 0 || end <= start {
		return ""
	}
	return line[start+1 : end]
}

func Email_local_relay_start_server(t *testing.T, auth_enabled bool) (string, <-chan email_local_relay_result) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake smtp server: %v", err)
	}
	t.Cleanup(func() {
		_ = listener.Close()
	})
	results := make(chan email_local_relay_result, 1)
	go func() {
		result := email_local_relay_result{}
		defer func() {
			results <- result
		}()
		conn, accept_err := listener.Accept()
		if accept_err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		write_line := func(line string) {
			_, _ = writer.WriteString(line + "\r\n")
			_ = writer.Flush()
		}
		write_line("220 localhost ESMTP")
		for {
			line, read_err := reader.ReadString('\n')
			if read_err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"):
				if auth_enabled {
					_, _ = writer.WriteString("250-localhost\r\n250 AUTH PLAIN\r\n")
					_ = writer.Flush()
				} else {
					_, _ = writer.WriteString("250-localhost\r\n250 8BITMIME\r\n")
					_ = writer.Flush()
				}
			case strings.HasPrefix(upper, "HELO"):
				write_line("250 localhost")
			case strings.HasPrefix(upper, "AUTH"):
				result.auth_line = line
				write_line("235 2.7.0 authentication successful")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				result.mail_from = Email_local_relay_extract_address(line)
				write_line("250 2.1.0 OK")
			case strings.HasPrefix(upper, "RCPT TO:"):
				result.rcpt_to = Email_local_relay_extract_address(line)
				write_line("250 2.1.5 OK")
			case upper == "DATA":
				write_line("354 End data with <CR><LF>.<CR><LF>")
				data_builder := strings.Builder{}
				for {
					data_line, data_err := reader.ReadString('\n')
					if data_err != nil {
						return
					}
					if data_line == ".\r\n" || data_line == ".\n" {
						break
					}
					if strings.HasPrefix(data_line, "..") {
						data_line = data_line[1:]
					}
					data_builder.WriteString(data_line)
				}
				result.data = data_builder.String()
				write_line("250 2.0.0 OK")
			case upper == "QUIT":
				write_line("221 Bye")
				return
			default:
				write_line("250 OK")
			}
		}
	}()
	return listener.Addr().String(), results
}

func Email_local_relay_port(t *testing.T, address string) string {
	t.Helper()
	_, port, split_err := net.SplitHostPort(address)
	if split_err != nil {
		t.Fatalf("split fake smtp address: %v", split_err)
	}
	return port
}

func Email_local_relay_decode_body(t *testing.T, raw_body string) string {
	t.Helper()
	compact := strings.NewReplacer("\r", "", "\n", "").Replace(raw_body)
	decoded, decode_err := base64.StdEncoding.DecodeString(compact)
	if decode_err != nil {
		t.Fatalf("decode base64 body: %v", decode_err)
	}
	return string(decoded)
}

func Email_local_relay_seed_captcha(t *testing.T, db *sql.DB) {
	t.Helper()
	values := map[string]string{
		"recaptcha":     "test-public",
		"sec_re":        "test-secret",
		"altcha_sec_re": "test-altcha",
		"recaptcha_ver": "v2",
	}
	for name, value := range values {
		if _, err := db.Exec(`delete from other where name = ? and coverage = ''`, name); err != nil {
			t.Fatalf("clear captcha setting %s: %v", name, err)
		}
		if _, err := db.Exec(`insert into other (name, data, coverage) values (?, ?, '')`, name, value); err != nil {
			t.Fatalf("insert captcha setting %s: %v", name, err)
		}
	}
}

func Email_local_relay_api_form(values map[string]string) map[string]string {
	form := map[string]string{
		"recaptcha_ver": "v2",
		"ai_provider":   "ollama",
	}
	for key, value := range values {
		form[key] = value
	}
	return form
}

func Test_Email_local_relay_none_auth_and_headers(t *testing.T) {
	for _, backend := range Email_local_relay_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Audit_setup(t, backend)
			address, results := Email_local_relay_start_server(t, false)
			Email_local_relay_set_base_settings(t, db, map[string]string{
				"smtp_server":   "127.0.0.1",
				"smtp_port":     Email_local_relay_port(t, address),
				"smtp_security": "plain",
				"smtp_auth":     "none",
			})

			send_err := tool.Send_email(db, "127.0.0.1", "user@example.com", "한글 제목", "첫 줄\n둘째 줄")
			if send_err != nil {
				t.Fatalf("send email with local relay: %v", send_err)
			}
			result := <-results
			if result.auth_line != "" {
				t.Fatalf("none auth sent AUTH command: %q", result.auth_line)
			}
			if result.mail_from != "noreply@example.com" {
				t.Fatalf("envelope sender = %q, want noreply@example.com", result.mail_from)
			}
			if result.rcpt_to != "user@example.com" {
				t.Fatalf("envelope recipient = %q, want user@example.com", result.rcpt_to)
			}

			message, parse_err := mail.ReadMessage(strings.NewReader(result.data))
			if parse_err != nil {
				t.Fatalf("parse sent message: %v", parse_err)
			}
			expected_from := (&mail.Address{Name: "TestWiki", Address: "noreply@example.com"}).String()
			if got := message.Header.Get("From"); got != expected_from {
				t.Fatalf("From = %q, want %q", got, expected_from)
			}
			if got := message.Header.Get("To"); got != "user@example.com" {
				t.Fatalf("To = %q", got)
			}
			decoder := new(mime.WordDecoder)
			subject, subject_err := decoder.DecodeHeader(message.Header.Get("Subject"))
			if subject_err != nil {
				t.Fatalf("decode subject: %v", subject_err)
			}
			if subject != "한글 제목" {
				t.Fatalf("Subject = %q, want 한글 제목", subject)
			}
			if message.Header.Get("Date") == "" || message.Header.Get("Message-ID") == "" {
				t.Fatalf("missing Date/Message-ID headers: %v", message.Header)
			}
			if got := message.Header.Get("MIME-Version"); got != "1.0" {
				t.Fatalf("MIME-Version = %q", got)
			}
			if got := message.Header.Get("Content-Type"); got != "text/plain; charset=UTF-8" {
				t.Fatalf("Content-Type = %q", got)
			}
			raw_body := new(strings.Builder)
			body_buf := make([]byte, 4096)
			for {
				n, read_err := message.Body.Read(body_buf)
				if n > 0 {
					raw_body.Write(body_buf[:n])
				}
				if read_err != nil {
					break
				}
			}
			if got := Email_local_relay_decode_body(t, raw_body.String()); got != "첫 줄\r\n둘째 줄" {
				t.Fatalf("decoded body = %q", got)
			}
		})
	}
}

func Test_Email_local_relay_custom_sender_and_auth_mode(t *testing.T) {
	for _, backend := range Email_local_relay_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Audit_setup(t, backend)
			address, results := Email_local_relay_start_server(t, true)
			Email_local_relay_set_base_settings(t, db, map[string]string{
				"smtp_server":   "127.0.0.1",
				"smtp_port":     Email_local_relay_port(t, address),
				"smtp_security": "plain",
				"smtp_auth":     "auth",
				"smtp_email":    "sender@example.com",
				"smtp_pass":     "test-password",
				"smtp_from":     "Wiki Admin <admin@example.com>",
			})

			send_err := tool.Send_email(db, "127.0.0.1", "user@example.com", "subject", "body")
			if send_err != nil {
				t.Fatalf("send email with auth mode: %v", send_err)
			}
			result := <-results
			if result.mail_from != "admin@example.com" {
				t.Fatalf("envelope sender = %q, want admin@example.com", result.mail_from)
			}
			parts := strings.Fields(result.auth_line)
			if len(parts) < 3 {
				t.Fatalf("AUTH command missing credentials: %q", result.auth_line)
			}
			decoded_auth, decode_err := base64.StdEncoding.DecodeString(parts[2])
			if decode_err != nil {
				t.Fatalf("decode AUTH token: %v", decode_err)
			}
			if string(decoded_auth) != "\x00sender@example.com\x00test-password" {
				t.Fatalf("AUTH credentials = %q", string(decoded_auth))
			}
			message, parse_err := mail.ReadMessage(strings.NewReader(result.data))
			if parse_err != nil {
				t.Fatalf("parse sent message: %v", parse_err)
			}
			if got := message.Header.Get("From"); got != (&mail.Address{Name: "Wiki Admin", Address: "admin@example.com"}).String() {
				t.Fatalf("From = %q", got)
			}
		})
	}
}

func Test_Email_local_relay_rejects_remote_none_auth_and_invalid_from(t *testing.T) {
	for _, backend := range Email_local_relay_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Audit_setup(t, backend)
			Audit_seed_auth(db, t)
			Email_local_relay_seed_captcha(t, db)
			Email_local_relay_set_base_settings(t, db, map[string]string{
				"smtp_server":   "127.0.0.1",
				"smtp_port":     "25",
				"smtp_security": "plain",
				"smtp_auth":     "auth",
				"smtp_email":    "sender@example.com",
				"smtp_pass":     "old-password",
			})

			remote_form := Email_local_relay_api_form(map[string]string{
				"smtp_server":   "203.0.113.10",
				"smtp_port":     "25",
				"smtp_security": "plain",
				"smtp_auth":     "none",
			})
			remote_err := route.Api_setting_external_post(tool.Config{IP: "admin_ip"}, remote_form)
			if remote_err == nil || remote_err.Code != "smtp configuration" {
				t.Fatalf("remote none auth error = %#v", remote_err)
			}
			if got := tool.Get_setting_value_exact(db, "smtp_server", "", ""); got != "127.0.0.1" {
				t.Fatalf("invalid remote request partially saved smtp_server: %q", got)
			}

			invalid_from_form := Email_local_relay_api_form(map[string]string{
				"smtp_server":   "127.0.0.1",
				"smtp_port":     "25",
				"smtp_security": "plain",
				"smtp_auth":     "auth",
				"smtp_from":     "Bad <bad@example.com>\r\nBcc: x@example.com",
			})
			from_err := route.Api_setting_external_post(tool.Config{IP: "admin_ip"}, invalid_from_form)
			if from_err == nil || from_err.Code != "smtp configuration" {
				t.Fatalf("invalid smtp_from error = %#v", from_err)
			}
			if got := tool.Get_setting_value_exact(db, "smtp_from", "", ""); got != "" {
				t.Fatalf("invalid smtp_from partially saved value: %q", got)
			}

			Email_local_relay_set_base_settings(t, db, map[string]string{
				"smtp_server":   "203.0.113.10",
				"smtp_port":     "25",
				"smtp_security": "plain",
				"smtp_auth":     "none",
			})
			if send_err := tool.Send_email(db, "127.0.0.1", "user@example.com", "subject", "body"); send_err == nil {
				t.Fatal("Send_email allowed remote none auth")
			}
		})
	}
}

func Test_Email_local_relay_settings_save_and_redaction(t *testing.T) {
	for _, backend := range Email_local_relay_backends() {
		t.Run(backend, func(t *testing.T) {
			db := Audit_setup(t, backend)
			Audit_seed_auth(db, t)
			Email_local_relay_seed_captcha(t, db)
			Email_local_relay_set_base_settings(t, db, map[string]string{
				"smtp_server":   "127.0.0.1",
				"smtp_port":     "25",
				"smtp_security": "plain",
				"smtp_auth":     "none",
				"smtp_from":     "noreply@example.com",
				"smtp_email":    "sender@example.com",
				"smtp_pass":     "hidden-smtp-password",
			})

			page := route.View_setting_external(tool.Config{IP: "admin_ip", Session: &emptySession{}})
			if strings.Contains(page, "hidden-smtp-password") {
				t.Fatal("external settings page exposed saved SMTP password")
			}
			if !strings.Contains(page, `name="smtp_auth"`) || !strings.Contains(page, `name="smtp_from"`) {
				t.Fatal("external settings page omitted SMTP auth/sender fields")
			}
			if !strings.Contains(page, tool.Get_language(db, "smtp_auth_help", true)) {
				t.Fatal("external settings page omitted SMTP auth help")
			}

			form := Email_local_relay_api_form(map[string]string{
				"smtp_server":   " 127.0.0.1 ",
				"smtp_port":     "25",
				"smtp_security": "plain",
				"smtp_auth":     "",
				"smtp_from":     " Wiki <noreply@example.com> ",
				"smtp_email":    "sender@example.com",
				"smtp_pass":     "",
			})
			api_err := route.Api_setting_external_post(tool.Config{IP: "admin_ip"}, form)
			if api_err != nil {
				t.Fatalf("save settings: %#v", api_err)
			}
			if got := tool.Get_setting_value_exact(db, "smtp_auth", "", ""); got != "auth" {
				t.Fatalf("normalized smtp_auth = %q, want auth", got)
			}
			if got := tool.Get_setting_value_exact(db, "smtp_from", "", ""); got != "Wiki <noreply@example.com>" {
				t.Fatalf("trimmed smtp_from = %q", got)
			}
			if got := tool.Get_setting_value_exact(db, "smtp_pass", "", ""); got != "hidden-smtp-password" {
				t.Fatalf("blank password submission erased stored password: %q", got)
			}

			update_form := Email_local_relay_api_form(map[string]string{
				"smtp_server":   "127.0.0.1",
				"smtp_port":     "25",
				"smtp_security": "plain",
				"smtp_auth":     "none",
				"smtp_from":     "",
				"smtp_email":    "",
				"smtp_pass":     "new-smtp-password",
			})
			update_err := route.Api_setting_external_post(tool.Config{IP: "admin_ip"}, update_form)
			if update_err != nil {
				t.Fatalf("update settings: %#v", update_err)
			}
			if got := tool.Get_setting_value_exact(db, "smtp_pass", "", ""); got != "new-smtp-password" {
				t.Fatalf("updated smtp_pass = %q", got)
			}
			if got := tool.Get_setting_value_exact(db, "smtp_server", "", ""); got != "127.0.0.1" {
				t.Fatalf("saved smtp_server = %q", got)
			}
		})
	}
}
