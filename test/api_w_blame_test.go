package test

import (
	"database/sql"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

func Seed_blame_history(t *testing.T, db *sql.DB, doc_name string, hidden_revision string) {
	t.Helper()

	exec := func(query string, values ...any) {
		if _, err := db.Exec(query, values...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	exec("insert into data (title, data, type) values (?, ?, ?)", doc_name, "첫 줄\n둘째 줄 바뀜\n셋째 줄\n", "")

	revisions := []struct {
		id   string
		data string
		ip   string
		date string
		hide string
	}{
		{"1", "첫 줄\n둘째 줄\n", "1.1.1.1", "2026-01-01 00:00:00", ""},
		{"2", "첫 줄\n둘째 줄 바뀜\n", "user_a", "2026-01-02 00:00:00", hidden_revision},
		{"3", "첫 줄\n둘째 줄 바뀜\n셋째 줄\n", "2.2.2.2", "2026-01-03 00:00:00", ""},
	}
	for _, revision := range revisions {
		exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			revision.id, doc_name, revision.data, revision.date, revision.ip, "save", "", revision.hide, "",
		)
	}
}

func Grant_blame_group(t *testing.T, db *sql.DB, ip string, group string) {
	t.Helper()

	if _, err := db.Exec("insert into user_set (name, id, data) values ('acl', ?, ?)", ip, group); err != nil {
		t.Fatalf("grant %s: %v", group, err)
	}
}

func Get_blame_data(t *testing.T, doc_name string, rev string, ip string) (string, []map[string]string) {
	t.Helper()

	api_data, api_err := route.Api_w_blame(Identifier_config(ip), doc_name, rev)
	response := "ok"
	if api_err != nil {
		response = string(api_err.Status)
	}

	return response, api_data.Data
}

func Test_api_w_blame_lines(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameDoc"
	Seed_blame_history(t, db, doc_name, "")
	Grant_blame_group(t, db, "owner_ip", "owner")

	response, line_list := Get_blame_data(t, doc_name, "", "owner_ip")
	if response != "ok" {
		t.Fatalf("response = %q, want ok", response)
	}
	if len(line_list) != 3 {
		t.Fatalf("lines = %d, want 3 (%v)", len(line_list), line_list)
	}

	want := []struct {
		line string
		rev  string
		ip   string
	}{
		{"첫 줄", "1", "1.1.1.1"},
		{"둘째 줄 바뀜", "2", "user_a"},
		{"셋째 줄", "3", "2.2.2.2"},
	}
	for index, want_line := range want {
		if line_list[index]["line"] != want_line.line {
			t.Fatalf("line %d = %q, want %q", index, line_list[index]["line"], want_line.line)
		}
		if line_list[index]["rev"] != want_line.rev {
			t.Fatalf("line %d rev = %q, want %q", index, line_list[index]["rev"], want_line.rev)
		}
		if line_list[index]["ip"] != want_line.ip {
			t.Fatalf("line %d ip = %q, want %q", index, line_list[index]["ip"], want_line.ip)
		}
	}

	api_data, api_err := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, "2")
	if api_err != nil || api_data.Response != tool.Api_status_ok {
		t.Fatalf("revision blame error = %v", api_err)
	}
	revision_list := api_data.Data
	if len(revision_list) != 2 {
		t.Fatalf("revision blame lines = %d, want 2", len(revision_list))
	}
	if revision_list[1]["rev"] != "2" || revision_list[1]["ip"] != "user_a" {
		t.Fatalf("revision 2 attribution = %v", revision_list[1])
	}
	if api_data.Revision != "2" {
		t.Fatalf("revision = %q, want 2", api_data.Revision)
	}
}

func Test_api_w_blame_hidden(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameHiddenDoc"
	Seed_blame_history(t, db, doc_name, "1")
	Grant_blame_group(t, db, "public_ip", "regular_group")

	visible_doc := "BlameVisibleDoc"
	Seed_blame_history(t, db, visible_doc, "")
	if response, _ := Get_blame_data(t, visible_doc, "", "public_ip"); response != "ok" {
		t.Fatalf("visible document response = %q, want ok", response)
	}

	if response, _ := Get_blame_data(t, doc_name, "", "public_ip"); response != "require auth" {
		t.Fatalf("hidden revision response = %q, want require auth", response)
	}
}

func Test_api_w_blame_acl(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameAclDoc"
	Seed_blame_history(t, db, doc_name, "")
	if _, err := db.Exec("insert into acl (title, data, type) values (?, ?, ?)", doc_name, "owner", "view"); err != nil {
		t.Fatalf("seed acl: %v", err)
	}
	Grant_blame_group(t, db, "public_ip", "regular_group")

	response, _ := Get_blame_data(t, doc_name, "", "public_ip")
	if response != "require auth" {
		t.Fatalf("acl response = %q, want require auth", response)
	}
}

func Test_view_w_blame(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	doc_name := "BlameViewDoc"
	Seed_blame_history(t, db, doc_name, "")
	Grant_blame_group(t, db, "owner_ip", "owner")

	html := route.View_w_blame(Identifier_config("owner_ip"), doc_name, "")
	for _, want := range []string{"첫 줄", "셋째 줄", `href="/render/2/`, `href="/render/3/`, "user_a"} {
		if !strings.Contains(html, want) {
			t.Fatalf("blame view missing %q", want)
		}
	}

	if !strings.Contains(html, "/history/") {
		t.Fatalf("blame view missing the return link")
	}
}

func Test_api_w_blame_edge_cases(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	insert_history := func(doc_name string, id string, data string, ip string) {
		t.Helper()

		if _, err := db.Exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			id, doc_name, data, "2026-01-01 00:00:00", ip, "save", "", "", "",
		); err != nil {
			t.Fatalf("insert history %s/%s: %v", doc_name, id, err)
		}
	}

	doc_name := "BlameNoNewlineDoc"
	insert_history(doc_name, "1", "첫 줄\n둘째 줄", "1.1.1.1")
	response, line_list := Get_blame_data(t, doc_name, "", "owner_ip")
	if response != "ok" || len(line_list) != 2 {
		t.Fatalf("no newline: response=%q lines=%d", response, len(line_list))
	}
	if line_list[1]["line"] != "둘째 줄" {
		t.Fatalf("no newline last line = %q", line_list[1]["line"])
	}

	crlf_doc := "BlameCrlfDoc"
	insert_history(crlf_doc, "1", "첫 줄\r\n둘째 줄\r\n", "1.1.1.1")
	insert_history(crlf_doc, "2", "첫 줄\r\n둘째 줄 바뀜\r\n", "2.2.2.2")
	response, line_list = Get_blame_data(t, crlf_doc, "", "owner_ip")
	if response != "ok" || len(line_list) != 2 {
		t.Fatalf("crlf: response=%q lines=%d", response, len(line_list))
	}
	if line_list[1]["line"] != "둘째 줄 바뀜" || line_list[1]["rev"] != "2" {
		t.Fatalf("crlf line = %v", line_list[1])
	}
	for _, line_data := range line_list {
		if strings.Contains(line_data["line"], "\r") {
			t.Fatalf("crlf line keeps carriage return: %q", line_data["line"])
		}
	}

	empty_doc := "BlameEmptyDoc"
	insert_history(empty_doc, "1", "첫 줄\n", "1.1.1.1")
	insert_history(empty_doc, "2", "", "2.2.2.2")
	response, line_list = Get_blame_data(t, empty_doc, "", "owner_ip")
	if response != "ok" || len(line_list) != 0 {
		t.Fatalf("empty revision: response=%q lines=%d", response, len(line_list))
	}
}

