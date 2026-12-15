package tool

import (
	"database/sql"
	"strings"
	"time"
)

const Edit_request_keep_days_setting = "edit_request_keep_days"

var edit_request_pending_keys = []string{
	"edit_request_data",
	"edit_request_user",
	"edit_request_date",
	"edit_request_send",
	"edit_request_leng",
	"edit_request_doing",
}

var edit_request_result_keys = []string{
	"edit_request_result",
	"edit_request_result_date",
	"edit_request_result_reason",
	"edit_request_result_reviewer",
	"edit_request_result_requester",
}

type Edit_request_data struct {
	Doc_name string
	Base_rev string
	Data     string
	User     string
	Date     string
	Send     string
	Leng     string
}

func Edit_request_is_stale(db *sql.DB, request Edit_request_data) bool {
	return Get_document_revision(db, request.Doc_name) != request.Base_rev
}

func Edit_request_discard(db *sql.DB, request Edit_request_data) {
	Edit_request_delete_pending(db, request.Doc_name)
	Edit_request_result_save(db, request.Doc_name, "discarded", "revision changed", "", request.User, Get_time())
}

func Edit_request_pending_exists(db *sql.DB, doc_name string) bool {
	request, exists := Edit_request_get(db, doc_name)
	if !exists {
		return false
	}
	if Edit_request_is_stale(db, request) {
		Edit_request_discard(db, request)
		return false
	}
	return true
}

func Edit_request_value(db *sql.DB, doc_name string, base_rev string, set_name string) string {
	value := ""
	Query_row_DB(
		db,
		"select set_data from data_set where doc_name = ? and doc_rev = ? and set_name = ? limit 1",
		[]any{&value},
		doc_name,
		base_rev,
		set_name,
	)
	return value
}

func Edit_request_get(db *sql.DB, doc_name string) (Edit_request_data, bool) {
	request := Edit_request_data{Doc_name: doc_name}

	base_rev := ""
	exists := Query_row_DB(
		db,
		"select doc_rev from data_set where doc_name = ? and set_name = 'edit_request_data' limit 1",
		[]any{&base_rev},
		doc_name,
	)
	if !exists {
		return request, false
	}

	request.Base_rev = base_rev
	request.Data = Edit_request_value(db, doc_name, base_rev, "edit_request_data")
	request.User = Edit_request_value(db, doc_name, base_rev, "edit_request_user")
	request.Date = Edit_request_value(db, doc_name, base_rev, "edit_request_date")
	request.Send = Edit_request_value(db, doc_name, base_rev, "edit_request_send")
	request.Leng = Edit_request_value(db, doc_name, base_rev, "edit_request_leng")

	return request, true
}

func Edit_request_delete_keys(db *sql.DB, doc_name string, keys []string) {
	for _, key := range keys {
		Exec_DB(
			db,
			"delete from data_set where doc_name = ? and set_name = ?",
			doc_name,
			key,
		)
	}
}

func Edit_request_delete_pending(db *sql.DB, doc_name string) {
	Edit_request_delete_keys(db, doc_name, edit_request_pending_keys)
}

func Edit_request_save(db *sql.DB, doc_name string, base_rev string, data string, user string, date string, send string, leng string) error {
	return DB_transaction(db, func(tx *sql.Tx) error {
		for _, key := range edit_request_pending_keys {
			if _, err := tx.Exec(DB_change("delete from data_set where doc_name = ? and set_name = ?"), doc_name, key); err != nil {
				return err
			}
		}

		values := map[string]string{
			"edit_request_data":  data,
			"edit_request_user":  user,
			"edit_request_date":  date,
			"edit_request_send":  send,
			"edit_request_leng":  leng,
			"edit_request_doing": date,
		}
		for _, key := range edit_request_pending_keys {
			if _, err := tx.Exec(
				DB_change("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, ?, ?, ?)"),
				doc_name,
				base_rev,
				key,
				values[key],
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func Edit_request_result_save(db *sql.DB, doc_name string, result string, reason string, reviewer string, requester string, date string) error {
	return DB_transaction(db, func(tx *sql.Tx) error {
		for _, key := range edit_request_result_keys {
			if _, err := tx.Exec(DB_change("delete from data_set where doc_name = ? and set_name = ?"), doc_name, key); err != nil {
				return err
			}
		}
		values := map[string]string{
			"edit_request_result":           result,
			"edit_request_result_date":      date,
			"edit_request_result_reason":    reason,
			"edit_request_result_reviewer":  reviewer,
			"edit_request_result_requester": requester,
		}
		for _, key := range edit_request_result_keys {
			if _, err := tx.Exec(
				DB_change("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', ?, ?)"),
				doc_name,
				key,
				values[key],
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func Edit_request_result_get(db *sql.DB, doc_name string) (string, string, string, string, string, bool) {
	result := Edit_request_value(db, doc_name, "", "edit_request_result")
	if result == "" {
		return "", "", "", "", "", false
	}
	return result,
		Edit_request_value(db, doc_name, "", "edit_request_result_date"),
		Edit_request_value(db, doc_name, "", "edit_request_result_reason"),
		Edit_request_value(db, doc_name, "", "edit_request_result_reviewer"),
		Edit_request_value(db, doc_name, "", "edit_request_result_requester"),
		true
}

func Edit_request_list(db *sql.DB) []Edit_request_data {
	rows := Query_DB(
		db,
		"select doc_name from data_set where set_name = 'edit_request_data' order by doc_name",
	)
	defer rows.Close()

	requests := []Edit_request_data{}
	for rows.Next() {
		doc_name := ""
		if rows.Scan(&doc_name) != nil {
			continue
		}
		request, ok := Edit_request_get(db, doc_name)
		if !ok {
			continue
		}
		if Edit_request_is_stale(db, request) {
			Edit_request_discard(db, request)
			continue
		}
		requests = append(requests, request)
	}
	return requests
}

func Edit_request_keep_days(db *sql.DB) int {
	days := Str_to_int(Get_setting_value(db, Edit_request_keep_days_setting, "", "30"))
	if days < 1 {
		days = 30
	}
	if days > 3650 {
		days = 3650
	}
	return days
}

func Edit_request_cleanup(db *sql.DB) (int, error) {
	cutoff := time.Now().AddDate(0, 0, -Edit_request_keep_days(db)).Format("2006-01-02 15:04:05")
	removed := 0

	rows := Query_DB(
		db,
		"select doc_name from data_set where set_name = 'edit_request_date' and set_data < ?",
		cutoff,
	)
	docs := []string{}
	for rows.Next() {
		doc_name := ""
		if rows.Scan(&doc_name) == nil && strings.TrimSpace(doc_name) != "" {
			docs = append(docs, doc_name)
		}
	}
	rows.Close()

	for _, doc_name := range docs {
		Edit_request_delete_pending(db, doc_name)
		removed++
	}

	result_rows := Query_DB(
		db,
		"select doc_name from data_set where set_name = 'edit_request_result_date' and set_data < ?",
		cutoff,
	)
	result_docs := []string{}
	for result_rows.Next() {
		doc_name := ""
		if result_rows.Scan(&doc_name) == nil && strings.TrimSpace(doc_name) != "" {
			result_docs = append(result_docs, doc_name)
		}
	}
	result_rows.Close()

	for _, doc_name := range result_docs {
		Edit_request_delete_keys(db, doc_name, edit_request_result_keys)
	}

	return removed, nil
}
