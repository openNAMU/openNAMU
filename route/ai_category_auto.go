package route

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"opennamu/route/tool"
)

const (
	// Deliberately slow defaults: one document per cycle, with long pauses, so
	// background classification stays a low-priority maintenance task.
	ai_category_auto_batch_size    = 1
	ai_category_auto_add_limit     = 2
	ai_category_auto_scan_limit    = 500
	ai_category_auto_start_delay   = 10 * time.Minute
	ai_category_auto_idle_pause    = 30 * time.Minute
	ai_category_auto_active_pause  = 10 * time.Minute
	ai_category_auto_retry_pause   = time.Hour
	ai_category_auto_checked_name  = "ai_category_checked"
	ai_category_auto_history_actor = "tool:ai_category"
)

// Start_ai_category_auto starts the optional background classifier. It uses its
// own lock and goroutine so Ollama calls never block backups, maintenance, or
// request handling.
func Start_ai_category_auto() {
	state_dir, err := tool.Auto_state_dir()
	if err != nil {
		log.Printf("[AI CATEGORY] state path failed: %v", err)
		return
	}

	go ai_category_auto_loop(state_dir)
}

func ai_category_auto_loop(state_dir string) {
	lock_path := filepath.Join(state_dir, ".opennamu_ai_category_lock")

	// Do not compete with startup work. The first automatic cycle is intentionally
	// delayed even when the setting is already enabled.
	time.Sleep(ai_category_auto_start_delay)

	for {
		enabled := false
		processed := 0

		run_err := tool.Run_auto_scheduled_task(func() error {
			db := tool.DB_connect()
			defer tool.DB_close(db)

			enabled = Ai_enabled(db) && Ai_category_auto_enabled(db)
			if !enabled || Ai_provider(db) != "ollama" {
				return nil
			}

			lock, lock_err := tool.Acquire_auto_maintenance_lock(lock_path)
			if lock_err != nil {
				return nil
			}
			defer lock.Release()

			var batch_err error
			processed, batch_err = Ai_category_auto_batch(db)
			return batch_err
		})
		if enabled && run_err != nil {
			log.Printf("[AI CATEGORY] background classification failed: %v", run_err)
		}

		switch {
		case !enabled:
			time.Sleep(ai_category_auto_idle_pause)
		case run_err != nil:
			time.Sleep(ai_category_auto_retry_pause)
		case processed > 0:
			time.Sleep(ai_category_auto_active_pause)
		default:
			time.Sleep(ai_category_auto_idle_pause)
		}
	}
}

func Ai_category_auto_enabled(db *sql.DB) bool {
	if db == nil {
		return false
	}
	return tool.Get_setting_value_exact(db, "ai_category_auto", "", "") != ""
}

func Ai_category_auto_batch(db *sql.DB) (int, error) {
	return Ai_category_auto_batch_at(db, ollama_default_url)
}

// Ai_category_auto_batch_at processes a small number of documents without
// categories. The URL is explicit so tests can use a local fake Ollama server.
func Ai_category_auto_batch_at(db *sql.DB, ollama_url string) (int, error) {
	if db == nil || !Ai_enabled(db) || !Ai_category_auto_enabled(db) || Ai_provider(db) != "ollama" {
		return 0, nil
	}

	documents := Ai_category_auto_candidates(db, ai_category_auto_batch_size)
	processed := 0
	for _, doc_name := range documents {
		raw_data, exists := tool.Get_data_content(db, doc_name)
		if !exists {
			continue
		}

		revision := tool.Get_history_last_revision(db, doc_name)
		if strings.TrimSpace(raw_data) == "" {
			if err := Ai_category_auto_mark_checked(db, doc_name, revision); err != nil {
				return processed, err
			}
			processed++
			continue
		}

		candidates := Category_ai_candidates(db, doc_name)
		if len(candidates) == 0 {
			if err := Ai_category_auto_mark_checked(db, doc_name, revision); err != nil {
				return processed, err
			}
			processed++
			continue
		}

		suggestions, error_code := Category_ai_classify(db, doc_name, raw_data, candidates, ollama_url)
		if error_code != "" {
			if error_code == "no categories" {
				if err := Ai_category_auto_mark_checked(db, doc_name, revision); err != nil {
					return processed, err
				}
				processed++
				continue
			}
			return processed, fmt.Errorf("classify %q: %s", doc_name, error_code)
		}

		if len(suggestions) == 0 {
			if err := Ai_category_auto_mark_checked(db, doc_name, revision); err != nil {
				return processed, err
			}
			processed++
			continue
		}

		applied, err := Ai_category_auto_apply(db, doc_name, revision, suggestions)
		if err != nil {
			return processed, err
		}
		if applied {
			processed++
		}
	}

	return processed, nil
}

// Ai_category_auto_candidates scans the existing no-category list and skips
// documents already attempted for their current revision.
func Ai_category_auto_candidates(db *sql.DB, limit int) []string {
	candidates := []string{}
	if db == nil || limit <= 0 {
		return candidates
	}

	for offset := 0; offset < ai_category_auto_scan_limit && len(candidates) < limit; offset += 50 {
		page_docs := []string{}
		rows := tool.Get_no_category_document_rows(db, offset)
		for rows.Next() {
			doc_name := ""
			if err := rows.Scan(&doc_name); err == nil {
				page_docs = append(page_docs, doc_name)
			}
		}
		rows.Close()
		if len(page_docs) == 0 {
			break
		}

		revisions := Ai_category_auto_revisions(db, page_docs)
		checked := Ai_category_auto_checked_map(db, page_docs, revisions)
		for _, doc_name := range page_docs {
			if checked[doc_name+"\x00"+revisions[doc_name]] {
				continue
			}
			candidates = append(candidates, doc_name)
			if len(candidates) == limit {
				break
			}
		}
		if len(page_docs) < 50 {
			break
		}
	}

	return candidates
}