func Test_api_w_blame_truncated(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	doc_name := "BlameTruncatedDoc"
	revision_count := 405
	text := ""
	for revision := 1; revision <= revision_count; revision++ {
		text += "줄 " + strconv.Itoa(revision) + "\n"
		if _, err := db.Exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			strconv.Itoa(revision), doc_name, text, "2026-01-01 00:00:00", "1.1.1.1", "save", "", "", "",
		); err != nil {
			t.Fatalf("insert history %d: %v", revision, err)
		}
	}

	api_data, api_err := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, "")
	if api_err != nil || api_data.Response != tool.Api_status_ok {
		t.Fatalf("error = %v", api_err)
	}
	if api_data.Truncated != "true" {
		t.Fatalf("truncated = %q, want true", api_data.Truncated)
	}

	line_list := api_data.Data
	if len(line_list) != revision_count {
		t.Fatalf("lines = %d, want %d", len(line_list), revision_count)
	}

	if line_list[0]["rev"] != "" {
		t.Fatalf("oldest line rev = %q, want empty (before revision)", line_list[0]["rev"])
	}
	last := line_list[len(line_list)-1]
	if last["rev"] != strconv.Itoa(revision_count) || last["line"] != "줄 "+strconv.Itoa(revision_count) {
		t.Fatalf("newest line = %v", last)
	}
}

