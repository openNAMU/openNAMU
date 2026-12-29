package tool

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const smtp_dial_timeout = 10 * time.Second
const smtp_io_timeout = 30 * time.Second

func Smtp_auth_normalize(data string) (string, bool) {
	data = strings.TrimSpace(data)
	if data == "" {
		return "auth", true
	}
	if data == "auth" || data == "none" {
		return data, true
	}
	return "", false
}

func Smtp_security_normalize(data string) (string, bool) {
	data = strings.TrimSpace(data)
	if data == "" {
		return "tls", true
	}
	if data == "plain" || data == "starttls" || data == "tls" {
		return data, true
	}
	return "", false
}

func Smtp_from_validate(data string) error {
	data = strings.TrimSpace(data)
	if data == "" {
		return nil
	}
	if strings.ContainsAny(data, "\r\n") {
		return fmt.Errorf("invalid smtp_from address")
	}
	if _, err := mail.ParseAddress(data); err != nil {
		return fmt.Errorf("invalid smtp_from address")
	}
	return nil
}

func Smtp_ip_is_local(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func Smtp_server_local_check(server string) error {
	server = strings.TrimSpace(strings.Trim(server, "[]"))
	if server == "" {
		return fmt.Errorf("smtp server is empty")
	}
	if ip := net.ParseIP(server); ip != nil {
		if Smtp_ip_is_local(ip) {
			return nil
		}
		return fmt.Errorf("smtp server is not a local address")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, server)
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("failed to resolve smtp server")
	}
	for _, addr := range addrs {
		if !Smtp_ip_is_local(addr.IP) {
			return fmt.Errorf("smtp server is not a local address")
		}
	}
	return nil
}

func Smtp_setting_validate(server string, auth string, from string) error {
	normalized_auth, auth_ok := Smtp_auth_normalize(auth)
	if !auth_ok {
		return fmt.Errorf("unsupported smtp auth mode")
	}
	if err := Smtp_from_validate(from); err != nil {
		return err
	}
	if normalized_auth == "none" {
		if err := Smtp_server_local_check(server); err != nil {
			return err
		}
	}
	return nil
}

func Smtp_base64_body(data string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(data))
	if len(encoded) <= 76 {
		return encoded
	}
	result := strings.Builder{}
	for len(encoded) > 76 {
		result.WriteString(encoded[:76])
		result.WriteString("\r\n")
		encoded = encoded[76:]
	}
	result.WriteString(encoded)
	return result.String()
}

