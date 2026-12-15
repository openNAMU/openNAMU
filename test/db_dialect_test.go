package test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"opennamu/route/tool"
)

func Test_db_change_postgres_placeholders(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"simple", "select * from data where title = ? and id = ?", "select * from data where title = $1 and id = $2"},
		{"limit offset count", "select id from history limit ?, ?", "select id from history limit $2 offset $1"},
		{"limit offset constant", "select id from history limit ?, 50", "select id from history limit 50 offset $1"},
		{"limit only", "select title from data limit ?", "select title from data limit $1"},
		{"literal question mark", "select * from data where data = '?' and title = ?", "select * from data where data = '?' and title = $1"},
		{"line comment", "select 1 -- ?\n from data where title = ?", "select 1 -- ?\n from data where title = $1"},
		{"block comment", "select /* ? */ title from data where title = ?", "select /* ? */ title from data where title = $1"},
		{"escaped quote", "select * from data where data = 'it''s ?' and title = ?", "select * from data where data = 'it''s ?' and title = $1"},
		{"numeric text", "select id from history order by id + 0 desc", "select id from history order by coalesce(cast(nullif(id, '') as bigint), 0) desc"},
		{"numeric column", "select sum(v.set_data + 0) from data_set v", "select sum(coalesce(cast(nullif(v.set_data, '') as bigint), 0)) from data_set v"},
		{"parameter numeric", "select id from history where id + 0 > ? + 0", "select id from history where coalesce(cast(nullif(id, '') as bigint), 0) > cast($1 as bigint)"},
		{"case insensitive like", "select title from data where data collate nocase like ? escape '!'", "select title from data where data ilike $1 escape '!'"},
		{"case insensitive equals", "select title from data where title = ? collate nocase", "select title from data where title = $1 collate opennamu_ci"},
		{"get lock", "select get_lock(?, ?)", "select (case when pg_try_advisory_lock(hashtext($1), $2) then 1 else 0 end)::bigint"},
		{"release lock", "select release_lock(?)", "select (case when pg_advisory_unlock(hashtext($1)) then 1 else 0 end)::bigint"},
	}

	for _, item := range cases {
		got := tool.DB_change_for("postgres", item.in)
		if got != item.want {
			t.Errorf("%s:\n got %q\nwant %q", item.name, got, item.want)
		}
	}
}

func Test_db_change_other_dialects_unchanged(t *testing.T) {
	query := "select id from history where title = ? order by random() limit ?, ?"

	sqlite := tool.DB_change_for("sqlite", query)
	if sqlite != query {
		t.Fatalf("sqlite changed: %q", sqlite)
	}

	mysql := tool.DB_change_for("mysql", query)
	if !strings.Contains(mysql, "rand()") || strings.Contains(mysql, "random()") {
		t.Fatalf("mysql random rewrite = %q", mysql)
	}
	if !strings.Contains(mysql, "limit ?, ?") {
		t.Fatalf("mysql limit must stay: %q", mysql)
	}
	if !strings.Contains(mysql, "title = ?") {
		t.Fatalf("mysql placeholders must stay: %q", mysql)
	}
}

func Test_db_change_postgres_real_queries(t *testing.T) {
	queries := []string{
		"select id from history where title = ? order by id + 0 desc limit ?, 50",
		"select distinct " + "'x'" + " from ua_d where ip = ? order by today desc limit ?, ?",
		"select title from data where replace(title, ' ', '') collate nocase like ? escape '!' order by title limit ?, ?",
	}
	for _, query := range queries {
		got := tool.DB_change_for("postgres", query)
		if strings.Contains(got, "?") {
			t.Errorf("placeholder left: %q", got)
		}
		if strings.Contains(got, "limit ?,") {
			t.Errorf("mysql limit syntax left: %q", got)
		}
		if strings.Contains(got, "collate nocase") {
			t.Errorf("collate nocase left: %q", got)
		}
		if strings.Contains(got, "+ 0") {
			t.Errorf("text + 0 left: %q", got)
		}
	}
}

func Test_db_change_postgres_identifiers_and_literals(t *testing.T) {
	cases := []struct{ name, in, want string }{

		{"double quoted literal", `select data from other where name = "ver"`, `select data from other where name = 'ver'`},
		{"double quoted in single quoted", `select data from other where data = 'say "hi"'`, `select data from other where data = 'say "hi"'`},

		{"reserved end column", `select block, end from rb where ongoing = '1'`, `select block, "end" from rb where ongoing = '1'`},
		{"reserved user column", `select user from vote where id = ?`, `select "user" from vote where id = $1`},
		{"case end untouched", `select case when a = '1' then 'O' else '' end from rb`, `select case when a = '1' then 'O' else '' end from rb`},
		{"nested case", `select case when a then case when b then 'x' end else 'y' end from t`, `select case when a then case when b then 'x' end else 'y' end from t`},
		{"ddl column end", `alter table rb add column end text default ''`, `alter table rb add column "end" text default ''`},
	}
	for _, item := range cases {
		got := tool.DB_change_for("postgres", item.in)
		if got != item.want {
			t.Errorf("%s:\n got %q\nwant %q", item.name, got, item.want)
		}
	}
}