func Test_api_w_blame_too_large(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	doc_name := "BlameTooLargeDoc"
	line_count := route.Blame_max_line_for_test() + 10
	text := strings.Repeat("가\n", line_count)
	if _, err := db.Exec(
		"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"1", doc_name, text, "2026-01-01 00:00:00", "1.1.1.1", "save", "", "", "",
	); err != nil {
		t.Fatalf("insert history: %v", err)
	}

	_, api_err := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, "")
	if api_err == nil || api_err.Status != tool.Api_status("too large") {
		t.Fatalf("error = %v, want too large", api_err)
	}

	html := route.View_w_blame(Identifier_config("owner_ip"), doc_name, "")
	if !strings.Contains(html, "너무 커서") && !strings.Contains(html, "too large") {
		t.Fatalf("view does not explain the size limit")
	}
}

func Test_blame_invariants(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	random := rand.New(rand.NewSource(20261201))

	for iteration := 0; iteration < 40; iteration++ {
		doc_name := "BlameRandomDoc" + strconv.Itoa(iteration)
		revision_texts := []string{}
		text := ""

		for revision := 0; revision < 6; revision++ {
			text = Random_blame_text(random, text)
			revision_texts = append(revision_texts, text)

			if _, err := db.Exec(
				"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
				strconv.Itoa(revision+1), doc_name, text, "2026-01-01 00:00:00", "1.1.1.1", "save", "", "", "",
			); err != nil {
				t.Fatalf("insert history: %v", err)
			}
		}

		response, line_list := Get_blame_data(t, doc_name, "", "owner_ip")
		if response != "ok" {
			t.Fatalf("iteration %d: response = %q", iteration, response)
		}

		final_text := revision_texts[len(revision_texts)-1]
		want_lines := strings.Count(final_text, "\n")
		if final_text != "" && !strings.HasSuffix(final_text, "\n") {
			want_lines++
		}
		if len(line_list) != want_lines {
			t.Fatalf("iteration %d: lines = %d, want %d", iteration, len(line_list), want_lines)
		}

		joined := strings.Builder{}
		for index, line_data := range line_list {
			joined.WriteString(line_data["line"])
			if index < len(line_list)-1 {
				joined.WriteString("\n")
			}

			revision := line_data["rev"]
			if revision == "" {
				continue
			}

			revision_index := 0
			if _, err := fmt.Sscanf(revision, "%d", &revision_index); err != nil || revision_index < 1 || revision_index > len(revision_texts) {
				t.Fatalf("iteration %d: revision %q out of range", iteration, revision)
			}

			found := false
			for _, source_line := range strings.Split(revision_texts[revision_index-1], "\n") {
				if source_line == line_data["line"] {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("iteration %d: line %d %q is not in revision %s", iteration, index, line_data["line"], revision)
			}
		}

		want_joined := strings.TrimSuffix(final_text, "\n")
		if joined.String() != want_joined {
			t.Fatalf("iteration %d: joined lines differ\n got: %q\nwant: %q", iteration, joined.String(), want_joined)
		}
	}
}

func Random_blame_text(random *rand.Rand, text string) string {
	line_list := []string{}
	if text != "" {
		line_list = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}

	operation := random.Intn(4)
	switch operation {
	case 0:
		line_list = append(line_list, "")
	case 1:
		line_list = append(line_list, "줄 "+strconv.Itoa(random.Intn(5)))
	case 2:
		line_list = append(line_list, "줄 "+strconv.Itoa(random.Intn(5)))
		if len(line_list) > 1 {
			index := random.Intn(len(line_list) - 1)
			line_list = append(line_list[:index], line_list[index+1:]...)
		}
	default:
		if len(line_list) == 0 {
			line_list = append(line_list, "줄 0")
		} else {
			line_list[random.Intn(len(line_list))] = "줄 " + strconv.Itoa(random.Intn(5))
		}
	}

	if len(line_list) == 0 {
		return ""
	}

	return strings.Join(line_list, "\n") + "\n"
}

func Test_api_w_blame_turso(t *testing.T) {
	if !tool.Turso_platform_supported() {
		t.Skip("turso is not supported on this platform")
	}

	db := Audit_setup(t, "turso")
	Audit_seed_auth(db, t)

	doc_name := "BlameTursoDoc"
	Seed_blame_history(t, db, doc_name, "")

	response, line_list := Get_blame_data(t, doc_name, "", "admin_ip")
	if response != "ok" || len(line_list) != 3 {
		t.Fatalf("turso blame: response=%q lines=%d", response, len(line_list))
	}
	if line_list[1]["rev"] != "2" || line_list[2]["rev"] != "3" {
		t.Fatalf("turso attribution = %v", line_list)
	}

	if revision_data, _ := route.Api_w_blame(Identifier_config("admin_ip"), doc_name, "2"); revision_data.Revision != "2" {
		t.Fatalf("turso revision = %q", revision_data.Revision)
	}
}

func Test_api_w_blame_mysql(t *testing.T) {
	db, _ := Mysql_audit_setup(t)

	doc_name := "BlameMysqlDoc"
	Seed_blame_history(t, db, doc_name, "")

	response, line_list := Get_blame_data(t, doc_name, "", "admin_ip")
	if response != "ok" || len(line_list) != 3 {
		t.Fatalf("mysql blame: response=%q lines=%d", response, len(line_list))
	}
	if line_list[0]["rev"] != "1" || line_list[1]["rev"] != "2" || line_list[2]["rev"] != "3" {
		t.Fatalf("mysql attribution = %v", line_list)
	}

	api_data, _ := route.Api_w_blame(Identifier_config("admin_ip"), doc_name, "2")
	if api_data.Revision != "2" {
		t.Fatalf("mysql revision = %q", api_data.Revision)
	}
	revision_list := api_data.Data
	if len(revision_list) != 2 {
		t.Fatalf("mysql revision lines = %d, want 2", len(revision_list))
	}
}

func Test_api_w_blame_oversized_intermediate(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	doc_name := "BlameOversizedIntermediateDoc"
	huge_text := strings.Repeat("가\n", route.Blame_max_line_for_test()+5)
	insert := func(id string, data string) {
		t.Helper()

		if _, err := db.Exec(
			"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			id, doc_name, data, "2026-01-01 00:00:00", "1.1.1.1", "save", "", "", "",
		); err != nil {
			t.Fatalf("insert history %s: %v", id, err)
		}
	}

	insert("1", huge_text)
	insert("2", "가\n나\n다\n")

	response, line_list := Get_blame_data(t, doc_name, "", "owner_ip")
	if response != "ok" {
		t.Fatalf("response = %q, want ok", response)
	}
	if len(line_list) != 3 {
		t.Fatalf("lines = %d, want 3", len(line_list))
	}
	for _, line_data := range line_list {
		if line_data["rev"] != "2" {
			t.Fatalf("line %q rev = %q, want 2", line_data["line"], line_data["rev"])
		}
	}
}

func Blame_reference_attribution(revision_texts []string) []int {
	attribution := []int{}
	previous_text := ""

	for revision_index, current_text := range revision_texts {
		previous_lines := Split_test_lines(previous_text)
		current_lines := Split_test_lines(current_text)

		table := make([][]int, len(previous_lines)+1)
		for row := range table {
			table[row] = make([]int, len(current_lines)+1)
		}
		for row := len(previous_lines) - 1; row >= 0; row-- {
			for column := len(current_lines) - 1; column >= 0; column-- {
				if previous_lines[row] == current_lines[column] {
					table[row][column] = table[row+1][column+1] + 1
				} else if table[row+1][column] >= table[row][column+1] {
					table[row][column] = table[row+1][column]
				} else {
					table[row][column] = table[row][column+1]
				}
			}
		}

		next := make([]int, len(current_lines))
		row, column := 0, 0
		for column < len(current_lines) {
			if row < len(previous_lines) && previous_lines[row] == current_lines[column] {
				next[column] = attribution[row]
				row++
				column++
				continue
			}
			if row < len(previous_lines) && table[row+1][column] >= table[row][column+1] {
				row++
				continue
			}
			next[column] = revision_index
			column++
		}

		attribution = next
		previous_text = current_text
	}

	return attribution
}

func Split_test_lines(text string) []string {
	if text == "" {
		return []string{}
	}

	line_list := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	return line_list
}

func Test_blame_matches_reference(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	random := rand.New(rand.NewSource(20261202))
	line_serial := 0

	for iteration := 0; iteration < 30; iteration++ {
		doc_name := "BlameReferenceDoc" + strconv.Itoa(iteration)
		line_list := []string{}
		revision_texts := []string{}
		text := ""

		for revision := 0; revision < 6; revision++ {
			switch random.Intn(4) {
			case 0:
				line_serial++
				line_list = append(line_list, "줄 "+strconv.Itoa(line_serial))
			case 1:
				if len(line_list) > 0 {
					line_serial++
					line_list[random.Intn(len(line_list))] = "줄 " + strconv.Itoa(line_serial)
				}
			case 2:
				if len(line_list) > 1 {
					index := random.Intn(len(line_list))
					line_list = append(line_list[:index], line_list[index+1:]...)
				}
			default:
				line_serial++
				index := random.Intn(len(line_list) + 1)
				line_list = append(line_list, "")
				copy(line_list[index+1:], line_list[index:])
				line_list[index] = "줄 " + strconv.Itoa(line_serial)
			}

			if len(line_list) == 0 {
				text = ""
			} else {
				text = strings.Join(line_list, "\n") + "\n"
			}
			revision_texts = append(revision_texts, text)

			if _, err := db.Exec(
				"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
				strconv.Itoa(revision+1), doc_name, text, "2026-01-01 00:00:00", "1.1.1.1", "save", "", "", "",
			); err != nil {
				t.Fatalf("insert history: %v", err)
			}
		}

		response, blamed := Get_blame_data(t, doc_name, "", "owner_ip")
		if response != "ok" {
			t.Fatalf("iteration %d: response = %q", iteration, response)
		}

		want := Blame_reference_attribution(revision_texts)
		if len(blamed) != len(want) {
			t.Fatalf("iteration %d: lines = %d, want %d", iteration, len(blamed), len(want))
		}
		for index := range want {
			want_rev := strconv.Itoa(want[index] + 1)
			if blamed[index]["rev"] != want_rev {
				t.Fatalf(
					"iteration %d: line %d (%q) rev = %q, reference %q\ntexts: %q",
					iteration, index, blamed[index]["line"], blamed[index]["rev"], want_rev, revision_texts,
				)
			}
		}
	}
}

func Test_api_w_blame_revision_parameter(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	doc_name := "BlameRevisionParamDoc"
	Seed_blame_history(t, db, doc_name, "")

	for _, rev := range []string{"", "0", "1", "3", "999999"} {
		api_data, api_err := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, rev)
		if api_err != nil && api_err.Status != tool.Api_status_not_exist {
			t.Fatalf("rev %q error = %v", rev, api_err)
		}
		if api_err == nil && api_data.Response != tool.Api_status_ok {
			t.Fatalf("rev %q response = %q", rev, api_data.Response)
		}
	}

	for _, rev := range []string{"abc", "-1", "1abc"} {
		_, api_err := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, rev)
		if api_err != nil && api_err.Status == tool.Api_status_require_auth {
			t.Fatalf("rev %q unexpectedly requires auth", rev)
		}
	}

	api_data, _ := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, "999999")
	if api_data.Revision != "3" {
		t.Fatalf("revision = %q, want 3", api_data.Revision)
	}
}