func Ai_category_auto_revisions(db *sql.DB, doc_names []string) map[string]string {
	revisions := map[string]string{}
	if db == nil || len(doc_names) == 0 {
		return revisions
	}

	placeholders := make([]string, 0, len(doc_names))
	args := make([]any, 0, len(doc_names))
	for _, doc_name := range doc_names {
		placeholders = append(placeholders, "?")
		args = append(args, doc_name)
	}
	rows := tool.Query_DB(
		db,
		"select d.title, coalesce((select h.id from history h where h.title = d.title order by h.date desc limit 1), '') from data d where d.title in ("+strings.Join(placeholders, ",")+")",
		args...,
	)
	defer rows.Close()
	for rows.Next() {
		doc_name := ""
		revision := ""
		if err := rows.Scan(&doc_name, &revision); err == nil {
			revisions[doc_name] = revision
		}
	}
	return revisions
}

func Ai_category_auto_checked_map(db *sql.DB, doc_names []string, revisions map[string]string) map[string]bool {
	checked := map[string]bool{}
	if db == nil || len(doc_names) == 0 {
		return checked
	}

	placeholders := make([]string, 0, len(doc_names))
	args := make([]any, 0, len(doc_names)+1)
	args = append(args, ai_category_auto_checked_name)
	for _, doc_name := range doc_names {
		placeholders = append(placeholders, "?")
		args = append(args, doc_name)
	}
	rows := tool.Query_DB(
		db,
		"select doc_name, doc_rev from data_set where set_name = ? and doc_name in ("+strings.Join(placeholders, ",")+")",
		args...,
	)
	defer rows.Close()
	for rows.Next() {
		doc_name := ""
		revision := ""
		if err := rows.Scan(&doc_name, &revision); err == nil {
			checked[doc_name+"\x00"+revision] = true
		}
	}
	return checked
}

func Ai_category_auto_checked(db *sql.DB, doc_name string, revision string) bool {
	count := 0
	tool.QueryRow_DB(
		db,
		"select count(*) from data_set where doc_name = ? and set_name = ? and doc_rev = ?",
		[]any{&count},
		doc_name,
		ai_category_auto_checked_name,
		revision,
	)
	return count > 0
}

func Ai_category_auto_mark_checked(db *sql.DB, doc_name string, revision string) error {
	return tool.DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			tool.DB_change("delete from data_set where doc_name = ? and set_name = ?"),
			doc_name,
			ai_category_auto_checked_name,
		); err != nil {
			return err
		}
		_, err := tx.Exec(
			tool.DB_change("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, ?, ?, ?)"),
			doc_name,
			revision,
			ai_category_auto_checked_name,
			tool.Get_time(),
		)
		return err
	})
}

// Ai_category_auto_apply adds at most two validated categories. It refuses to
// write if the document changed or already gained a category while the model
// was running.
func Ai_category_auto_apply(db *sql.DB, doc_name string, expected_revision string, suggestions []Category_suggestion) (bool, error) {
	if len(suggestions) > ai_category_auto_add_limit {
		suggestions = suggestions[:ai_category_auto_add_limit]
	}
	if len(suggestions) == 0 {
		return false, nil
	}

	history_send := tool.Get_language(db, "category", true) + " " +
		tool.Get_language(db, "add", true) + ": "
	applied := false

	err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		current_revision := ""
		if err := tx.QueryRow(
			tool.DB_change("select id from history where title = ? order by date desc limit 1"),
			doc_name,
		).Scan(&current_revision); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if current_revision != expected_revision {
			return nil
		}

		existing_count := 0
		if err := tx.QueryRow(
			tool.DB_change("select count(*) from back where link = ? and type in ('cat', 'cat_manual')"),
			doc_name,
		).Scan(&existing_count); err != nil {
			return err
		}
		if existing_count > 0 {
			return nil
		}

		document_data := ""
		if err := tx.QueryRow(
			tool.DB_change("select data from data where title = ?"),
			doc_name,
		).Scan(&document_data); err != nil {
			return err
		}

		added := []string{}
		for _, suggestion := range suggestions {
			exists := 0
			if err := tx.QueryRow(
				tool.DB_change("select 1 from back where link = ? and title = ? and type = 'cat_manual' limit 1"),
				doc_name,
				suggestion.Name,
			).Scan(&exists); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if exists > 0 {
				continue
			}
			if _, err := tx.Exec(
				tool.DB_change("insert into back (link, title, type, data) values (?, ?, 'cat_manual', '')"),
				doc_name,
				suggestion.Name,
			); err != nil {
				return err
			}
			added = append(added, suggestion.Label)
		}
		if len(added) == 0 {
			return nil
		}

		tool.Do_add_history(
			tx,
			doc_name,
			document_data,
			tool.Get_time(),
			ai_category_auto_history_actor,
			history_send+strings.Join(added, ", "),
			"0",
			"",
			"",
		)
		applied = true
		return nil
	})

	return applied, err
}
