package test

import (
	"database/sql"
	"encoding/hex"
	"net/url"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Vote_secret_add(t *testing.T, config tool.Config, values url.Values) string {
	t.Helper()
	out, api_err := route.Api_vote_add_post(config, values.Encode())
	if api_err != nil {
		t.Fatalf("vote add error = %v", api_err)
	}
	id := out.Id
	if id == "" {
		t.Fatalf("vote add returned empty id: %+v", out)
	}
	return id
}

func Vote_secret_query(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	value := ""
	if err := db.QueryRow(query, args...).Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return value
}

func Test_secret_vote_hashes_voters_and_owner(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}
	other := tool.Config{IP: "other_owner", Session: &emptySession{}}
	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', 'other_owner', 'owner')"); err != nil {
		t.Fatalf("seed other owner: %v", err)
	}

	id := Vote_secret_add(t, admin, url.Values{
		"name":          {"완전 비공개"},
		"subject":       {"설명"},
		"data":          {"가\n나"},
		"secret_select": {"Y"},
		"open_select":   {"Y"},
	})

	if got := Vote_secret_query(t, db, "select type from vote where id = ? and user = ''", id); got != "secret_open" {
		t.Fatalf("secret vote type = %q, want secret_open", got)
	}
	salt := Vote_secret_query(t, db, "select data from vote where id = ? and name = 'hash_salt' and type = 'option'", id)
	if salt == "" {
		t.Fatal("secret vote has no salt")
	}
	owner_hash := Vote_secret_query(t, db, "select data from vote where id = ? and name = 'open_user_hash' and type = 'option'", id)
	if owner_hash != tool.Vote_identity_hash(salt, admin.IP) {
		t.Fatalf("owner hash = %q, want hash of admin identity", owner_hash)
	}
	if raw := Vote_secret_query(t, db, "select count(*) from vote where id = ? and user = ?", id, admin.IP); raw != "0" {
		t.Fatalf("raw identity leaked into secret vote rows: %s", raw)
	}
	if raw := Vote_secret_query(t, db, "select count(*) from vote where id = ? and name = 'open_user'", id); raw != "0" {
		t.Fatalf("raw open_user row leaked into secret vote: %s", raw)
	}
	if !tool.Vote_owner_matches(db, id, admin.IP) {
		t.Fatal("owner hash did not match owner")
	}
	if tool.Vote_owner_matches(db, id, other.IP) {
		t.Fatal("owner hash matched a different identity")
	}

	api_err := route.Api_vote_select_post(admin, id, "0")
	if api_err != nil {
		t.Fatalf("first vote error = %v", api_err)
	}
	voter_hash := Vote_secret_query(t, db, "select user from vote where id = ? and type = 'select'", id)
	if len(voter_hash) != 64 {
		t.Fatalf("voter key length = %d, want 64", len(voter_hash))
	}
	if _, err := hex.DecodeString(voter_hash); err != nil {
		t.Fatalf("voter key is not hex: %q", voter_hash)
	}
	if voter_hash != tool.Vote_identity_hash(salt, admin.IP) {
		t.Fatalf("voter hash = %q, want salted identity hash", voter_hash)
	}
	if voter_hash == admin.IP {
		t.Fatal("raw voter identity was stored")
	}

	api_err = route.Api_vote_select_post(admin, id, "1")
	if api_err == nil || api_err.Status != tool.Api_status("already voted") {
		t.Fatalf("duplicate vote error = %v, want already voted", api_err)
	}
	api_err = route.Api_vote_select_post(other, id, "1")
	if api_err != nil {
		t.Fatalf("other identity vote error = %v", api_err)
	}

	end_body := route.View_vote_end(admin, id)
	for _, identity := range []string{admin.IP, other.IP} {
		if strings.Contains(end_body, "<div>"+identity+"</div>") {
			t.Fatalf("secret vote result leaked a voter identity: %q", identity)
		}
	}

	close_out, close_err := route.Api_vote_close_post(admin, id)
	if close_err != nil || close_out.Response != tool.Api_status_ok || close_out.Next != "secret_close" {
		t.Fatalf("owner close result = %+v err=%v, want secret_close", close_out, close_err)
	}
}

func Test_existing_public_and_private_votes_keep_raw_users(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	for _, test_case := range []struct {
		name      string
		extra     url.Values
		want_type string
	}{
		{name: "public", extra: url.Values{"open_select": {"Y"}}, want_type: "open"},
		{name: "private", extra: url.Values{}, want_type: "n_open"},
	} {
		values := url.Values{
			"name": {test_case.name},
			"data": {"가\n나"},
		}
		for key, value := range test_case.extra {
			values[key] = value
		}
		id := Vote_secret_add(t, admin, values)
		if got := Vote_secret_query(t, db, "select type from vote where id = ? and user = ''", id); got != test_case.want_type {
			t.Fatalf("%s vote type = %q, want %q", test_case.name, got, test_case.want_type)
		}
		if got := Vote_secret_query(t, db, "select data from vote where id = ? and name = 'open_user' and type = 'option'", id); got != admin.IP {
			t.Fatalf("%s open_user = %q, want raw identity", test_case.name, got)
		}
		if count := Vote_secret_query(t, db, "select count(*) from vote where id = ? and name = 'hash_salt'", id); count != "0" {
			t.Fatalf("%s has unexpected salt row", test_case.name)
		}
		if api_err := route.Api_vote_select_post(admin, id, "0"); api_err != nil {
			t.Fatalf("%s vote error = %v", test_case.name, api_err)
		}
		if got := Vote_secret_query(t, db, "select user from vote where id = ? and type = 'select'", id); got != admin.IP {
			t.Fatalf("%s stored voter = %q, want raw identity", test_case.name, got)
		}
	}
}

func Test_secret_vote_appears_in_open_and_close_lists(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	id := Vote_secret_add(t, admin, url.Values{
		"name":          {"목록 테스트"},
		"data":          {"가\n나"},
		"secret_select": {"Y"},
	})
	open, _ := route.Api_vote_list(admin, "open", "1")
	open_list := open.Data
	found := false
	for _, row := range open_list {
		if row[1] == id && row[2] == "secret_open" {
			found = true
		}
	}
	if !found {
		t.Fatalf("secret_open vote missing from open list: %+v", open_list)
	}

	if out, api_err := route.Api_vote_close_post(admin, id); api_err != nil || out.Response != tool.Api_status_ok {
		t.Fatalf("close secret vote = %+v", out)
	}
	closed, _ := route.Api_vote_list(admin, "close", "1")
	close_list := closed.Data
	found = false
	for _, row := range close_list {
		if row[1] == id && row[2] == "secret_close" {
			found = true
		}
	}
	if !found {
		t.Fatalf("secret_close vote missing from close list: %+v", close_list)
	}
}

func Test_secret_vote_add_form_has_secret_checkbox(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)
	admin := tool.Config{IP: "admin_ip", Session: &emptySession{}}

	body := route.View_vote_add(admin, nil)
	if !strings.Contains(body, `name="secret_select"`) {
		t.Fatalf("secret vote checkbox missing: %s", body)
	}
}
