package tool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	sqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
	_ "turso.tech/database/tursogo"
)

var db_set = map[string]string{}

var (
	keeperMutex sync.Mutex
	keeperDB    *sql.DB
	keeperConn  *sql.Conn
	keeperKey   string
)

var (
	shared_db_mutex sync.Mutex
	shared_db_pool  *sql.DB
	shared_db_key   string
)

const (
	busyRetryDelay = 10 * time.Millisecond
	busyRetryMax   = 10

	db_pool_max_open_conns = 32
	db_pool_max_idle_conns = 4
	db_pool_conn_lifetime  = 30 * time.Minute
)

var busyRetryMaxWait = 30 * time.Second

func Busy_retryable(err error) bool {
	if err == nil {
		return false
	}
	var e *sqlite.Error
	if errors.As(err, &e) {
		return e.Code() == sqlite3.SQLITE_BUSY
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "snapshot") {
		return false
	}
	return strings.Contains(msg, "database is locked")
}

type DB_runner interface {
	Prepare(string) (*sql.Stmt, error)
}

type db_direct_runner interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func DB_transaction(db *sql.DB, callback func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if err := callback(tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	committed = true
	return nil
}

func DB_transaction_retryable(err error) bool {
	if err == nil {
		return false
	}
	var mysql_error *mysql.MySQLError
	if errors.As(err, &mysql_error) {

		return mysql_error.Number == 1205 || mysql_error.Number == 1213
	}
	var sqlite_error *sqlite.Error
	if errors.As(err, &sqlite_error) {
		return sqlite_error.Code() == sqlite3.SQLITE_BUSY || sqlite_error.Code() == sqlite3.SQLITE_BUSY_SNAPSHOT
	}
	return Busy_retryable(err)
}

func DB_transaction_retry(db *sql.DB, callback func(*sql.Tx) error) error {
	return DB_transaction_retry_with_begin(func() (*sql.Tx, error) { return db.Begin() }, callback)
}

func DB_transaction_retry_conn(conn *sql.Conn, callback func(*sql.Tx) error) error {
	return DB_transaction_retry_with_begin(func() (*sql.Tx, error) {
		return conn.BeginTx(context.Background(), nil)
	}, callback)
}

func DB_transaction_retry_with_begin(begin_transaction func() (*sql.Tx, error), callback func(*sql.Tx) error) error {
	start := time.Now()
	attempt := 0
	for {
		err, retryable := func() (return_error error, is_retryable bool) {
			tx, err := begin_transaction()
			if err != nil {
				return err, DB_transaction_retryable(err)
			}
			committed := false
			defer func() {
				recovered := recover()
				if !committed {
					_ = tx.Rollback()
				}
				if recovered != nil {
					if transaction_error, ok := recovered.(error); ok && DB_transaction_retryable(transaction_error) {
						return_error = transaction_error
						is_retryable = true
						return
					}
					panic(recovered)
				}
			}()

			if err := callback(tx); err != nil {
				return err, DB_transaction_retryable(err)
			}
			if err := tx.Commit(); err != nil {
				return err, DB_transaction_retryable(err)
			}
			committed = true
			return nil, false
		}()
		if err == nil {
			return nil
		}
		if !retryable || attempt >= busyRetryMax || time.Since(start) >= busyRetryMaxWait {
			return err
		}
		attempt++
		time.Sleep(busyRetryDelay)
	}
}

func Get_DB_set() map[string]string {
	new_db_set := map[string]string{}

	db_env, db_env_exist := os.LookupEnv("NAMU_DB")
	db_env_type, db_env_type_exist := os.LookupEnv("NAMU_DB_TYPE")
	if db_env_exist || db_env_type_exist {
		new_db_set["db_name"] = Choose(db_env, "data")
		new_db_set["db_type"] = Choose(db_env_type, "sqlite")

		return new_db_set
	}

	path_dir := filepath.Join("data", "set.json")
	if File_exist_check(path_dir) {
		raw, err := os.ReadFile(path_dir)
		if err == nil {
			tmp := map[string]string{}
			if err := json.Unmarshal(raw, &tmp); err == nil {
				if v, ok := tmp["db"]; ok {
					new_db_set["db_name"] = v
				} else {
					new_db_set["db_name"] = "data"
				}

				if v, ok := tmp["db_type"]; ok {
					new_db_set["db_type"] = v
				} else {
					new_db_set["db_type"] = "sqlite"
				}

				return new_db_set
			}
		}
	}

	new_db_set["db_name"] = "data"
	new_db_set["db_type"] = "sqlite"

	return new_db_set
}

func Get_DB_set_Postgres(new_db_set map[string]string) map[string]string {
	path := filepath.Join("data", "postgres.json")
	if !File_exist_check(path) {
		return new_db_set
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return new_db_set
	}

	tmp := new_db_set
	if err := json.Unmarshal(raw, &tmp); err != nil {
		return tmp
	}

	if host, ok := tmp["host"]; ok && host != "" {
		tmp["db_pg_host"] = host
	} else {
		tmp["db_pg_host"] = "127.0.0.1"
	}
	if port, ok := tmp["port"]; ok && port != "" {
		tmp["db_pg_port"] = port
	} else {
		tmp["db_pg_port"] = "5432"
	}
	if user, ok := tmp["user"]; ok {
		tmp["db_pg_user"] = user
	} else {
		tmp["db_pg_user"] = "postgres"
	}
	if pw, ok := tmp["password"]; ok {
		tmp["db_pg_pw"] = pw
	}
	if sslmode, ok := tmp["sslmode"]; ok && sslmode != "" {
		tmp["db_pg_sslmode"] = sslmode
	} else {
		tmp["db_pg_sslmode"] = "disable"
	}

	return tmp
}

func Get_DB_set_mysql(new_db_set map[string]string) map[string]string {
	path := filepath.Join("data", "mysql.json")
	if !File_exist_check(path) {
		return new_db_set
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return new_db_set
	}

	tmp := new_db_set
	if err := json.Unmarshal(raw, &tmp); err != nil {
		return tmp
	}

	if host, ok := tmp["host"]; ok && host != "" {
		tmp["db_mysql_host"] = host
	} else {
		tmp["db_mysql_host"] = "127.0.0.1"
	}

	if port, ok := tmp["port"]; ok && port != "" {
		tmp["db_mysql_port"] = port
	} else {
		tmp["db_mysql_port"] = "3306"
	}

	if user, ok := tmp["user"]; ok {
		tmp["db_mysql_user"] = user
	}

	if pw, ok := tmp["password"]; ok {
		tmp["db_mysql_pw"] = pw
	}

	return tmp
}

func Exec_DB_internal(db DB_runner, query string, values ...any) {
	changed_query := DB_change(query)
	if direct, ok := db.(db_direct_runner); ok {
		attempt := 0
		start := time.Now()
		for {
			_, execErr := direct.Exec(changed_query, values...)
			if execErr == nil {
				return
			}

			if !Busy_retryable(execErr) ||
				attempt >= busyRetryMax ||
				time.Since(start) >= busyRetryMaxWait {
				panic(execErr)
			}

			attempt++
			time.Sleep(busyRetryDelay)
		}
	}

	stmt, err := db.Prepare(changed_query)
	if err != nil {
		panic(err)
	}
	defer stmt.Close()

	attempt := 0
	start := time.Now()
	for {
		_, execErr := stmt.Exec(values...)
		if execErr == nil {
			return
		}

		if !Busy_retryable(execErr) ||
			attempt >= busyRetryMax ||
			time.Since(start) >= busyRetryMaxWait {
			panic(execErr)
		}

		attempt++
		time.Sleep(busyRetryDelay)
	}
}

func Exec_DB(db DB_runner, query string, values ...any) {
	if sql_db, ok := db.(*sql.DB); ok && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(query)), "pragma ") {
		err := DB_transaction(sql_db, func(tx *sql.Tx) error {
			Exec_DB_internal(tx, query, values...)
			return nil
		})
		if err != nil {
			panic(err)
		}
		return
	}

	Exec_DB_internal(db, query, values...)
}

