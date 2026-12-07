package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Api_w_diff_result는 diff 결과다.
type Api_w_diff_result struct {
	Response   tool.Api_status     `json:"response"`
	Before_rev string              `json:"before_rev"`
	After_rev  string              `json:"after_rev"`
	Data       []map[string]string `json:"data"`
}

func Api_w_diff(config tool.Config, doc_name string, before_rev string, after_rev string) (Api_w_diff_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "history_view", config.IP) {
		return Api_w_diff_result{}, tool.Api_error_require_auth("")
	}

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return Api_w_diff_result{}, tool.Api_error_require_auth("")
	}

	hidden_auth := tool.Check_permission(db, "hidel", config.IP)

	before_data, before_response := Get_diff_revision(db, doc_name, before_rev, hidden_auth)
	if before_response != "ok" {
		return Api_w_diff_result{}, tool.New_api_error(tool.Api_status(before_response), before_rev)
	}

	after_data, after_response := Get_diff_revision(db, doc_name, after_rev, hidden_auth)
	if after_response != "ok" {
		return Api_w_diff_result{}, tool.New_api_error(tool.Api_status(after_response), after_rev)
	}

	data_list := Diff_data(before_data, after_data)

	return Api_w_diff_result{
		Response:   tool.Api_status_ok,
		Before_rev: before_rev,
		After_rev:  after_rev,
		Data:       data_list,
	}, nil
}

func Get_diff_revision(db *sql.DB, doc_name string, rev string, hidden_auth bool) (string, string) {
	if rev == "0" {
		return "", "ok"
	}

	data := ""
	hide := ""
	exist := tool.QueryRow_DB(
		db,
		"select data, hide from history where title = ? and id = ?",
		[]any{&data, &hide},
		doc_name,
		rev,
	)

	if !exist {
		return "", "not exist"
	}
	if hide != "" && !hidden_auth {
		return "", "require auth"
	}

	return data, "ok"
}

// Diff_data returns the same diff representation used by the history diff view.
func Diff_data(before string, after string) []map[string]string {
	before = strings.ReplaceAll(before, "\r", "")
	after = strings.ReplaceAll(after, "\r", "")

	diff_tool := diffmatchpatch.New()
	diff_list := diff_tool.DiffMain(before, after, true)
	diff_list = diff_tool.DiffCleanupSemantic(diff_list)

	data_list := make([]map[string]string, 0, len(diff_list))
	for _, diff_data := range diff_list {
		if diff_data.Text == "" {
			continue
		}

		diff_type := "equal"
		switch diff_data.Type {
		case diffmatchpatch.DiffDelete:
			diff_type = "delete"
		case diffmatchpatch.DiffInsert:
			diff_type = "insert"
		}

		data_list = append(data_list, map[string]string{
			"type": diff_type,
			"data": diff_data.Text,
		})
	}

	return data_list
}
