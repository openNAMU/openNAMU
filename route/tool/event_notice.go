package tool

import (
	"database/sql"
	"log"
	"strconv"
	"strings"
	"time"
)

const event_notice_initialized_setting = "event_notice_initialized"
const event_notice_sender = "tool:event"

var event_notice_thresholds = []int{1, 10, 100, 1000}

func Event_notice_flag_key(kind string, count int) string {
	return "event_notice_" + kind + "_" + strconv.Itoa(count)
}

func Event_notice_language_key(kind string, count int) string {
	return Event_notice_flag_key(kind, count)
}

func Event_notice_set_flag_tx(tx DB_runner, user_name string, flag string) {
	exists := ""
	if Query_row_DB(
		tx,
		"select id from user_set where id = ? and name = ?",
		[]any{&exists},
		user_name,
		flag,
	) {
		return
	}

	Exec_DB(
		tx,
		"insert into user_set (id, name, data) values (?, ?, ?)",
		user_name,
		flag,
		"1",
	)
}

func Event_notice_send_tx(tx DB_runner, user_name string, message string, flag string) {
	exists := ""
	if Query_row_DB(
		tx,
		"select id from user_set where id = ? and name = ?",
		[]any{&exists},
		user_name,
		flag,
	) {
		return
	}

	Send_alarm_as(tx, event_notice_sender, user_name, message)
	Event_notice_set_flag_tx(tx, user_name, flag)
}

func Event_notice_send(db *sql.DB, user_name string, kind string, count int) {
	if db == nil || user_name == "" || IP_or_user(user_name) {
		return
	}
	if !Get_user_set_exists(db, user_name, "pw") || Get_user_set_data(db, user_name, "date") == "" {
		return
	}

	language_key := Event_notice_language_key(kind, count)
	message := Get_language(db, language_key, true)
	flag := Event_notice_flag_key(kind, count)
	if err := DB_transaction(db, func(tx *sql.Tx) error {
		Event_notice_send_tx(tx, user_name, message, flag)
		return nil
	}); err != nil {
		log.Printf("[EVENT NOTICE] send failed: %s %d: %v", kind, count, err)
	}
}

func Event_notice_milestone(db *sql.DB, user_name string, kind string, count int) {
	if count <= 0 {
		return
	}
	for _, threshold := range event_notice_thresholds {
		if count < threshold {
			break
		}
		Event_notice_send(db, user_name, kind, threshold)
	}
}

func Event_notice_milestone_safe(db *sql.DB, user_name string, kind string, count int) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("[EVENT NOTICE] milestone panic: %s %s %d: %v", user_name, kind, count, recovered)
		}
	}()
	Event_notice_milestone(db, user_name, kind, count)
}

func Event_notice_account_list(db *sql.DB) []string {
	user_list := []string{}
	rows := Query_DB(
		db,
		"select distinct id from user_set where name = 'pw' order by id",
	)
	defer rows.Close()

	for rows.Next() {
		user_name := ""
		if err := rows.Scan(&user_name); err != nil {
			continue
		}
		if user_name == "" || IP_or_user(user_name) {
			continue
		}
		user_list = append(user_list, user_name)
	}
	if rows.Err() != nil {
		return []string{}
	}
	return user_list
}

func Event_notice_initialize(db *sql.DB, today string) {
	if Get_setting_value_exact(db, event_notice_initialized_setting, "", "") != "" {
		return
	}

	current_date, date_err := time.Parse("2006-01-02", today)
	if date_err != nil {
		return
	}
	join_100 := current_date.AddDate(0, 0, -100).Format("2006-01-02 15:04:05")
	join_365 := current_date.AddDate(0, 0, -365).Format("2006-01-02 15:04:05")

	if err := DB_transaction(db, func(tx *sql.Tx) error {
		user_list := Event_notice_account_list(db)
		for _, user_name := range user_list {
			edit_count := 0
			Query_row_DB(
				tx,
				"select count(*) from history where ip = ?",
				[]any{&edit_count},
				user_name,
			)
			topic_count := 0
			Query_row_DB(
				tx,
				"select count(*) from bbs_data where set_name = 'comment_user_id' and set_id like '-1-%' and set_data = ?",
				[]any{&topic_count},
				user_name,
			)
			for _, threshold := range event_notice_thresholds {
				if edit_count >= threshold {
					Event_notice_set_flag_tx(tx, user_name, Event_notice_flag_key("edit", threshold))
				}
				if topic_count >= threshold {
					Event_notice_set_flag_tx(tx, user_name, Event_notice_flag_key("topic", threshold))
				}
			}

			signup_date := Get_user_set_data(db, user_name, "date")
			if signup_date != "" {
				if strings.Compare(signup_date, join_100) <= 0 {
					Event_notice_set_flag_tx(tx, user_name, Event_notice_flag_key("join", 100))
				}
				if strings.Compare(signup_date, join_365) <= 0 {
					Event_notice_set_flag_tx(tx, user_name, Event_notice_flag_key("join", 365))
				}
			}
		}

		setting := ""
		if !Query_row_DB(
			tx,
			"select data from other where name = ? and coverage = ?",
			[]any{&setting},
			event_notice_initialized_setting,
			"",
		) {
			Exec_DB(
				tx,
				"insert into other (name, data, coverage) values (?, ?, ?)",
				event_notice_initialized_setting,
				"1",
				"",
			)
		}
		return nil
	}); err != nil {
		log.Printf("[EVENT NOTICE] initialize failed: %v", err)
	}
}

func Maintenance_event_notice(db *sql.DB, today string) error {
	Event_notice_initialize(db, today)

	current_date, err := time.Parse("2006-01-02", today)
	if err != nil {
		return err
	}

	join_targets := map[string]int{
		current_date.AddDate(0, 0, -100).Format("2006-01-02"): 100,
		current_date.AddDate(0, 0, -365).Format("2006-01-02"): 365,
	}
	user_list := Event_notice_account_list(db)
	for _, user_name := range user_list {
		signup_date := Get_user_set_data(db, user_name, "date")
		for prefix, days := range join_targets {
			if strings.HasPrefix(signup_date, prefix) {
				Event_notice_send(db, user_name, "join", days)
			}
		}

		edit_count := 0
		Query_row_DB(
			db,
			"select count(*) from history where ip = ?",
			[]any{&edit_count},
			user_name,
		)
		Event_notice_milestone(db, user_name, "edit", edit_count)

		topic_count := 0
		Query_row_DB(
			db,
			"select count(*) from bbs_data where set_name = 'comment_user_id' and set_id like '-1-%' and set_data = ?",
			[]any{&topic_count},
			user_name,
		)
		Event_notice_milestone(db, user_name, "topic", topic_count)
	}

	return nil
}
