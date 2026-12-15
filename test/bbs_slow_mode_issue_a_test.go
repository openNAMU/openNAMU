package test

import (
	"testing"
	"time"

	"opennamu/route"
	"opennamu/route/tool"
)

func Test_Bbs_slow_issue_a_thread_comment_does_not_reset_author(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Seed_bbs_non_exempt(db, t, "userA")
	Seed_bbs_non_exempt(db, t, "userB")
	Set_slow_board(db, t, "-1", 60)

	Seed_post_write(db, "userA", "-1", "1", Walltime_at(time.Now().Add(-2*time.Hour)))
	Seed_comment_write(db, "userA", "-1", "1", "1", Walltime_at(time.Now().Add(-2*time.Hour)))

	if rem, err := Enforce_once(db, "userA", "-1", "", 60, 0); rem != 0 {
		t.Fatalf("baseline: author cooldown should be expired before anyone comments; rem=%d err=%v", rem, err)
	}

	Seed_comment_write(db, "userB", "-1", "1", "2", Now_wall())
	if _, err := db.Exec(`update bbs_data set set_data = ? where set_name = 'date' and set_id = ? and set_code = ?`,
		Now_wall(), "-1", "1"); err != nil {
		t.Fatalf("update topic date: %v", err)
	}

	rem, err := Enforce_once(db, "userA", "-1", "", 60, 0)
	if err != nil {
		t.Fatalf("enforceOnce error: %v", err)
	}
	if rem != 0 {
		t.Errorf("Issue A: userB's thread comment reset author userA's board cooldown; expected rem=0, got rem=%d", rem)
	}
}

func Test_Bbs_slow_issue_a_author_post_edit_does_not_refresh_creation_time(t *testing.T) {
	db := New_slow_db(t)
	defer tool.DB_close(db)
	Seed_bbs_non_exempt(db, t, "userA")
	Set_slow_board(db, t, "board", 60)

	created_at := Walltime_at(time.Now().Add(-2 * time.Hour))
	Seed_post_write(db, "userA", "board", "1", created_at)
	if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, tool.Bbs_post_creation_time_name, "1", "board", created_at); err != nil {
		t.Fatalf("insert creation timestamp: %v", err)
	}

	if _, err := db.Exec(`update bbs_data set set_data = ? where set_name = 'date' and set_id = ? and set_code = ?`,
		Now_wall(), "board", "1"); err != nil {
		t.Fatalf("update post date: %v", err)
	}

	rem, err := Enforce_once(db, "userA", "board", "", 60, 0)
	if err != nil {
		t.Fatalf("enforceOnce error: %v", err)
	}
	if rem != 0 {
		t.Errorf("post edit refreshed cooldown from mutable date; creation time is expired, got rem=%d", rem)
	}
}

