package route

import (
	"database/sql"

	"opennamu/route/tool"
)

func Setting_save_value(db tool.DB_runner, name string, coverage string, data string) {
	if sql_db, ok := db.(*sql.DB); ok {
		if err := tool.DB_transaction(sql_db, func(tx *sql.Tx) error {
			Setting_save_value(tx, name, coverage, data)
			return nil
		}); err != nil {
			panic(err)
		}
		return
	}

	// 이전 버전에서 같은 (name, coverage) 행이 중복으로 남은 경우가 있어
	// 저장 시 하나만 남도록 정리한다.
	tool.Exec_DB(
		db,
		"delete from other where name = ? and coverage = ?",
		name,
		coverage,
	)
	tool.Exec_DB(
		db,
		"insert into other (name, data, coverage) values (?, ?, ?)",
		name,
		data,
		coverage,
	)
}

func Setting_save_fields(db tool.DB_runner, fields []setting_field, form map[string]string) {
	for _, field := range fields {
		value, exists := form[field.name]
		if !exists {
			value = field.default_value
		}
		Setting_save_value(db, field.name, "", value)
	}
}