func Test_db_change_postgres_text_increment(t *testing.T) {
	in := "update data_set set set_data = set_data + 1 where doc_name = ? and set_name = 'view_count' and doc_rev = ?"
	want := "update data_set set set_data = ((coalesce(cast(nullif(set_data, '') as bigint), 0) + 1)::text) where doc_name = $1 and set_name = 'view_count' and doc_rev = $2"
	if got := tool.DB_change_for("postgres", in); got != want {
		t.Fatalf("increment rewrite:\n got %q\nwant %q", got, want)
	}

	in = "update bbs_data set set_data = set_data + 1 where set_name = 'view_count' and set_id = ? and set_code = ?"
	if got := tool.DB_change_for("postgres", in); !strings.Contains(got, "+ 1)::text)") || !strings.Contains(got, "$1") {
		t.Fatalf("bbs increment rewrite = %q", got)
	}
}

func Test_db_change_postgres_char_function(t *testing.T) {
	in := "update bbs_set set set_data = set_data || char(1) where set_name = 'bbs_name' and set_id = ?"
	want := "update bbs_set set set_data = set_data || chr(1) where set_name = 'bbs_name' and set_id = $1"
	if got := tool.DB_change_for("postgres", in); got != want {
		t.Fatalf("char rewrite:\n got %q\nwant %q", got, want)
	}
}

func Test_db_change_postgres_binary_collation(t *testing.T) {
	in := "select distinct title collate binary from data where title collate binary > ? collate binary and title != '' order by title collate binary limit ?"
	want := `select distinct title collate "C" from data where title collate "C" > $1 and title != '' order by title collate "C" limit $2`
	if got := tool.DB_change_for("postgres", in); got != want {
		t.Fatalf("binary collation:\n got %q\nwant %q", got, want)
	}
}

func Test_db_change_postgres_placeholder_invariants(t *testing.T) {
	queries := []string{
		"select * from data where title = ? and type = ?",
		"select id from history order by id + 0 desc limit ?, ?",
		"select id from history order by id + 0 desc limit ?, 50",
		"update data_set set set_data = set_data + 1 where doc_name = ? and set_name = ?",
		"select ? as a, ? as b, ? as c",
		"select * from t where a like ? escape '!' and b = ? and c in (?, ?)",
	}

	for _, query := range queries {
		got := tool.DB_change_for("postgres", query)
		placeholders := len(strings.Split(query, "?")) - 1
		if placeholders != len(regexp.MustCompile(`\$[0-9]+`).FindAllString(got, -1)) {
			t.Fatalf("placeholder count mismatch for %q -> %q", query, got)
		}

		numbers := regexp.MustCompile(`\$([0-9]+)`).FindAllStringSubmatch(got, -1)
		seen := map[string]bool{}
		for _, match := range numbers {
			seen[match[1]] = true
		}
		for index := 1; index <= len(numbers); index++ {
			if !seen[strconv.Itoa(index)] {
				t.Fatalf("missing $%d in %q", index, got)
			}
		}
		if strings.Contains(got, "?") {
			t.Fatalf("raw placeholder left in %q", got)
		}
	}
}

func Fuzz_db_change_postgres(f *testing.F) {
	seeds := []string{
		"select * from data where title = ?",
		"select id from history order by id + 0 desc limit ?, ?",
		"update data_set set set_data = set_data + 1 where doc_name = ?",
		`select 'it''s ?' as x from rb where end = ? and user = ?`,
		"select case when a = ? then 'x' else 'y' end from t -- ?\n",
		"select /* ? */ 1",
		"select get_lock(?, ?)",
		"select title from data where data collate nocase like ? escape '!'",
		"",
		"?",
		"limit ?, ?",
		"limit ?, 50",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		out := tool.DB_change_for("postgres", input)

		if regexp.MustCompile(`\?[0-9]`).MatchString(input) {
			return
		}

		if regexp.MustCompile(`\$[0-9]`).MatchString(input) {
			return
		}

		numbers := regexp.MustCompile(`\$([0-9]+)`).FindAllStringSubmatch(out, -1)
		seen := map[int]bool{}
		max := 0
		for _, m := range numbers {
			value, _ := strconv.Atoi(m[1])
			seen[value] = true
			if value > max {
				max = value
			}
		}
		for index := 1; index <= max; index++ {
			if !seen[index] {
				t.Fatalf("placeholder $%d missing for %q -> %q", index, input, out)
			}
		}
	})
}