func Test_Bbs_slow_issue_a_moderator_post_edit_does_not_refresh_owner(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	const board, post, author = "21", "1", "userA"
	Bbs_comment_seed_board(db, t, board, post, "old title", author)
	Seed_bbs_non_exempt(db, t, author)
	Bbs_slow_board_seed(db, t, board, 60)

	created_at := Walltime_at(time.Now().Add(-2 * time.Hour))
	for _, value := range []struct {
		name string
		data string
	}{
		{"data", "old body"},
		{tool.Bbs_post_creation_time_name, created_at},
	} {
		if _, err := db.Exec(`insert into bbs_data (set_name, set_code, set_id, set_data) values (?, ?, ?, ?)`, value.name, post, board, value.data); err != nil {
			t.Fatalf("seed post metadata %s: %v", value.name, err)
		}
	}
	if _, err := db.Exec(`update bbs_data set set_data = ? where set_name = 'date' and set_id = ? and set_code = ?`, created_at, board, post); err != nil {
		t.Fatalf("seed post date: %v", err)
	}

	moderator := route.Api_bbs_w_edit_post(tool.Config{IP: "admin_ip", Session: &emptySession{}}, board, post, "", "moderated title", "moderated body", "", "", "")
	if moderator.Response != "ok" {
		t.Fatalf("moderator edit response=%v, want ok", moderator)
	}
	new_post := route.Api_bbs_w_edit_post(tool.Config{IP: author, Session: &emptySession{}}, board, "", "", "new title", "new body", "", "", "")
	if new_post.Response != "ok" {
		t.Fatalf("moderator edit incorrectly reset owner's board cooldown: response=%v data=%v", new_post.Response, new_post.Data)
	}
	new_code := new_post.Data
	if new_code == "" {
		t.Fatalf("new post code = %v, want non-empty string", new_post.Data)
	}
	if _, exists := tool.Get_bbs_data_value(db, board, new_code, tool.Bbs_post_creation_time_name); !exists {
		t.Fatalf("new top-level post did not persist immutable creation metadata")
	}
	read := route.Api_bbs_w(tool.Config{IP: "admin_ip", Session: &emptySession{}}, board, new_code)
	read_data := read.Data
	if read.Response != tool.Api_status_ok || read_data == nil {
		t.Fatalf("post read response=%v", read.Response)
	}
	if _, visible := read_data[tool.Bbs_post_creation_time_name]; visible {
		t.Fatalf("internal creation metadata leaked through Api_bbs_w: %q", tool.Bbs_post_creation_time_name)
	}
	listing := route.Api_bbs(tool.Config{IP: "admin_ip", Session: &emptySession{}}, board, "1", "date")
	listed_posts := listing.Data
	if listing.Response != tool.Api_status_ok {
		t.Fatalf("board listing response=%v", listing.Response)
	}
	for _, listed_post := range listed_posts {
		if listed_post["set_code"] == new_code {
			if _, visible := listed_post[tool.Bbs_post_creation_time_name]; visible {
				t.Fatalf("internal creation metadata leaked through Api_bbs: %q", tool.Bbs_post_creation_time_name)
			}
			break
		}
	}
}

func Test_Bbs_slow_issue_a_thread_comment_api_does_not_reset_author(t *testing.T) {
	db := Api_slow_db(t)
	defer tool.DB_close(db)
	Seed_bbs_non_exempt(db, t, "userA")
	Seed_bbs_non_exempt(db, t, "userB")
	Bbs_slow_board_seed(db, t, "-1", 60)
	cfg := func(user string) tool.Config {
		return tool.Config{IP: user, Session: &emptySession{}}
	}

	created := route.Api_thread_bbs_post(cfg("userA"), "0", "", "topic body", "Issue A topic", "")
	if created.Response != "ok" {
		t.Fatalf("topic creation response=%v, want ok", created)
	}
	topic_num := created.Topic_num
	if topic_num == "" {
		t.Fatalf("topic_num = %v, want non-empty string", created.Topic_num)
	}
	old_wall := Walltime_at(time.Now().Add(-2 * time.Hour))
	if _, err := db.Exec(`update bbs_data set set_data = ? where set_name = 'date' and set_id = '-1' and set_code = ?`, old_wall, topic_num); err != nil {
		t.Fatalf("age topic date: %v", err)
	}
	if _, err := db.Exec(`update bbs_data set set_data = ? where set_name = 'comment_date' and set_id = ? and set_code = '1'`, old_wall, "-1-"+topic_num); err != nil {
		t.Fatalf("age initial topic comment: %v", err)
	}

	comment_b := route.Api_thread_bbs_post(cfg("userB"), topic_num, "", "comment by B", "", "")
	if comment_b.Response != "ok" {
		t.Fatalf("user B comment response=%v, want ok", comment_b)
	}
	comment_a := route.Api_thread_bbs_post(cfg("userA"), topic_num, "", "comment by A", "", "")
	if comment_a.Response != "ok" {
		t.Fatalf("user B's comment incorrectly reset user A's cooldown: response=%v data=%v", comment_a.Response, comment_a.Data)
	}
}
