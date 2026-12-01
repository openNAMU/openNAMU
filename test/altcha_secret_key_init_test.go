package test

import (
	"database/sql"
	"testing"

	"opennamu/route/tool"
)

func altcha_secret_values(t *testing.T, db *sql.DB) []string {
	t.Helper()

	rows, err := db.Query("select coalesce(data, '') from other where name = 'altcha_sec_re' and coverage = ''")
	if err != nil {
		t.Fatalf("read altcha key rows: %v", err)
	}
	defer rows.Close()

	values := []string{}
	for rows.Next() {
		value := ""
		if err := rows.Scan(&value); err != nil {
			t.Fatalf("scan altcha key: %v", err)
		}
		values = append(values, value)
	}

	return values
}

func Test_Init_altcha_secret_key_generates_when_missing(t *testing.T) {
	db := audit_setup(t, "sqlite")

	tool.Init_altcha_secret_key(db)

	values := altcha_secret_values(t, db)
	if len(values) != 1 {
		t.Fatalf("altcha key rows = %d, want 1", len(values))
	}
	if len(values[0]) != 128 {
		t.Fatalf("altcha key length = %d, want 128", len(values[0]))
	}
}

func Test_Init_altcha_secret_key_fills_blank_value(t *testing.T) {
	db := audit_setup(t, "sqlite")

	if _, err := db.Exec("insert into other (name, data, coverage) values ('altcha_sec_re', '   ', '')"); err != nil {
		t.Fatalf("seed blank altcha key: %v", err)
	}

	tool.Init_altcha_secret_key(db)

	values := altcha_secret_values(t, db)
	if len(values) != 1 {
		t.Fatalf("altcha key rows = %d, want 1", len(values))
	}
	if len(values[0]) != 128 {
		t.Fatalf("blank altcha key was not replaced: %q", values[0])
	}
}

func Test_Init_altcha_secret_key_keeps_existing_value(t *testing.T) {
	db := audit_setup(t, "sqlite")

	existing := "existing-altcha-secret"
	if _, err := db.Exec("insert into other (name, data, coverage) values ('altcha_sec_re', ?, '')", existing); err != nil {
		t.Fatalf("seed altcha key: %v", err)
	}

	tool.Init_altcha_secret_key(db)

	values := altcha_secret_values(t, db)
	if len(values) != 1 || values[0] != existing {
		t.Fatalf("existing altcha key changed: %v", values)
	}
}

func Test_Init_altcha_secret_key_ignores_non_global_rows(t *testing.T) {
	db := audit_setup(t, "sqlite")

	// coverage가 있는 행은 전역 설정이 아니므로 건드리지 않는다.
	if _, err := db.Exec("insert into other (name, data, coverage) values ('altcha_sec_re', '', 'skin')"); err != nil {
		t.Fatalf("seed coverage altcha key: %v", err)
	}

	tool.Init_altcha_secret_key(db)

	covered := ""
	if err := db.QueryRow("select coalesce(data, '') from other where name = 'altcha_sec_re' and coverage = 'skin'").Scan(&covered); err != nil {
		t.Fatalf("read covered altcha key: %v", err)
	}
	if covered != "" {
		t.Fatalf("covered altcha key changed: %q", covered)
	}

	values := altcha_secret_values(t, db)
	if len(values) != 1 || len(values[0]) != 128 {
		t.Fatalf("global altcha key not generated: %v", values)
	}
}