func Query_DB(db DB_runner, query string, values ...any) *sql.Rows {
	changed_query := DB_change(query)
	if direct, ok := db.(db_direct_runner); ok {
		attempt := 0
		start := time.Now()
		for {
			rows, queryErr := direct.Query(changed_query, values...)
			if queryErr == nil {
				return rows
			}

			if !Busy_retryable(queryErr) ||
				attempt >= busyRetryMax ||
				time.Since(start) >= busyRetryMaxWait {
				panic(queryErr)
			}

			attempt++
			time.Sleep(busyRetryDelay)
		}
	}

	stmt, err := db.Prepare(changed_query)
	if err != nil {
		panic(err)
	}
	defer stmt.Close()

	attempt := 0
	start := time.Now()
	for {
		rows, queryErr := stmt.Query(values...)
		if queryErr == nil {
			return rows
		}

		if !Busy_retryable(queryErr) ||
			attempt >= busyRetryMax ||
			time.Since(start) >= busyRetryMaxWait {
			panic(queryErr)
		}

		attempt++
		time.Sleep(busyRetryDelay)
	}
}

func Query_row_DB(db DB_runner, query string, var_list []any, values ...any) bool {
	changed_query := DB_change(query)
	if direct, ok := db.(db_direct_runner); ok {
		attempt := 0
		start := time.Now()
		for {
			scanErr := direct.QueryRow(changed_query, values...).Scan(var_list...)
			switch scanErr {
			case nil:
				return true
			case sql.ErrNoRows:
				return false
			}

			if !Busy_retryable(scanErr) ||
				attempt >= busyRetryMax ||
				time.Since(start) >= busyRetryMaxWait {
				panic(scanErr)
			}

			attempt++
			time.Sleep(busyRetryDelay)
		}
	}

	stmt, err := db.Prepare(changed_query)
	if err != nil {
		panic(err)
	}
	defer stmt.Close()

	attempt := 0
	start := time.Now()
	for {
		row := stmt.QueryRow(values...)

		scanErr := row.Scan(var_list...)
		switch scanErr {
		case nil:
			return true
		case sql.ErrNoRows:
			return false
		}

		if !Busy_retryable(scanErr) ||
			attempt >= busyRetryMax ||
			time.Since(start) >= busyRetryMaxWait {
			panic(scanErr)
		}

		attempt++
		time.Sleep(busyRetryDelay)
	}
}

