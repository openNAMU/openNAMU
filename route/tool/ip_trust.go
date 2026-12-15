package tool

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
)

const Invalid_remote_address = "invalid_remote_address"

var trusted_prefixes []netip.Prefix

var trusted_proxies_error string

func Trusted_prefix_count() int {
	return len(trusted_prefixes)
}

func Trusted_proxies_error() string {
	return trusted_proxies_error
}

func Validate_trusted_proxies(raw string) error {
	_, err := Parse_trusted_proxies(raw)
	return err
}

func Get_trusted_proxies(db *sql.DB) {
	raw := ""
	Query_row_DB(db, `select data from other where name = "trusted_proxies"`, []any{&raw})
	raw = strings.TrimSpace(raw)
	prefixes, err := Parse_trusted_proxies(raw)
	if err != nil {
		trusted_prefixes = nil
		trusted_proxies_error = err.Error()
		log.Printf("[IP TRUST] trusted_proxies %q is invalid (%v); forwarding headers will be ignored", raw, err)
		return
	}
	trusted_prefixes = prefixes
	trusted_proxies_error = ""
}

func Parse_trusted_proxies(raw string) ([]netip.Prefix, error) {
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	})
	prefixes := make([]netip.Prefix, 0, len(tokens))
	for _, tok := range tokens {
		p, err := Parse_trusted_token(tok)
		if err != nil {
			return nil, err
		}
		prefixes = append(prefixes, p)
	}
	return prefixes, nil
}

func Parse_trusted_token(tok string) (netip.Prefix, error) {
	s := strings.TrimSpace(tok)
	if s == "" {
		return netip.Prefix{}, fmt.Errorf("empty token")
	}
	p, err := netip.ParsePrefix(s)
	if err == nil {

		if p.Bits() == 0 {
			return netip.Prefix{}, fmt.Errorf("%q is a catch-all network (0.0.0.0/0 or ::/0) and is rejected", s)
		}
		return p, nil
	}

	addr, aerr := netip.ParseAddr(s)
	if aerr != nil {
		return netip.Prefix{}, fmt.Errorf("invalid address or network %q: %w", s, aerr)
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

func Parse_remote_addr(remote string) (netip.Addr, bool) {
	if remote == "" {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(remote)
	if err == nil {
		return addr, true
	}

	host, _, herr := net.SplitHostPort(remote)
	if herr == nil {
		addr, err = netip.ParseAddr(host)
		if err == nil {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

func Parse_single_ip(raw string) (netip.Addr, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, false
	}

	if strings.ContainsAny(s, ",;") {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(s)
	if err == nil {
		return addr, true
	}

	host, _, herr := net.SplitHostPort(s)
	if herr == nil {
		addr, err = netip.ParseAddr(host)
		if err == nil {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

func Read_single_ip_header(c *gin.Context, name string) (netip.Addr, bool) {
	return Parse_single_ip(c.GetHeader(name))
}

func Is_trusted_peer(peer netip.Addr) bool {
	if trusted_proxies_error != "" || len(trusted_prefixes) == 0 {
		return false
	}
	return Peer_in_prefixes(peer, trusted_prefixes)
}

func Peer_in_prefixes(peer netip.Addr, prefixes []netip.Prefix) bool {
	if peer.Is4In6() {
		if v4 := peer.Unmap(); v4.IsValid() {
			for _, p := range prefixes {
				if p.Contains(v4) {
					return true
				}
			}
		}
	}
	for _, p := range prefixes {
		if p.Contains(peer) {
			return true
		}
	}
	return false
}

func Selected_header_names(setting string) []string {
	s := strings.TrimSpace(setting)
	if s == "" || strings.EqualFold(s, "default") {
		return []string{"X-Real-IP", "CF-Connecting-IP"}
	}
	if strings.EqualFold(s, "REMOTE_ADDR") {
		return []string{}
	}
	if len(s) > len("HTTP_") && strings.EqualFold(s[:len("HTTP_")], "HTTP_") {
		s = s[len("HTTP_"):]
		s = strings.ReplaceAll(s, "_", "-")
	}
	return []string{s}
}
