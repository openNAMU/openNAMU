package test

import (
	"testing"

	"opennamu/route/tool"
)

func Test_db_shared_pool_and_legacy_contract(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	shared_first := tool.DB_shared_connect()
	shared_second := tool.DB_shared_connect()
	if shared_first != shared_second {
		t.Fatalf("DB_shared_connect returned different handles for the same database")
	}
	if shared_first.Stats().MaxOpenConnections != 32 {
		t.Fatalf("shared pool MaxOpenConnections = %d, want 32", shared_first.Stats().MaxOpenConnections)
	}
	tool.DB_close(shared_second)
	if err := shared_first.Ping(); err != nil {
		t.Fatalf("DB_close closed shared pool: %v", err)
	}

	legacy_first := tool.DB_connect()
	legacy_second := tool.DB_connect()
	if legacy_first == legacy_second {
		t.Fatalf("legacy DB_connect should return independent handles")
	}
	if legacy_first == shared_first {
		t.Fatalf("legacy DB_connect must not return the shared pool")
	}
	if err := legacy_first.Close(); err != nil {
		t.Fatalf("close legacy handle: %v", err)
	}
	if err := legacy_first.Ping(); err == nil {
		t.Fatalf("closed legacy handle unexpectedly usable")
	}
	if err := legacy_second.Ping(); err != nil {
		t.Fatalf("closing one legacy handle broke another: %v", err)
	}
	if err := legacy_second.Close(); err != nil {
		t.Fatalf("close second legacy handle: %v", err)
	}

	index_count := 0
	if err := db.QueryRow("select count(*) from sqlite_master where type = 'index' and name in ('other_name_coverage_index', 'alist_name_acl_index')").Scan(&index_count); err != nil {
		t.Fatalf("query index list: %v", err)
	}
	if index_count != 2 {
		t.Fatalf("new lookup indexes missing: count=%d", index_count)
	}
}

func Test_run_safe_goroutine_recovers_panic(t *testing.T) {
	tool.Run_safe_goroutine("test_panic", func() {
		panic("expected panic")
	})
}