func DB_boot() map[string]string {
	new_db_set := Get_DB_set()
	if new_db_set["db_type"] == "mysql" {
		new_db_set = Get_DB_set_mysql(new_db_set)
	} else if new_db_set["db_type"] == "postgres" {
		new_db_set = Get_DB_set_Postgres(new_db_set)
	}

	db_set = new_db_set
	new_key := db_identity_key_for(new_db_set)

	shared_db_mutex.Lock()
	if shared_db_pool != nil && shared_db_key != new_key {
		old := shared_db_pool
		shared_db_pool = nil
		shared_db_key = ""
		_ = old.Close()
	}
	shared_db_mutex.Unlock()

	return new_db_set
}

func DB_open_set(new_db_set map[string]string) (*sql.DB, error) {
	return DB_open_set_internal(new_db_set, true)
}

func DB_open_set_init(new_db_set map[string]string) (*sql.DB, error) {
	return DB_open_set_internal(new_db_set, false)
}

func DB_open_set_internal(new_db_set map[string]string, with_db_name bool) (*sql.DB, error) {
	if new_db_set["db_type"] == "sqlite" {
		return sql.Open("sqlite", filepath.Join(new_db_set["db_name"]+".db")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout=5000")
	} else if new_db_set["db_type"] == "turso" {
		if !Turso_platform_supported() {
			return nil, fmt.Errorf("turso is not supported on %s/%s; use sqlite or mysql db_type", runtime.GOOS, runtime.GOARCH)
		}

		return sql.Open("turso", filepath.Join(new_db_set["db_name"]+".db"))
	}

	if new_db_set["db_type"] == "postgres" {

		database := "postgres"
		if with_db_name && new_db_set["db_name"] != "" {
			database = new_db_set["db_name"]
		}
		dsn := "postgres://" + url.QueryEscape(new_db_set["db_pg_user"]) + ":" + url.QueryEscape(new_db_set["db_pg_pw"]) +
			"@" + new_db_set["db_pg_host"] + ":" + new_db_set["db_pg_port"] + "/" + url.PathEscape(database) +
			"?sslmode=" + url.QueryEscape(new_db_set["db_pg_sslmode"])

		return sql.Open("pgx", dsn)
	}

	dsn := new_db_set["db_mysql_user"] + ":" + new_db_set["db_mysql_pw"] + "@tcp(" + new_db_set["db_mysql_host"] + ":" + new_db_set["db_mysql_port"] + ")/"
	if with_db_name {
		dsn += new_db_set["db_name"]
	}

	return sql.Open("mysql", dsn)
}

func DB_connect_init() (*sql.DB, error) {
	db, err := DB_open_set_init(db_set)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

func db_identity_key_for(db_values map[string]string) string {
	key := db_values["db_type"] + "|" + db_values["db_name"]
	if db_values["db_type"] == "mysql" {
		key += "|" + db_values["db_mysql_user"] + "|" + db_values["db_mysql_pw"] +
			"|" + db_values["db_mysql_host"] + "|" + db_values["db_mysql_port"]
	} else if db_values["db_type"] == "postgres" {
		key += "|" + db_values["db_pg_user"] + "|" + db_values["db_pg_pw"] +
			"|" + db_values["db_pg_host"] + "|" + db_values["db_pg_port"] +
			"|" + db_values["db_pg_sslmode"]
	}
	return key
}

func Db_identity_key() string {
	return db_identity_key_for(db_set)
}

func DB_connect() *sql.DB {
	db, err := DB_open_set(db_set)
	if err != nil {
		panic(err)
	}
	return db
}

func DB_shared_connect() *sql.DB {
	key := Db_identity_key()

	shared_db_mutex.Lock()
	if shared_db_pool != nil && shared_db_key == key {
		db := shared_db_pool
		shared_db_mutex.Unlock()
		return db
	}

	db, err := DB_open_set(db_set)
	if err != nil {
		shared_db_mutex.Unlock()
		panic(err)
	}
	db.SetMaxOpenConns(db_pool_max_open_conns)
	db.SetMaxIdleConns(db_pool_max_idle_conns)
	db.SetConnMaxLifetime(db_pool_conn_lifetime)

	old := shared_db_pool
	shared_db_pool = db
	shared_db_key = key
	shared_db_mutex.Unlock()
	if old != nil {
		_ = old.Close()
	}

	return db
}

func Turso_platform_supported() bool {
	return runtime.GOOS != "windows" || runtime.GOARCH != "arm64"
}

func DB_close(db *sql.DB) {
	if db == nil {
		return
	}

	shared_db_mutex.Lock()
	is_shared := db == shared_db_pool
	shared_db_mutex.Unlock()
	if is_shared {
		return
	}

	_ = db.Close()
}

func Start_keeper() error {
	keeperMutex.Lock()
	defer keeperMutex.Unlock()
	return Start_keeper_locked()
}

func Stop_keeper() error {
	keeperMutex.Lock()
	defer keeperMutex.Unlock()
	return Stop_keeper_locked()
}

func Start_keeper_locked() error {
	db_type := db_set["db_type"]
	if db_type != "sqlite" && db_type != "turso" {

		return Stop_keeper_locked()
	}
	path := filepath.Join(db_set["db_name"] + ".db")
	key := db_type + "|" + path
	if keeperDB != nil && keeperConn != nil && keeperKey == key {
		return nil
	}
	Stop_keeper_locked()

	ctx := context.Background()
	var db *sql.DB
	var err error
	if db_type == "turso" {
		if !Turso_platform_supported() {
			return fmt.Errorf("keeper: turso is not supported on %s/%s", runtime.GOOS, runtime.GOARCH)
		}
		db, err = sql.Open("turso", path)
	} else {
		dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout=5000"
		db, err = sql.Open("sqlite", dsn)
	}
	if err != nil {
		return fmt.Errorf("keeper open: %w", err)
	}
	conn, cerr := db.Conn(ctx)
	if cerr != nil {
		db.Close()
		return fmt.Errorf("keeper conn: %w", cerr)
	}

	var one string
	var serr error
	if db_type == "turso" {
		serr = conn.QueryRowContext(ctx, "select 1").Scan(&one)
	} else {
		serr = db.QueryRow("select 1").Scan(&one)
	}
	if serr != nil {
		conn.Close()
		db.Close()
		return fmt.Errorf("keeper ping: %w", serr)
	}
	keeperDB, keeperConn, keeperKey = db, conn, key
	return nil
}

func Stop_keeper_locked() error {
	if keeperConn != nil {
		_ = keeperConn.Close()
	}
	var err error
	if keeperDB != nil {
		err = keeperDB.Close()
	}
	keeperDB, keeperConn = nil, nil
	keeperKey = ""
	return err
}

func Set_db_version(version string) {
	db := DB_connect()
	defer DB_close(db)
	Exec_DB(db, `update other set data = ? where name = "ver"`, version)
}

func Get_DB_type() string {
	return db_set["db_type"]
}

func DB_identity() string {
	return Db_identity_key()
}

func DB_change(data string) string {
	return DB_change_for(Get_DB_type(), data)
}

func DB_change_for(db_type string, data string) string {
	switch db_type {
	case "mysql":
		data = strings.ReplaceAll(data, "random()", "rand()")
		data = strings.ReplaceAll(data, "collate nocase", "collate utf8mb4_general_ci")
	case "postgres":
		data = DB_change_postgres(data)
	}

	return data
}

func Exact_binary_eq(column string) string {
	if Get_DB_type() == "mysql" {
		return "CAST(" + column + " AS BINARY) = ?"
	}
	return column + " = ?"
}

func DB_use_dialect(db_type string) (restore func()) {
	previous, existed := db_set["db_type"]
	db_set["db_type"] = db_type

	return func() {
		if existed {
			db_set["db_type"] = previous
			return
		}
		delete(db_set, "db_type")
	}
}

func DB_busy_error(recovered any) bool {
	err, ok := recovered.(error)
	if !ok {
		return false
	}
	message := strings.ToLower(err.Error())

	return strings.Contains(message, "database is locked") ||
		strings.Contains(message, "sqlite_busy") ||
		strings.Contains(message, "deadlock") ||
		strings.Contains(message, "lock wait timeout")
}
