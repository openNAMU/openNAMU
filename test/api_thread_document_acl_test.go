package test

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

const thread_secret_marker = "THREAD-MARKER-771"
const thread_public_marker = "PUBLIC-THREAD-551"

// Setup_thread_document_acl_db builds a wiki with a public and a view-restricted
// document, each with one discussion thread.
func Setup_thread_document_acl_db(t *testing.T) (*sql.DB, string, string) {
	t.Helper()

	db_dir := filepath.Join(t.TempDir(), "db")
	if err := os.MkdirAll(db_dir, 0755); err != nil {
		t.Fatalf("mkdir %q: %v", db_dir, err)
	}

	os.Setenv("NAMU_DB", db_dir)
	os.Setenv("NAMU_DB_TYPE", "sqlite")
	defer os.Unsetenv("NAMU_DB")
	defer os.Unsetenv("NAMU_DB_TYPE")

	tool.DB_init()
	db := tool.DB_connect()

	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	for _, acl := range []string{"document", "bbs_use", "bbs_view", "upload"} {
		exec("insert into alist (name, acl) values ('ip', ?)", acl)
	}
	exec("insert into alist (name, acl) values ('user','user')")
	exec("insert into alist (name, acl) values ('owner','owner')")
	exec("insert into user_set (name, id, data) values ('acl','owner_ip','owner')")
	exec("insert into other (name, data, coverage) values ('ver','20260903','')")
	exec("insert into bbs_set (set_id, set_name, set_data) values ('-1','bbs_name','토론')")

	exec("insert into data (title, data) values ('SecretDoc', 'secret body')")
	exec("insert into data (title, data) values ('PublicDoc', 'public body')")
	exec("insert into acl (title, type, data) values ('SecretDoc', 'view', 'owner')")

	owner := tool.Config{IP: "owner_ip"}
	for _, create := range []struct {
		document string
		marker   string
		title    string
	}{
		{document: "SecretDoc", marker: thread_secret_marker, title: "Secret planning thread"},
		{document: "PublicDoc", marker: thread_public_marker, title: "Public thread"},
	} {
		result := route.Api_thread_bbs_post(owner, "0", "", create.marker+" body", create.document, create.title)
		if result.Response != tool.Api_status_ok {
			t.Fatalf("create thread for %s: %+v", create.document, result)
		}
	}

	thread_code := func(document string) string {
		code := ""
		if err := db.QueryRow("select set_code from bbs_data where set_name = 'document' and set_id = '-1' and set_data = ?", document).Scan(&code); err != nil {
			t.Fatalf("thread code for %q: %v", document, err)
		}
		return code
	}

	return db, thread_code("SecretDoc"), thread_code("PublicDoc")
}

// Thread_result_text flattens an API payload for substring checks.
func Thread_topic_api_data(config tool.Config, topic_num string) any {
	result, _ := route.Api_topic(config, "", topic_num, "", "")
	return result
}

func Thread_result_text(t *testing.T, value any) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	return string(encoded)
}

func Contains_text(text string, needle string) bool {
	if needle == "" || len(text) < len(needle) {
		return false
	}
	for i := 0; i+len(needle) <= len(text); i++ {
		if text[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

// Test_thread_reads_require_document_view_permission locks the fix for the
// discussion readers that only checked the board permission and exposed
// threads of view-restricted documents.
func Test_thread_reads_require_document_view_permission(t *testing.T) {
	db, secret_code, public_code := Setup_thread_document_acl_db(t)
	defer tool.DB_close(db)

	anon := tool.Config{IP: "1.2.3.4"}
	owner := tool.Config{IP: "owner_ip"}

	if tool.Check_acl(db, "SecretDoc", "", "render", anon.IP) {
		t.Fatalf("fixture is wrong: anonymous can render SecretDoc")
	}

	for _, test_case := range []struct {
		name         string
		config       tool.Config
		can_view_doc bool
	}{
		{name: "anonymous", config: anon, can_view_doc: false},
		{name: "owner", config: owner, can_view_doc: true},
	} {
		t.Run(test_case.name, func(t *testing.T) {
			// 스레드 본문/댓글을 그대로 돌려주는 경로
			content_reads := []struct {
				name   string
				secret any
				public any
			}{
				{
					name:   "thread by id",
					secret: Thread_topic_api_data(test_case.config, secret_code),
					public: Thread_topic_api_data(test_case.config, public_code),
				},
				{
					name:   "thread comments",
					secret: route.Api_bbs_w_comment_all(test_case.config, "-1-"+secret_code, false, "around").Data,
					public: route.Api_bbs_w_comment_all(test_case.config, "-1-"+public_code, false, "around").Data,
				},
				{
					name:   "comment search",
					secret: route.Api_bbs_search_comment(test_case.config, thread_secret_marker, "-1", "1").Data,
					public: route.Api_bbs_search_comment(test_case.config, thread_public_marker, "-1", "1").Data,
				},
			}

			for _, check := range content_reads {
				secret_text := Thread_result_text(t, check.secret)
				public_text := Thread_result_text(t, check.public)

				if !Contains_text(public_text, thread_public_marker) {
					t.Fatalf("%s: public thread missing for %s: %s", check.name, test_case.name, public_text)
				}
				if test_case.can_view_doc {
					if !Contains_text(secret_text, thread_secret_marker) {
						t.Fatalf("%s: restricted thread missing for the owner: %s", check.name, secret_text)
					}
				} else if Contains_text(secret_text, thread_secret_marker) {
					t.Fatalf("%s: restricted thread leaked to %s: %s", check.name, test_case.name, secret_text)
				}
			}

			// 스레드 메타데이터(문서/제목)를 돌려주는 경로
			meta_reads := []struct {
				name   string
				secret any
				public any
			}{
				{
					name:   "board thread read",
					secret: route.Api_bbs_w(test_case.config, "-1", secret_code),
					public: route.Api_bbs_w(test_case.config, "-1", public_code),
				},
			}

			for _, check := range meta_reads {
				secret_text := Thread_result_text(t, check.secret)
				public_text := Thread_result_text(t, check.public)

				if !Contains_text(public_text, "PublicDoc") {
					t.Fatalf("%s: public thread missing for %s: %s", check.name, test_case.name, public_text)
				}
				if test_case.can_view_doc {
					if !Contains_text(secret_text, "SecretDoc") {
						t.Fatalf("%s: restricted thread missing for the owner: %s", check.name, secret_text)
					}
				} else if Contains_text(secret_text, "SecretDoc") {
					t.Fatalf("%s: restricted thread leaked to %s: %s", check.name, test_case.name, secret_text)
				}
			}

			// 목록 계열
			list_reads := map[string]string{
				"board list":     Thread_result_text(t, route.Api_bbs(test_case.config, "-1", "1", "").Data),
				"recent discuss": Thread_result_text(t, route.Api_list_recent_discuss(test_case.config, "50", "1", "normal").Data),
			}
			for name, list_text := range list_reads {
				if !Contains_text(list_text, "PublicDoc") {
					t.Fatalf("%s: public thread missing for %s: %s", name, test_case.name, list_text)
				}
				if test_case.can_view_doc && !Contains_text(list_text, "SecretDoc") {
					t.Fatalf("%s: restricted thread missing for the owner: %s", name, list_text)
				}
				if !test_case.can_view_doc && Contains_text(list_text, "SecretDoc") {
					t.Fatalf("%s: restricted thread leaked to %s: %s", name, test_case.name, list_text)
				}
			}
		})
	}
}
