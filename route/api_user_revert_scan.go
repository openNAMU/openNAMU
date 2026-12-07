package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

// User_revert_row is one document targeted by the bulk revert tool.
type User_revert_row struct {
	Title       string
	Current_rev string
	Target_rev  string
	Edit_count  int
	Last_editor string
	Reason      string
	Conflict    bool
	Deleted     bool
	Acl_denied  bool
	Hidden      bool
	Created     bool
	Same        bool
}

// User_revert_scan_result is the shared result of the preview and run scan.
type User_revert_scan_result struct {
	Rows   []User_revert_row
	Total  int
	More   bool
	Cursor string
}

// User_revert_scan builds the target list of the bulk revert for one batch.
// It never writes to the database.
func User_revert_scan(db *sql.DB, config tool.Config, options User_revert_options, want int) (User_revert_scan_result, *tool.Api_error) {
	return_data := User_revert_scan_result{Rows: []User_revert_row{}}

	query := "select title, id, coalesce(type, '') from history where ip = ?"
	args := []any{options.User}
	if !options.All_time {
		query += " and date >= ? and date <= ?"
		args = append(args, options.Since, options.Until)
	}
	query += " order by title asc, id + 0 asc"

	rows, err := db.Query(tool.DB_change(query), args...)
	if err != nil {
		return return_data, tool.Api_error_general("history query")
	}
	defer rows.Close()

	type user_revision struct {
		id   string
		kind string
	}
	titles := []string{}
	revisions := map[string][]user_revision{}
	for rows.Next() {
		var title, revision, kind string
		if err := rows.Scan(&title, &revision, &kind); err != nil {
			return return_data, tool.Api_error_general("history query")
		}
		if !User_revert_title_match(title, options) || !User_revert_type_match(kind, options) {
			continue
		}
		if _, exist := revisions[title]; !exist {
			titles = append(titles, title)
		}
		revisions[title] = append(revisions[title], user_revision{id: revision, kind: kind})
	}
	if err := rows.Err(); err != nil {
		return return_data, tool.Api_error_general("history query")
	}

	hidel := tool.Check_permission(db, "hidel", config.IP)
	processed := 0
	for _, title := range titles {
		if options.Cursor != "" && title <= options.Cursor {
			continue
		}
		return_data.Total++
		if processed >= want {
			return_data.More = true
			continue
		}

		user_revisions := revisions[title]
		row, reason := User_revert_row_make(db, config, options, title, user_revisions[0].id, user_revisions[len(user_revisions)-1].id, len(user_revisions), hidel)
		row.Reason = reason
		return_data.Rows = append(return_data.Rows, row)
		return_data.Cursor = title
		processed++
	}

	return return_data, nil
}

