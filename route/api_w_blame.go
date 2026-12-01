package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Blame only needs the newest revisions: an old document keeps answering
// quickly and lines that were never touched in the window are grouped as
// "before revision" instead of being attributed to an older one.
const blame_max_revision = 400
const blame_max_bytes = 30 * 1024 * 1024

type blame_revision struct {
	id   string
	data string
	date string
	ip   string
	send string
}

// Api_w_blame attributes every line of the document to the revision that last
// changed it.
func Api_w_blame(config tool.Config, doc_name string, rev string) map[string]any {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := make(map[string]any)

	if !tool.Check_permission(db, "history_view", config.IP) {
		return_data["response"] = "require auth"
		return return_data
	}

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return_data["response"] = "require auth"
		return return_data
	}

	hidden_auth := tool.Check_permission(db, "hidel", config.IP)
	revision_list, truncated, response := Get_blame_revision_list(db, doc_name, rev, hidden_auth)
	if response != "ok" {
		return_data["response"] = response
		return return_data
	}

	line_list := Get_blame_line_list(revision_list)

	if len(revision_list) == 0 {
		return_data["response"] = "not exist"
		return return_data
	}

	return_data["response"] = "ok"
	return_data["data"] = line_list
	return_data["revision"] = revision_list[len(revision_list)-1].id
	return_data["truncated"] = strconv.FormatBool(truncated)
	return_data["total_revision"] = strconv.Itoa(len(revision_list))

	return return_data
}

// Get_blame_revision_list loads the revisions used for the attribution. A
// revision number keeps the window up to that revision, and the newest
// revisions are kept when the document is too large.
func Get_blame_revision_list(db *sql.DB, doc_name string, rev string, hidden_auth bool) ([]blame_revision, bool, string) {
	query := "select id, data, date, ip, send, hide from history where title = ? order by id + 0 asc"
	values := []any{doc_name}
	if rev != "" && rev != "0" {
		query = "select id, data, date, ip, send, hide from history where title = ? and id + 0 <= ? + 0 order by id + 0 asc"
		values = append(values, rev)
	}

	rows := tool.Query_DB(db, query, values...)
	defer rows.Close()

	revision_list := []blame_revision{}
	for rows.Next() {
		var revision blame_revision
		var hide string

		if err := rows.Scan(&revision.id, &revision.data, &revision.date, &revision.ip, &revision.send, &hide); err != nil {
			panic(err)
		}

		if hide != "" && !hidden_auth {
			return nil, false, "require auth"
		}

		revision_list = append(revision_list, revision)
	}

	if err := rows.Err(); err != nil {
		return nil, false, "error"
	}

	if len(revision_list) == 0 {
		return revision_list, false, "ok"
	}

	// Keep the newest window that fits both limits.
	start := 0
	total_bytes := 0
	for index := len(revision_list) - 1; index >= 0; index-- {
		total_bytes += len(revision_list[index].data)
		if len(revision_list)-index > blame_max_revision || total_bytes > blame_max_bytes {
			start = index + 1
			break
		}
	}

	truncated := start > 0
	if truncated {
		// The dropped revisions are unknown: their lines are grouped as
		// "before revision" instead of being credited to the oldest kept one.
		baseline := blame_revision{data: revision_list[start].data}
		revision_list = append([]blame_revision{baseline}, revision_list[start:]...)
	}

	return revision_list, truncated, "ok"
}

// Get_blame_line_list walks the revisions from the oldest one and keeps the
// attribution of unchanged lines, so the result describes the last revision.
func Get_blame_line_list(revision_list []blame_revision) []map[string]string {
	diff_tool := diffmatchpatch.New()

	line_list := []map[string]string{}
	current_text := ""

	for _, revision := range revision_list {
		chars1, chars2, line_array := diff_tool.DiffLinesToChars(current_text, revision.data)
		diff_list := diff_tool.DiffMain(chars1, chars2, false)
		diff_list = diff_tool.DiffCharsToLines(diff_list, line_array)

		next_list := make([]map[string]string, 0, len(line_list)+16)
		old_index := 0

		for _, diff_data := range diff_list {
			if diff_data.Text == "" {
				continue
			}

			line_part := Get_blame_split_line(diff_data.Text)
			switch diff_data.Type {
			case diffmatchpatch.DiffEqual:
				end_index := old_index + len(line_part)
				if end_index > len(line_list) {
					end_index = len(line_list)
				}
				next_list = append(next_list, line_list[old_index:end_index]...)
				old_index = end_index
			case diffmatchpatch.DiffDelete:
				old_index += len(line_part)
			case diffmatchpatch.DiffInsert:
				for _, line := range line_part {
					next_list = append(next_list, map[string]string{
						"line": strings.TrimSuffix(line, "\n"),
						"rev":  revision.id,
						"ip":   revision.ip,
						"date": revision.date,
						"send": revision.send,
					})
				}
			}
		}

		line_list = next_list
		current_text = revision.data
	}

	return line_list
}

// Get_blame_split_line splits text into lines keeping the line break, so a diff
// chunk maps one to one with the tracked line list.
func Get_blame_split_line(data string) []string {
	line_list := strings.SplitAfter(data, "\n")
	if len(line_list) > 0 && line_list[len(line_list)-1] == "" {
		line_list = line_list[:len(line_list)-1]
	}

	return line_list
}
