package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"

	"github.com/sergi/go-diff/diffmatchpatch"
)

const blame_max_revision = 400
const blame_max_bytes = 30 * 1024 * 1024
const blame_max_line = 100000

func Blame_max_line_for_test() int {
	return blame_max_line
}

type blame_revision struct {
	id   string
	data string
	date string
	ip   string
	send string
}

type blame_line struct {
	text string
	rev  string
	ip   string
	date string
	send string
}

type Api_w_blame_result struct {
	Response  tool.Api_status     `json:"response"`
	Data      []map[string]string `json:"data"`
	Revision  string              `json:"revision"`
	Truncated string              `json:"truncated"`
}

func Api_w_blame(config tool.Config, doc_name string, rev string) (Api_w_blame_result, *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_view", config.IP) {
		return Api_w_blame_result{}, tool.Api_error_require_auth("")
	}

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return Api_w_blame_result{}, tool.Api_error_require_auth("")
	}

	hidden_auth := tool.Check_permission(db, "hidel", config.IP)
	revision_list, truncated, response := Get_blame_revision_list(db, doc_name, rev, hidden_auth)
	if response != "ok" {
		return Api_w_blame_result{}, tool.New_api_error(tool.Api_status(response), "")
	}

	if len(revision_list) == 0 {
		return Api_w_blame_result{}, tool.Api_error_not_exist("")
	}

	if Get_blame_line_count(revision_list[len(revision_list)-1].data) > blame_max_line {
		return Api_w_blame_result{}, tool.New_api_error("too large", "")
	}

	line_list := Get_blame_line_list(revision_list)

	return Api_w_blame_result{
		Response:  tool.Api_status_ok,
		Data:      Get_blame_line_map_list(line_list),
		Revision:  revision_list[len(revision_list)-1].id,
		Truncated: strconv.FormatBool(truncated),
	}, nil
}

func Get_blame_revision_list(db *sql.DB, doc_name string, rev string, hidden_auth bool) ([]blame_revision, bool, string) {
	query := "select id, date, ip, send, hide, coalesce(length(data), 0) from history where title = ? order by id + 0 desc limit ?"
	values := []any{doc_name, blame_max_revision + 1}
	if rev != "" && rev != "0" {
		query = "select id, date, ip, send, hide, coalesce(length(data), 0) from history where title = ? and id + 0 <= ? + 0 order by id + 0 desc limit ?"
		values = []any{doc_name, rev, blame_max_revision + 1}
	}

	rows := tool.Query_DB(db, query, values...)
	defer rows.Close()

	revision_list := []blame_revision{}
	total_bytes := 0
	truncated := false

	for rows.Next() {
		var revision blame_revision
		var hide string
		var data_size int

		if err := rows.Scan(&revision.id, &revision.date, &revision.ip, &revision.send, &hide, &data_size); err != nil {
			panic(err)
		}

		if hide != "" && !hidden_auth {
			return nil, false, "require auth"
		}

		if len(revision_list) >= blame_max_revision || total_bytes+data_size > blame_max_bytes {
			truncated = true
			break
		}

		total_bytes += data_size
		revision_list = append(revision_list, revision)
	}

	if err := rows.Err(); err != nil {
		return nil, false, "error"
	}
	rows.Close()

	if len(revision_list) == 0 {
		if truncated {

			return nil, false, "too large"
		}

		return revision_list, false, "ok"
	}

	for left, right := 0, len(revision_list)-1; left < right; left, right = left+1, right-1 {
		revision_list[left], revision_list[right] = revision_list[right], revision_list[left]
	}

	data_map, response := Get_blame_revision_data(db, doc_name, revision_list)
	if response != "ok" {
		return nil, false, response
	}

	loaded_list := make([]blame_revision, 0, len(revision_list))
	for _, revision := range revision_list {
		data, exists := data_map[revision.id]
		if !exists {
			continue
		}

		revision.data = data
		loaded_list = append(loaded_list, revision)
	}

	revision_list = loaded_list
	if len(revision_list) == 0 {
		return nil, false, "not exist"
	}

	if truncated {

		baseline := blame_revision{data: revision_list[0].data}
		revision_list = append([]blame_revision{baseline}, revision_list...)
	}

	return revision_list, truncated, "ok"
}

