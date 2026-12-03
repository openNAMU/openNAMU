package tool

import (
	"database/sql"
	"sync"
)

var notice_id_mutex sync.Mutex

func Send_alarm(db DB_runner, from string, target string, data string) {
	if from == target || target == "" {
		return
	}
	Send_alarm_as(db, from, target, data)
}

// Send_alarm_as stores a notice with an explicit sender label. Unlike
// Send_alarm it does not skip when the label happens to match the recipient,
// so callers that send on behalf of a group (for example a document
// notification labeled "admin") can reuse the same storage path.
func Send_alarm_as(db DB_runner, display string, target string, data string) {
	if target == "" {
		return
	}
	if sql_db, ok := db.(*sql.DB); ok {
		if err := DB_transaction(sql_db, func(tx *sql.Tx) error {
			Send_alarm_as(tx, display, target, data)
			return nil
		}); err != nil {
			panic(err)
		}
		return
	}

	if display != "" {
		data = display + " | " + data
	}

	now_time := Get_time()

	notice_id_mutex.Lock()
	defer notice_id_mutex.Unlock()

	Exec_DB(
		db,
		"update other set data = data where name = 'ver'",
	)

	count := "1"
	QueryRow_DB(
		db,
		"select id from user_notice where name = ? order by id + 0 desc limit 1",
		[]any{&count},
		target,
	)

	count_int := Str_to_int(count)
	count_int += 1

	Exec_DB(
		db,
		"insert into user_notice (id, name, data, date, readme) values (?, ?, ?, ?, '')",
		count_int, target, data, now_time,
	)
}
