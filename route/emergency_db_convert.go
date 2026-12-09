package route

import (
	"bufio"
	"database/sql"
	stdjson "encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"opennamu/route/tool"
)

// Emergency_db_convert copies every table between two database backends, so a
// wiki can be moved between SQLite and MySQL.
func Emergency_db_convert(reader *bufio.Reader, from_type string, to_type string) error {
	source_set, target_set := Emergency_db_convert_prompt(reader, from_type, to_type)

	if Emergency_db_convert_same_db(source_set, target_set) {
		return fmt.Errorf("source and target are the same database")
	}

	if (source_set["db_type"] == "turso" || target_set["db_type"] == "turso") && !tool.Turso_platform_supported() {
		return fmt.Errorf("turso is not supported on this platform")
	}

	fmt.Printf("Converting %s(%s) to %s(%s)\n", source_set["db_type"], source_set["db_name"], target_set["db_type"], target_set["db_name"])
	if err := Emergency_db_convert_copy(source_set, target_set); err != nil {
		return err
	}

	answer := strings.ToLower(Emergency_input(reader, "Use the target database from now on (data/set.json)? (y/N) : "))
	if answer == "y" {
		if err := Emergency_db_convert_config_write(target_set); err != nil {
			return err
		}
		fmt.Println("data/set.json updated")
	}

	return nil
}

// Emergency_db_convert_same_db reports whether both settings point at the same
// database, so a conversion never overwrites its own source.
func Emergency_db_convert_same_db(source_set map[string]string, target_set map[string]string) bool {
	if source_set["db_type"] != target_set["db_type"] {
		return false
	}

	if source_set["db_type"] == "postgres" {
		return source_set["db_pg_host"] == target_set["db_pg_host"] &&
			source_set["db_pg_port"] == target_set["db_pg_port"] &&
			source_set["db_name"] == target_set["db_name"]
	}
	if source_set["db_type"] == "mysql" {
		return source_set["db_mysql_host"] == target_set["db_mysql_host"] &&
			source_set["db_mysql_port"] == target_set["db_mysql_port"] &&
			source_set["db_name"] == target_set["db_name"]
	}

	return filepath.Join(source_set["db_name"]+".db") == filepath.Join(target_set["db_name"]+".db")
}

// Emergency_db_convert_prompt asks for the source and target database settings.
func Emergency_db_convert_prompt(reader *bufio.Reader, from_type string, to_type string) (map[string]string, map[string]string) {
	active_set := tool.DB_boot()

	source_set := Emergency_db_convert_prompt_set(reader, from_type, "Source", active_set, nil)
	target_set := Emergency_db_convert_prompt_set(reader, to_type, "Target", active_set, source_set)

	return source_set, target_set
}