func Get_blame_revision_data(db *sql.DB, doc_name string, revision_list []blame_revision) (map[string]string, string) {
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(revision_list)), ", ")
	values := make([]any, 0, len(revision_list)+1)
	values = append(values, doc_name)
	for _, revision := range revision_list {
		values = append(values, revision.id)
	}

	rows := tool.Query_DB(
		db,
		"select id, data from history where title = ? and id in ("+placeholders+")",
		values...,
	)
	defer rows.Close()

	data_map := make(map[string]string, len(revision_list))
	for rows.Next() {
		var id string
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			panic(err)
		}

		data_map[id] = data
	}

	if err := rows.Err(); err != nil {
		return nil, "error"
	}

	return data_map, "ok"
}

func Get_blame_line_list(revision_list []blame_revision) []blame_line {
	diff_tool := diffmatchpatch.New()

	line_list := []blame_line{}
	current_text := ""
	current_line_count := 0

	for _, revision := range revision_list {

		if revision.data == current_text {
			continue
		}

		revision_line_count := Get_blame_line_count(revision.data)
		if current_line_count > blame_max_line || revision_line_count > blame_max_line {

			line_list = Get_blame_line_list_all(revision)
			current_text = revision.data
			current_line_count = revision_line_count
			continue
		}

		chars1, chars2, line_array := diff_tool.DiffLinesToChars(current_text, revision.data)
		diff_list := diff_tool.DiffMain(chars1, chars2, false)
		diff_list = diff_tool.DiffCharsToLines(diff_list, line_array)

		next_list, old_text, new_text, ok := Get_blame_step(diff_list, line_list, revision)
		if !ok || old_text != current_text || new_text != revision.data {

			next_list = Get_blame_line_list_all(revision)
		}

		line_list = next_list
		current_text = revision.data
		current_line_count = revision_line_count
	}

	return line_list
}

func Get_blame_step(diff_list []diffmatchpatch.Diff, line_list []blame_line, revision blame_revision) ([]blame_line, string, string, bool) {
	next_list := make([]blame_line, 0, len(line_list)+16)
	old_text := strings.Builder{}
	new_text := strings.Builder{}
	old_index := 0
	ok := true

	for _, diff_data := range diff_list {
		if diff_data.Text == "" {
			continue
		}

		line_part := Get_blame_split_line(diff_data.Text)
		switch diff_data.Type {
		case diffmatchpatch.DiffEqual:
			old_text.WriteString(diff_data.Text)
			new_text.WriteString(diff_data.Text)

			if old_index+len(line_part) > len(line_list) {
				ok = false
				break
			}

			next_list = append(next_list, line_list[old_index:old_index+len(line_part)]...)
			old_index += len(line_part)
		case diffmatchpatch.DiffDelete:
			old_text.WriteString(diff_data.Text)
			old_index += len(line_part)
		case diffmatchpatch.DiffInsert:
			new_text.WriteString(diff_data.Text)

			for _, line := range line_part {
				next_list = append(next_list, blame_line{
					text: Get_blame_line_text(line),
					rev:  revision.id,
					ip:   revision.ip,
					date: revision.date,
					send: revision.send,
				})
			}
		}

		if !ok {
			break
		}
	}

	return next_list, old_text.String(), new_text.String(), ok
}

func Get_blame_line_list_all(revision blame_revision) []blame_line {
	line_list := make([]blame_line, 0, 16)
	for _, line := range Get_blame_split_line(revision.data) {
		line_list = append(line_list, blame_line{
			text: Get_blame_line_text(line),
			rev:  revision.id,
			ip:   revision.ip,
			date: revision.date,
			send: revision.send,
		})
	}

	return line_list
}

func Get_blame_line_map_list(line_list []blame_line) []map[string]string {
	map_list := make([]map[string]string, 0, len(line_list))
	for _, line := range line_list {
		map_list = append(map_list, map[string]string{
			"line": line.text,
			"rev":  line.rev,
			"ip":   line.ip,
			"date": line.date,
			"send": line.send,
		})
	}

	return map_list
}

func Get_blame_line_count(data string) int {
	if data == "" {
		return 0
	}

	line_count := strings.Count(data, "\n")
	if !strings.HasSuffix(data, "\n") {
		line_count++
	}

	return line_count
}

func Get_blame_line_text(line string) string {
	line = strings.TrimSuffix(line, "\n")

	return strings.TrimSuffix(line, "\r")
}

func Get_blame_split_line(data string) []string {
	line_list := strings.SplitAfter(data, "\n")
	if len(line_list) > 0 && line_list[len(line_list)-1] == "" {
		line_list = line_list[:len(line_list)-1]
	}

	return line_list
}