func Send_email(db *sql.DB, ip string, recipient string, title string, body string) error {
	rows := Query_DB(
		db,
		`select name, data from other where name in ("smtp_email", "smtp_pass", "smtp_server", "smtp_port", "smtp_security", "smtp_auth", "smtp_from")`,
	)
	defer rows.Close()

	smtp_email := ""
	smtp_pass := ""
	smtp_server := ""
	smtp_security := ""
	smtp_port := ""
	smtp_auth := ""
	smtp_from := ""

	for rows.Next() {
		var name, data string

		if err := rows.Scan(&name, &data); err != nil {
			return fmt.Errorf("failed to scan row: %v", err)
		}

		switch name {
		case "smtp_email":
			smtp_email = data
		case "smtp_pass":
			smtp_pass = data
		case "smtp_server":
			smtp_server = data
		case "smtp_security":
			smtp_security = data
		case "smtp_port":
			smtp_port = data
		case "smtp_auth":
			smtp_auth = data
		case "smtp_from":
			smtp_from = data
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to read smtp configuration: %v", err)
	}

	smtp_server = strings.TrimSpace(smtp_server)
	smtp_port = strings.TrimSpace(smtp_port)
	smtp_email = strings.TrimSpace(smtp_email)
	smtp_from = strings.TrimSpace(smtp_from)

	security, security_ok := Smtp_security_normalize(smtp_security)
	if !security_ok {
		return fmt.Errorf("unsupported smtp security mode")
	}
	auth, auth_ok := Smtp_auth_normalize(smtp_auth)
	if !auth_ok {
		return fmt.Errorf("unsupported smtp auth mode")
	}
	if smtp_server == "" || smtp_port == "" {
		return fmt.Errorf("smtp configuration is incomplete")
	}
	port_number, port_err := strconv.Atoi(smtp_port)
	if port_err != nil || port_number < 1 || port_number > 65535 {
		return fmt.Errorf("invalid smtp port")
	}
	if auth == "auth" && (smtp_email == "" || smtp_pass == "") {
		return fmt.Errorf("smtp configuration is incomplete")
	}
	if err := Smtp_setting_validate(smtp_server, auth, smtp_from); err != nil {
		return err
	}

	recipient = strings.TrimSpace(recipient)
	if strings.ContainsAny(recipient, "\r\n") {
		return fmt.Errorf("invalid recipient")
	}
	parsed_recipient, recipient_err := mail.ParseAddress(recipient)
	if recipient_err != nil {
		return fmt.Errorf("invalid recipient")
	}

	domain := Get_domain(db, false)
	wiki_name := fmt.Sprint(Get_wiki_set(db, ip, nil, "")[0])

	from_address := &mail.Address{Name: wiki_name, Address: "noreply@" + domain}
	if smtp_from != "" {
		parsed_from, from_err := mail.ParseAddress(smtp_from)
		if from_err != nil {
			return fmt.Errorf("invalid smtp_from address")
		}
		from_address = parsed_from
	}
	envelope_from := from_address.Address
	if smtp_from == "" && auth == "auth" {
		envelope_from = smtp_email
	}

	subject := strings.NewReplacer("\r", " ", "\n", " ").Replace(title)
	subject_header := mime.BEncoding.Encode("UTF-8", subject)
	message_domain := domain
	if message_domain == "" {
		message_domain = "localhost"
	}
	message_id := "<" + Get_random_key(32) + "@" + message_domain + ">"
	date_header := time.Now().Format(time.RFC1123Z)
	normalized_body := strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	normalized_body = strings.ReplaceAll(normalized_body, "\n", "\r\n")

	message := "From: " + from_address.String() + "\r\n" +
		"To: " + parsed_recipient.Address + "\r\n" +
		"Subject: " + subject_header + "\r\n" +
		"Date: " + date_header + "\r\n" +
		"Message-ID: " + message_id + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" +
		Smtp_base64_body(normalized_body)

	smtp_address := net.JoinHostPort(smtp_server, smtp_port)
	conn, err := (&net.Dialer{Timeout: smtp_dial_timeout}).Dial("tcp", smtp_address)
	if err != nil {
		return fmt.Errorf("failed to connect to smtp server: %v", err)
	}
	if err := conn.SetDeadline(time.Now().Add(smtp_io_timeout)); err != nil {
		_ = conn.Close()
		return fmt.Errorf("failed to set smtp connection deadline: %v", err)
	}

	var client *smtp.Client
	switch security {
	case "plain":
		client, err = smtp.NewClient(conn, smtp_server)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("failed to create smtp client: %v", err)
		}
	case "starttls":
		client, err = smtp.NewClient(conn, smtp_server)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("failed to create smtp client: %v", err)
		}
		if err := client.StartTLS(&tls.Config{ServerName: smtp_server}); err != nil {
			_ = client.Close()
			return fmt.Errorf("failed to start tls: %v", err)
		}
	default:
		tls_conn := tls.Client(conn, &tls.Config{ServerName: smtp_server})
		if err := tls_conn.Handshake(); err != nil {
			_ = conn.Close()
			return fmt.Errorf("failed to establish ssl connection: %v", err)
		}
		client, err = smtp.NewClient(tls_conn, smtp_server)
		if err != nil {
			_ = tls_conn.Close()
			return fmt.Errorf("failed to create smtp client: %v", err)
		}
	}
	defer client.Close()

	if auth == "auth" {
		auth_mechanism := smtp.PlainAuth("", smtp_email, smtp_pass, smtp_server)
		if err := client.Auth(auth_mechanism); err != nil {
			return fmt.Errorf("smtp authentication failed: %v", err)
		}
	}

	if err := client.Mail(envelope_from); err != nil {
		return fmt.Errorf("failed to set sender: %v", err)
	}
	if err := client.Rcpt(parsed_recipient.Address); err != nil {
		return fmt.Errorf("failed to set recipient: %v", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to send email data: %v", err)
	}
	if _, err := writer.Write([]byte(message)); err != nil {
		return fmt.Errorf("failed to write email content: %v", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("failed to finalize email send: %v", err)
	}
	_ = client.Quit()
	return nil
}