func Emergency_db_convert_prompt_set(reader *bufio.Reader, db_type string, label string, active_set map[string]string, other_set map[string]string) map[string]string {
	new_set := map[string]string{"db_type": db_type}

	if db_type == "postgres" {
		default_set := map[string]string{
			"db_pg_host":    "127.0.0.1",
			"db_pg_port":    "5432",
			"db_pg_user":    "opennamu",
			"db_pg_pw":      "",
			"db_pg_sslmode": "disable",
		}
		if tool.File_exist_check(filepath.Join("data", "postgres.json")) {
			for key, value := range tool.Get_DB_set_Postgres(map[string]string{}) {
				if strings.HasPrefix(key, "db_pg_") && value != "" {
					default_set[key] = value
				}
			}
		}
		if active_set["db_type"] == "postgres" {
			for key, value := range active_set {
				if strings.HasPrefix(key, "db_pg_") {
					default_set[key] = value
				}
			}
		}

		host := Emergency_input(reader, fmt.Sprintf("%s PostgreSQL host (%s) : ", label, default_set["db_pg_host"]))
		if host == "" {
			host = default_set["db_pg_host"]
		}
		port := Emergency_input(reader, fmt.Sprintf("%s PostgreSQL port (%s) : ", label, default_set["db_pg_port"]))
		if port == "" {
			port = default_set["db_pg_port"]
		}
		user := Emergency_input(reader, fmt.Sprintf("%s PostgreSQL user (%s) : ", label, default_set["db_pg_user"]))
		if user == "" {
			user = default_set["db_pg_user"]
		}
		password := Emergency_input(reader, fmt.Sprintf("%s PostgreSQL password (keep) : ", label))
		if password == "" || password == "keep" {
			password = default_set["db_pg_pw"]
		}
		default_db_name := "opennamu"
		if active_set["db_type"] == "postgres" && active_set["db_name"] != "" {
			default_db_name = active_set["db_name"]
		}
		db_name := Emergency_input(reader, fmt.Sprintf("%s PostgreSQL database name (%s) : ", label, default_db_name))
		if db_name == "" {
			db_name = default_db_name
		}

		new_set["db_pg_host"] = host
		new_set["db_pg_port"] = port
		new_set["db_pg_user"] = user
		new_set["db_pg_pw"] = password
		new_set["db_pg_sslmode"] = default_set["db_pg_sslmode"]
		new_set["db_name"] = db_name

		return new_set
	}

	if db_type != "mysql" {
		default_name := "data"
		if active_set["db_type"] == db_type && active_set["db_name"] != "" {
			default_name = active_set["db_name"]
		}
		// sqlite and turso share the "<name>.db" file name, so a different
		// backend needs another default to avoid writing over the source.
		if other_set != nil && other_set["db_type"] != db_type && filepath.Join(other_set["db_name"]+".db") == filepath.Join(default_name+".db") {
			default_name = default_name + "_" + db_type
		}

		name := Emergency_input(reader, fmt.Sprintf("%s %s file name (%s) : ", label, db_type, default_name))
		if name == "" {
			name = default_name
		}
		new_set["db_name"] = name

		return new_set
	}

	default_set := map[string]string{
		"db_mysql_host": "127.0.0.1",
		"db_mysql_port": "3306",
		"db_mysql_user": "",
		"db_mysql_pw":   "",
	}
	if tool.File_exist_check(filepath.Join("data", "mysql.json")) {
		for key, value := range tool.Get_DB_set_MySQL(map[string]string{}) {
			if strings.HasPrefix(key, "db_mysql_") && value != "" {
				default_set[key] = value
			}
		}
	}
	if active_set["db_type"] == "mysql" {
		for key, value := range active_set {
			if strings.HasPrefix(key, "db_mysql_") {
				default_set[key] = value
			}
		}
	}

	host := Emergency_input(reader, fmt.Sprintf("%s MySQL host (%s) : ", label, default_set["db_mysql_host"]))
	if host == "" {
		host = default_set["db_mysql_host"]
	}
	port := Emergency_input(reader, fmt.Sprintf("%s MySQL port (%s) : ", label, default_set["db_mysql_port"]))
	if port == "" {
		port = default_set["db_mysql_port"]
	}
	user := Emergency_input(reader, fmt.Sprintf("%s MySQL user (%s) : ", label, default_set["db_mysql_user"]))
	if user == "" {
		user = default_set["db_mysql_user"]
	}
	password := Emergency_input(reader, fmt.Sprintf("%s MySQL password (%s) : ", label, "keep"))
	if password == "" || password == "keep" {
		password = default_set["db_mysql_pw"]
	}
	default_db_name := "opennamu"
	if active_set["db_type"] == "mysql" && active_set["db_name"] != "" {
		default_db_name = active_set["db_name"]
	}
	db_name := Emergency_input(reader, fmt.Sprintf("%s MySQL database name (%s) : ", label, default_db_name))
	if db_name == "" {
		db_name = default_db_name
	}

	new_set["db_mysql_host"] = host
	new_set["db_mysql_port"] = port
	new_set["db_mysql_user"] = user
	new_set["db_mysql_pw"] = password
	new_set["db_name"] = db_name

	return new_set
}

// Emergency_db_convert_copy creates the target schema and copies every table.
func Emergency_db_convert_copy(source_set map[string]string, target_set map[string]string) error {
	source_init_db, err := tool.DB_open_set_init(source_set)
	if err != nil {
		return fmt.Errorf("source database: %w", err)
	}
	if err := source_init_db.Ping(); err != nil {
		source_init_db.Close()
		return fmt.Errorf("source database: %w", err)
	}
	// An older wiki may miss tables or columns that DB_table_list expects, so
	// bring the source schema up to date the same way the server start does.
	restore_source := tool.DB_use_dialect(source_set["db_type"])
	source_err := tool.DB_make(source_init_db, source_set)
	restore_source()
	source_init_db.Close()
	if source_err != nil {
		return fmt.Errorf("source schema: %w", source_err)
	}

	source_db, err := tool.DB_open_set(source_set)
	if err != nil {
		return fmt.Errorf("source database: %w", err)
	}
	defer source_db.Close()

	target_init_db, err := tool.DB_open_set_init(target_set)
	if err != nil {
		return fmt.Errorf("target database: %w", err)
	}
	if err := target_init_db.Ping(); err != nil {
		target_init_db.Close()
		return fmt.Errorf("target database: %w", err)
	}

	restore_target := tool.DB_use_dialect(target_set["db_type"])
	make_err := tool.DB_make(target_init_db, target_set)
	restore_target()
	target_init_db.Close()
	if make_err != nil {
		return fmt.Errorf("target schema: %w", make_err)
	}

	target_db, err := tool.DB_open_set(target_set)
	if err != nil {
		return fmt.Errorf("target database: %w", err)
	}
	defer target_db.Close()

	table_list := tool.DB_table_list()
	table_names := make([]string, 0, len(table_list))
	for table_name := range table_list {
		table_names = append(table_names, table_name)
	}
	sort.Strings(table_names)

	for _, table_name := range table_names {
		count, copy_err := Emergency_db_convert_table(source_db, target_db, source_set["db_type"], target_set["db_type"], table_name, table_list[table_name])
		if copy_err != nil {
			return fmt.Errorf("table %s: %w", table_name, copy_err)
		}
		fmt.Printf("  %s: %d rows\n", table_name, count)
	}

	return nil
}