// User_revert_title_match applies the document name filters of the options.
func User_revert_title_match(title string, options User_revert_options) bool {
	if options.OnlyDoc != "" && title != options.OnlyDoc {
		return false
	}
	for _, prefix := range options.ExcludePrefix {
		if strings.HasPrefix(title, prefix) {
			return false
		}
	}
	if len(options.Prefix) > 0 {
		matched := false
		for _, prefix := range options.Prefix {
			if strings.HasPrefix(title, prefix) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	return true
}

// User_revert_type_match applies the edit type filter of the options.
func User_revert_type_match(kind string, options User_revert_options) bool {
	if len(options.Types) == 0 {
		return true
	}
	if kind == "" || kind == "normal" {
		kind = "edit"
	}
	for _, item := range options.Types {
		if item == kind {
			return true
		}
	}

	return false
}

// User_revert_row_make evaluates one document without changing it.
func User_revert_row_make(db *sql.DB, config tool.Config, options User_revert_options, title string, first_rev string, last_rev string, edit_count int, hidel bool) (User_revert_row, string) {
	row := User_revert_row{
		Title:       title,
		Current_rev: tool.Get_document_revision(db, title),
		Edit_count:  edit_count,
		Last_editor: User_revert_last_editor(db, title),
	}

	target_rev := ""
	switch options.Mode {
	case "before_last":
		target_rev = User_revert_revision_before(db, title, last_rev)
	case "keep_latest":
		if row.Current_rev == last_rev {
			target_rev = User_revert_revision_before(db, title, last_rev)
		} else {
			row.Conflict = true
		}
	default:
		target_rev = User_revert_revision_before(db, title, first_rev)
	}
	row.Target_rev = target_rev
	row.Deleted = !User_revert_doc_exists(db, title)
	row.Created = target_rev == "" && !row.Deleted
	row.Same = !row.Deleted && target_rev != "" && User_revert_same_content(db, title, target_rev)

	if !row.Conflict {
		row.Conflict = User_revert_conflict_check(db, title, last_rev, options.User)
	}
	row.Acl_denied = !tool.Check_acl(db, title, "", "document_edit", config.IP)
	row.Hidden = !User_revert_hidden_check(db, title, first_rev, last_rev, target_rev, options.IncludeHidden, hidel)

	return row, User_revert_skip_reason(row, options)
}

// User_revert_skip_reason returns the preview label and the execution decision.
func User_revert_skip_reason(row User_revert_row, options User_revert_options) string {
	if row.Hidden {
		return "hidden"
	}
	if row.Created {
		return "created"
	}
	if row.Conflict && options.Conflict != "force" {
		return "conflict"
	}
	if row.Deleted && options.Deleted != "restore" {
		return "deleted"
	}
	if row.Same {
		return "same"
	}
	if row.Acl_denied {
		if options.Acl_denied == "stop" {
			return "acl stop"
		}
		return "acl"
	}

	return ""
}

// User_revert_revision_before finds the revision right before rev, "" if none.
func User_revert_revision_before(db *sql.DB, title string, rev string) string {
	revision := ""
	tool.QueryRow_DB(
		db,
		"select id from history where title = ? and id + 0 < ? + 0 order by id + 0 desc limit 1",
		[]any{&revision},
		title,
		rev,
	)

	return revision
}

// User_revert_last_editor returns the author of the latest revision.
func User_revert_last_editor(db *sql.DB, title string) string {
	editor := ""
	tool.QueryRow_DB(
		db,
		"select ip from history where title = ? order by id + 0 desc limit 1",
		[]any{&editor},
		title,
	)

	return editor
}

// User_revert_conflict_check reports edits by other users after rev.
func User_revert_conflict_check(db *sql.DB, title string, rev string, user string) bool {
	count := 0
	tool.QueryRow_DB(
		db,
		"select count(*) from history where title = ? and id + 0 > ? + 0 and ip <> ?",
		[]any{&count},
		title,
		rev,
		user,
	)

	return count > 0
}

// User_revert_doc_exists reports whether the document has current content.
func User_revert_doc_exists(db *sql.DB, title string) bool {
	count := 0
	tool.QueryRow_DB(
		db,
		"select count(*) from data where title = ?",
		[]any{&count},
		title,
	)

	return count > 0
}

// User_revert_hidden_check reports whether hidden revisions may be reverted.
// Hidden user revisions are excluded unless the operator both asked to include
// them and holds the hidel permission; a hidden target revision always needs it.
func User_revert_hidden_check(db *sql.DB, title string, first_rev string, last_rev string, target_rev string, include_hidden bool, hidel bool) bool {
	if target_rev != "" && tool.Get_history_hide(db, title, target_rev) != "" && !hidel {
		return false
	}
	if include_hidden && hidel {
		return true
	}
	if tool.Get_history_hide(db, title, first_rev) == "" && tool.Get_history_hide(db, title, last_rev) == "" {
		return true
	}

	return false
}

// User_revert_same_content reports whether the document already has the
// content of the target revision, so the run can skip a no-op revert.
func User_revert_same_content(db *sql.DB, title string, target_rev string) bool {
	content, _, exists := tool.Get_history_content(db, title, target_rev)
	if !exists {
		return false
	}
	current, current_exists := tool.Get_data_content(db, title)

	return current_exists && current == content
}