func Test_view_w_blame_escapes(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	doc_name := "BlameEscapeDoc"
	payload := `<script>alert(1)</script> " onmouseover="alert(2) '`
	if _, err := db.Exec(
		"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"1", doc_name, payload+"\n", "2026-01-01 00:00:00", "1.1.1.1", `sa"ve<script>`, "", "", "",
	); err != nil {
		t.Fatalf("insert history: %v", err)
	}

	html := route.View_w_blame(Identifier_config("owner_ip"), doc_name, "")

	for _, unsafe := range []string{payload, `onmouseover="alert(2)`} {
		if strings.Contains(html, unsafe) {
			t.Fatalf("blame view contains raw %q", unsafe)
		}
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("blame view missing the escaped line content")
	}
	if !strings.Contains(html, `title="sa&#34;ve&lt;script&gt;"`) {
		t.Fatalf("edit summary is not escaped")
	}
}

func Test_api_w_blame_revision_content(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "owner_ip", "owner")

	doc_name := "BlameRevisionContentDoc"
	Seed_blame_history(t, db, doc_name, "")

	api_data, _ := route.Api_w_blame(Identifier_config("owner_ip"), doc_name, "2")
	line_list := api_data.Data
	if len(line_list) != 2 {
		t.Fatalf("lines = %d, want 2", len(line_list))
	}

	joined := line_list[0]["line"] + "\n" + line_list[1]["line"] + "\n"
	want_data := ""
	if err := db.QueryRow("select data from history where title = ? and id = ?", doc_name, "2").Scan(&want_data); err != nil {
		t.Fatalf("read revision 2: %v", err)
	}
	if joined != want_data {
		t.Fatalf("blamed content = %q, want %q", joined, want_data)
	}

	for _, line_data := range line_list {
		if line_data["rev"] == "3" {
			t.Fatalf("revision limited blame credited a newer revision")
		}
	}
}

func Test_api_w_blame_user_document_acl(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)
	Grant_blame_group(t, db, "public_ip", "regular_group")

	Grant_blame_group(t, db, "9.9.9.9", "regular_group")

	doc_name := "user:9.9.9.9"
	if _, err := db.Exec(
		"insert into history (id, title, data, date, ip, send, leng, hide, type) values (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"1", doc_name, "비밀\n", "2026-01-01 00:00:00", "9.9.9.9", "save", "", "", "",
	); err != nil {
		t.Fatalf("insert history: %v", err)
	}

	if response, _ := Get_blame_data(t, doc_name, "", "public_ip"); response != "require auth" {
		t.Fatalf("other ip response = %q, want require auth", response)
	}
	if response, line_list := Get_blame_data(t, doc_name, "", "9.9.9.9"); response != "ok" || len(line_list) != 1 {
		t.Fatalf("owner response = %q lines=%d", response, len(line_list))
	}
}