// Emergency_db_convert_table replaces the target table content with the source
// rows using one transaction, so a failed table copy leaves no partial data.
func Emergency_db_convert_table(source_db *sql.DB, target_db *sql.DB, source_type string, target_type string, table_name string, columns []string) (int, error) {
	column_list := strings.Join(columns, ", ")
	rows, err := source_db.Query(tool.DB_change_for(source_type, "select "+column_list+" from "+table_name))
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")

	tx, err := target_db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(tool.DB_change_for(target_type, "delete from "+table_name)); err != nil {
		return 0, err
	}

	stmt, err := tx.Prepare(tool.DB_change_for(target_type, "insert into "+table_name+" ("+column_list+") values ("+placeholders+")"))
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	count := 0
	for rows.Next() {
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for index := range values {
			targets[index] = &values[index]
		}
		if err := rows.Scan(targets...); err != nil {
			return count, err
		}

		for index, value := range values {
			switch typed := value.(type) {
			case []byte:
				values[index] = string(typed)
			case nil:
				values[index] = ""
			}
		}

		if _, err := stmt.Exec(values...); err != nil {
			return count, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return count, err
	}

	if err := stmt.Close(); err != nil {
		return count, err
	}
	if err := tx.Commit(); err != nil {
		return count, err
	}

	return count, nil
}

// Emergency_db_convert_config_write points data/set.json (and data/mysql.json)
// at the converted database.
func Emergency_db_convert_config_write(target_set map[string]string) error {
	if err := Emergency_db_convert_config_set("db", target_set["db_name"]); err != nil {
		return err
	}
	if err := Emergency_db_convert_config_set("db_type", target_set["db_type"]); err != nil {
		return err
	}

	if target_set["db_type"] == "postgres" {
		pg_set := map[string]string{
			"host":     target_set["db_pg_host"],
			"port":     target_set["db_pg_port"],
			"user":     target_set["db_pg_user"],
			"password": target_set["db_pg_pw"],
			"sslmode":  target_set["db_pg_sslmode"],
		}
		raw, err := stdjson.Marshal(pg_set)
		if err != nil {
			return err
		}
		if err := os.MkdirAll("data", 0o755); err != nil {
			return err
		}

		return os.WriteFile(filepath.Join("data", "postgres.json"), raw, 0o644)
	}

	if target_set["db_type"] != "mysql" {
		return nil
	}

	mysql_set := map[string]string{
		"host":     target_set["db_mysql_host"],
		"port":     target_set["db_mysql_port"],
		"user":     target_set["db_mysql_user"],
		"password": target_set["db_mysql_pw"],
	}
	raw, err := stdjson.Marshal(mysql_set)
	if err != nil {
		return err
	}

	if err := os.MkdirAll("data", 0o755); err != nil {
		return err
	}

	return os.WriteFile(filepath.Join("data", "mysql.json"), raw, 0o644)
}

func Emergency_db_convert_config_set(name string, value string) error {
	path := filepath.Join("data", "set.json")
	set_json := map[string]string{}
	if raw, err := os.ReadFile(path); err == nil {
		if err := stdjson.Unmarshal(raw, &set_json); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}

	set_json[name] = value
	raw, err := stdjson.Marshal(set_json)
	if err != nil {
		return err
	}

	if err := os.MkdirAll("data", 0o755); err != nil {
		return err
	}

	return os.WriteFile(path, raw, 0o644)
}
