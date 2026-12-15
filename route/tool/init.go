package tool

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

var builtin_version_data []byte

var file_extension_default_list = append(append(append([]string{"jpg", "jpeg", "png", "gif", "webp"}, file_document_extensions...), file_audio_extensions...), file_video_extensions...)

func Set_builtin_version_data(data []byte) {
	builtin_version_data = data
}

func DB_table_list() map[string][]string {
	create_data := map[string][]string{}

	// 폐지 예정 (data_set으로 통합)
	create_data["data_set"] = []string{"doc_name", "doc_rev", "set_name", "set_data"}

	create_data["data"] = []string{"title", "data", "type"}
	create_data["history"] = []string{"id", "title", "data", "date", "ip", "send", "leng", "hide", "type"}

	// file_storage = db 일 때 업로드 파일 바이트를 청크(base64)로 저장한다.
	create_data["file_blob"] = []string{"doc_name", "chunk_no", "data", "blob_size", "blob_etag"}
	create_data["rc"] = []string{"id", "title", "date", "type"}
	create_data["acl"] = []string{"title", "data", "type"}

	// 개편 예정 (data_link로 변경)
	create_data["back"] = []string{"title", "link", "type", "data"}

	create_data["rd"] = []string{"title", "sub", "code", "date", "band", "stop", "agree", "acl"}
	create_data["topic"] = []string{"id", "data", "date", "ip", "block", "top", "code"}

	// 폐지 예정 (user_set으로 통합)
	create_data["rb"] = []string{"block", "end", "today", "blocker", "why", "band", "login", "ongoing"}

	// 개편 예정 (wiki_set과 wiki_filter과 wiki_vote으로 변경)
	create_data["other"] = []string{"name", "data", "coverage"}
	create_data["html_filter"] = []string{"html", "kind", "plus", "plus_t"}
	create_data["vote"] = []string{"name", "id", "subject", "data", "user", "type", "acl"}

	// 개편 예정 (auth와 auth_log로 변경)
	create_data["alist"] = []string{"name", "acl"}
	create_data["re_admin"] = []string{"who", "what", "time"}

	// 개편 예정 (user_notice와 user_agent로 변경)
	create_data["ua_d"] = []string{"name", "ip", "ua", "today", "sub"}

	create_data["user_set"] = []string{"name", "id", "data"}
	create_data["user_notice"] = []string{"id", "name", "data", "date", "readme"}

	create_data["bbs_set"] = []string{"set_name", "set_code", "set_id", "set_data"}
	create_data["bbs_data"] = []string{"set_name", "set_code", "set_id", "set_data"}

	create_data["calendar"] = []string{"set_name", "set_code", "set_id", "set_data"}

	create_data["external_host_check"] = []string{"host", "status", "fail_since", "last_checked", "last_code"}

	return create_data
}

func DB_make_MySQL(db *sql.DB, new_db_set map[string]string) {
	Exec_DB(
		db,
		`create database if not exists `+new_db_set["db_name"]+` default character set utf8mb4`,
	)
}

func DB_column_exists(db *sql.DB, table_name string, column_name string) bool {
	// PostgreSQL은 컬럼이 없어도 "select <테이블명> from <테이블>"을 테이블 행
	// 참조로 해석해 성공하므로, 컬럼 존재 여부는 카탈로그로 확인해야 한다.
	if Get_DB_type() == "postgres" {
		exists := false
		if err := db.QueryRow(
			DB_change(`select exists (select 1 from information_schema.columns where table_name = ? and column_name = ?)`),
			table_name,
			column_name,
		).Scan(&exists); err != nil {
			return false
		}

		return exists
	}

	query := fmt.Sprintf(
		"SELECT %s FROM %s LIMIT 1",
		column_name,
		table_name,
	)

	rows, err := db.Query(DB_change(query))
	if err != nil {
		return false
	}
	defer rows.Close()

	return true
}

func DB_field_text(db_type string) string {
	if db_type == "mysql" {
		return "longtext"
	}

	return "text default ''"
}

func DB_warn_null_column(db *sql.DB, table_name string, column_name string) {
	query := fmt.Sprintf(
		"select count(*) from %s where %s is null",
		table_name,
		column_name,
	)

	var count int
	err := db.QueryRow(DB_change(query)).Scan(&count)
	if err != nil {
		log.Printf("[DB WARNING] null check failed: %s.%s: %v", table_name, column_name, err)
		return
	}

	if count > 0 {
		log.Printf("[DB WARNING] %s.%s has %d null values", table_name, column_name, count)
	}
}

func DB_create_table(db *sql.DB, table_name string, field_text string) {
	Exec_DB(
		db,
		fmt.Sprintf(
			"create table if not exists %s (test %s)",
			table_name,
			field_text,
		),
	)
}

func DB_alter_add_column(db *sql.DB, table_name string, column_name string, field_text string) {
	Exec_DB(
		db,
		fmt.Sprintf(
			"alter table %s add column %s %s",
			table_name,
			column_name,
			field_text,
		),
	)
}

func DB_create_index(db *sql.DB) {
	queries := []string{
		"create index history_index on history (title, ip)",
		"create index history_title_id_index on history (title, id)",
		"create index history_ip_date_index on history (ip, date)",
		"create index bbs_data_index on bbs_data (set_id, set_code, set_name)",
		"create index bbs_data_name_id_code_index on bbs_data (set_name, set_id, set_code)",
		"create index bbs_data_name_data_index on bbs_data (set_name, set_data)",
		"create index calendar_data_index on calendar (set_id, set_code, set_name)",
		"create index calendar_date_index on calendar (set_id, set_name, set_data)",
		"create index acl_title_type_index on acl (title, type)",
		"create index data_set_document_index on data_set (doc_name, set_name, doc_rev)",
		"create index data_set_list_index on data_set (set_name, doc_rev)",
		"create index data_title_index on data (title)",
		"create index file_blob_doc_chunk_index on file_blob (doc_name, chunk_no)",
		"create unique index file_blob_doc_chunk_unique on file_blob (doc_name, chunk_no)",
		"create index back_title_type_index on back (title, type)",
		"create index back_type_title_index on back (type, title)",
		"create index back_link_type_index on back (link, type)",
		"create index user_set_id_name_index on user_set (id, name)",
		"create index user_set_name_index on user_set (name)",
		"create index rb_band_ongoing_index on rb (band, ongoing)",
		"create index ua_d_ip_name_date_index on ua_d (ip, name, today)",
		"create index topic_code_id_index on topic (code, id)",
		"create index external_host_check_host_index on external_host_check (host)",
		"create index external_host_check_status_index on external_host_check (status)",
		"create index external_host_check_last_checked_index on external_host_check (last_checked)",
	}
	if Get_DB_type() == "mysql" {
		queries = []string{
			"create index history_index on history (title(191), ip(191))",
			"create index history_title_id_index on history (title(191), id(191))",
			"create index history_ip_date_index on history (ip(191), date(191))",
			"create index bbs_data_index on bbs_data (set_id(191), set_code(191), set_name(191))",
			"create index bbs_data_name_id_code_index on bbs_data (set_name(64), set_id(191), set_code(191))",
			"create index bbs_data_name_data_index on bbs_data (set_name(64), set_data(191))",
			"create index calendar_data_index on calendar (set_id(191), set_code(191), set_name(64))",
			"create index calendar_date_index on calendar (set_id(191), set_name(64), set_data(191))",
			"create index acl_title_type_index on acl (title(191), type(191))",
			"create index data_set_document_index on data_set (doc_name(191), set_name(191), doc_rev(191))",
			"create index data_set_list_index on data_set (set_name(191), doc_rev(191))",
			"create index data_title_index on data (title(191))",
			"create index file_blob_doc_chunk_index on file_blob (doc_name(191), chunk_no(191))",
			"create unique index file_blob_doc_chunk_unique on file_blob (doc_name(191), chunk_no(191))",
			"create index back_title_type_index on back (title(191), type(191))",
			"create index back_type_title_index on back (type(191), title(191))",
			"create index back_link_type_index on back (link(191), type(191))",
			"create index user_set_id_name_index on user_set (id(191), name(191))",
			"create index user_set_name_index on user_set (name(191))",
			"create index rb_band_ongoing_index on rb (band(191), ongoing(191))",
			"create index ua_d_ip_name_date_index on ua_d (ip(191), name(191), today(191))",
			"create index topic_code_id_index on topic (code(191), id(191))",
			"create index external_host_check_host_index on external_host_check (host(191))",
			"create index external_host_check_status_index on external_host_check (status(64))",
			"create index external_host_check_last_checked_index on external_host_check (last_checked(64))",
		}
	}

	for _, query := range queries {
		_, err := db.Exec(DB_change(query))
		if err != nil {
			continue
		}
	}
}

func DB_make(db *sql.DB, new_db_set map[string]string) error {
	if new_db_set["db_type"] == "postgres" {
		if err := DB_make_Postgres(db, new_db_set); err != nil {
			return err
		}

		target_db, err := DB_open_set(new_db_set)
		if err != nil {
			return err
		}
		defer DB_close(target_db)

		db = target_db
		// collate nocase 대응: 비결정적 ICU 콜레이션
		Exec_DB(db, `create collation if not exists opennamu_ci (provider = icu, locale = 'und-u-ks-level2', deterministic = false)`)
	} else if new_db_set["db_type"] == "mysql" {
		DB_make_MySQL(db, new_db_set)

		target_db, err := DB_open_set(new_db_set)
		if err != nil {
			return err
		}
		defer DB_close(target_db)

		db = target_db
	} else if new_db_set["db_type"] == "turso" {
		Exec_DB(
			db,
			`pragma journal_mode = mvcc`,
		)
	} else {
		Exec_DB(
			db,
			`pragma journal_mode = WAL`,
		)
	}

	if err := db.Ping(); err != nil {
		return err
	}

	field_text := DB_field_text(new_db_set["db_type"])

	table_list := DB_table_list()
	for table_name, table_data := range table_list {
		DB_create_table(db, table_name, field_text)

		columns := append([]string{"test"}, table_data...)

		for _, column_name := range columns {
			if !DB_column_exists(db, table_name, column_name) {
				DB_alter_add_column(db, table_name, column_name, field_text)
			}

			DB_warn_null_column(db, table_name, column_name)
		}
	}

	DB_create_index(db)

	return nil
}

func DB_init() {
	new_db_set := DB_boot()

	db, err := DB_connect_init()
	if err != nil {
		panic(fmt.Errorf("DB connection failed: %w", err))
	}
	defer DB_close(db)

	if err := DB_make(db, new_db_set); err != nil {
		panic(fmt.Errorf("DB setup failed: %w", err))
	}
}

func Check_update_version() {
	DB_boot()

	db := DB_connect()
	defer DB_close(db)

	if !DB_column_exists(db, "other", "name") {
		return
	}

	now_version := ""
	if !QueryRow_DB(
		db,
		`select coalesce(data, '') from other where name = "ver"`,
		[]any{&now_version},
	) {
		log.Fatal("[DB ERROR] DB version is missing; run the Python version first")
	}

	last_version := Get_last_version()
	if now_version == "" || now_version == last_version["c_ver"] {
		return
	}

	if Update_version_source_supported(now_version) {
		return
	}

	log.Fatalf(
		"[DB ERROR] unsupported DB version %s; run Python openNAMU v3.6.0-Beta-v56 or v58 first",
		now_version,
	)
}

// Update_version_source_supported lists the DB versions this binary can
// migrate from. Every released c_ver must be added here when the DB version
// moves, otherwise deployments of the previous release cannot start.
func Update_version_source_supported(version string) bool {
	for _, supported := range []string{
		"20250527",
		"20250529",
		"20251201",
		"20260824",
		"20260901",
		"20260902",
		"20260903",
		"20261208",
		"20261212",
		"20261214",
	} {
		if version == supported {
			return true
		}
	}

	return false
}

func Main_init() string {
	Check_update_version()
	DB_init()
	if err := Start_keeper(); err != nil {
		log.Printf("[DB WARNING] keeper start failed: %v", err)
	}
	DB_boot()

	db := DB_connect()
	defer DB_close(db)

	now_version := ""
	QueryRow_DB(
		db,
		`select data from other where name = "ver"`,
		[]any{&now_version},
	)

	last_version := Get_last_version()
	if now_version == "" {
		First_init(db)
	} else {
		if now_version != last_version["c_ver"] {
			log.Println("[DB] updating database")
			Update_init(db)
			log.Println("[DB] database update complete")
		}
	}

	Always_init(db, last_version["c_ver"])
	Get_ip_select(db)
	Get_trusted_proxies(db)
	Search_index_start()
	return now_version
}

func Get_last_version() map[string]string {
	if len(builtin_version_data) == 0 {
		panic("builtin version data is empty")
	}

	version_json := map[string]string{}
	if err := json.Unmarshal(builtin_version_data, &version_json); err != nil {
		panic(err)
	}

	return version_json
}

func First_init(db *sql.DB) {
	email := ""
	exists := QueryRow_DB(
		db,
		`select html from html_filter where kind = 'email'`,
		[]any{&email},
	)
	if !exists {
		for _, v := range []string{"naver.com", "gmail.com", "daum.net", "kakao.com"} {
			Exec_DB(
				db,
				`insert into html_filter (html, kind, plus, plus_t) values (?, 'email', '', '')`,
				v,
			)
		}
	}

	extension := ""
	exists = QueryRow_DB(
		db,
		`select html from html_filter where kind = 'extension'`,
		[]any{&extension},
	)
	if !exists {
		for _, v := range file_extension_default_list {
			Exec_DB(
				db,
				`insert into html_filter (html, kind, plus, plus_t) values (?, 'extension', '', '')`,
				v,
			)
		}
	}

	// 신규 설치 기본값: 업로드 파일은 DB에 저장한다. 관리자 설정에서 로컬로 바꿀 수 있고,
	// 기존 설치에는 이 값을 심지 않으므로(Main_init의 First_init 분기) 동작이 바뀌지 않는다.
	file_storage := ""
	exists = QueryRow_DB(
		db,
		`select data from other where name = "file_storage"`,
		[]any{&file_storage},
	)
	if !exists {
		Exec_DB(
			db,
			`insert into other (name, data, coverage) values ('file_storage', 'db', '')`,
		)
	}

	smtp_server := ""
	exists = QueryRow_DB(
		db,
		`select data from other where name = "smtp_server"`,
		[]any{&smtp_server},
	)
	if !exists {
		for _, v := range [][]string{
			{"smtp_server", "smtp.gmail.com"},
			{"smtp_port", "587"},
			{"smtp_security", "starttls"},
		} {
			Exec_DB(
				db,
				`insert into other (name, data, coverage) values (?, ?, '')`,
				v[0],
				v[1],
			)
		}
	}

	name_filter := ""
	exists = QueryRow_DB(
		db,
		`select html from html_filter where kind = 'name'`,
		[]any{&name_filter},
	)
	if !exists {
		Exec_DB(
			db,
			`insert into html_filter (html, kind, plus, plus_t) values (?, "name", "", "")`,
			`(?:[^A-Za-zㄱ-ㅣ가-힣0-9])`,
		)
	}
}

func Legacy_acl_values(title string, acl_type string, value string) ([]string, bool) {
	if strings.HasPrefix(title, "user:") && acl_type == "decu" {
		switch value {
		case "all":
			return []string{"site_view"}, true
		case "ban":
			return []string{"owner"}, true
		}
	}

	switch value {
	case "", "normal", "all", "ban":
		return []string{}, true
	case "user":
		return []string{"user"}, true
	case "admin":
		return []string{"treat_as_admin"}, true
	case "owner":
		return []string{"owner"}, true
	case "email":
		return []string{"email_verified"}, true
	case "50_edit", "before":
		return []string{"trust_a"}, true
	case "30_day":
		return []string{"trust_b"}, true
	case "30_day_50_edit":
		return []string{"trust_c"}, true
	case "90_day":
		return []string{"trust_d"}, true
	case "ban_admin":
		return []string{"treat_as_admin", "ban", "ban_without_login"}, true
	case "not_all":
		return []string{"owner"}, true
	case "up_to_level_3", "up_to_level_10":
		return []string{value}, true
	}

	return nil, false
}

func Legacy_acl_single_value(value string) (string, bool) {
	values, ok := Legacy_acl_values("", "", value)
	if !ok {
		return "", false
	}
	if len(values) == 0 {
		return "", true
	}
	return values[0], true
}

func Migrate_legacy_acl_rows(db DB_runner, select_query string, update_query string, key_count int) {
	rows := Query_DB(db, select_query)
	data_list := [][]string{}
	for rows.Next() {
		data := make([]string, key_count+1)
		scan_list := []any{}
		for i := range data {
			scan_list = append(scan_list, &data[i])
		}
		if rows.Scan(scan_list...) == nil {
			data_list = append(data_list, data)
		}
	}
	rows.Close()

	for _, data := range data_list {
		value, ok := Legacy_acl_single_value(data[key_count])
		if !ok {
			continue
		}

		values := []any{value}
		for i := 0; i < key_count; i++ {
			values = append(values, data[i])
		}
		Exec_DB(db, update_query, values...)
	}
}

func Migrate_legacy_acl(db DB_runner) {
	legacy_auth_map := map[string]string{
		"discuss":                 "bbs_use",
		"discuss_view":            "bbs_view",
		"discuss_make_new_thread": "bbs_edit",
		"toron":                   "bbs",
		"thread_manage":           "bbs_manage",
		"thread_change":           "bbs_post_manage",
		"thread_delete":           "bbs_delete",
		"thread_setting":          "bbs_setting",
		"thread_acl":              "bbs_setting",
		"thread_comment_manage":   "bbs_comment_manage",
		"thread_comment_delete":   "bbs_comment_manage",
	}
	for old_auth, new_auth := range legacy_auth_map {
		rows := Query_DB(db, "select distinct name from alist where acl = ?", old_auth)
		names := []string{}
		for rows.Next() {
			name := ""
			if rows.Scan(&name) == nil {
				names = append(names, name)
			}
		}
		rows.Close()

		for _, name := range names {
			exists := ""
			if !QueryRow_DB(db, "select acl from alist where name = ? and acl = ? limit 1", []any{&exists}, name, new_auth) {
				Exec_DB(db, "insert into alist (name, acl) values (?, ?)", name, new_auth)
			}
			Exec_DB(db, "delete from alist where name = ? and acl = ?", name, old_auth)
		}
	}

	rows := Query_DB(db, "select title, data, type from acl")
	data_list := [][]string{}
	for rows.Next() {
		data := []string{"", "", ""}
		if rows.Scan(&data[0], &data[1], &data[2]) == nil {
			data_list = append(data_list, data)
		}
	}
	rows.Close()

	for _, data := range data_list {
		title := data[0]
		value := data[1]
		acl_type := data[2]
		if acl_type == "why" {
			continue
		}
		if acl_type == "document_edit_request_acl" {
			Exec_DB(db, "delete from acl where title = ? and data = ? and type = ?", title, value, acl_type)
			continue
		}

		values, ok := Legacy_acl_values(title, acl_type, value)
		if !ok {
			continue
		}

		Exec_DB(db, "delete from acl where title = ? and data = ? and type = ?", title, value, acl_type)
		for _, new_value := range values {
			if new_value == "" {
				continue
			}
			exist := ""
			if !QueryRow_DB(db, "select data from acl where title = ? and data = ? and type = ? limit 1", []any{&exist}, title, new_value, acl_type) {
				Exec_DB(db, "insert into acl (title, data, type) values (?, ?, ?)", title, new_value, acl_type)
			}
		}
	}
	Exec_DB(db, "delete from acl where type = 'dis'")

	Migrate_legacy_acl_rows(db, "select set_id, set_name, set_code, set_data from bbs_set where set_name in ('bbs_view_acl', 'bbs_acl', 'bbs_edit_acl', 'bbs_comment_acl', 'bbs_view_acl_all', 'bbs_acl_all', 'bbs_edit_acl_all', 'bbs_comment_acl_all')", "update bbs_set set set_data = ? where set_id = ? and set_name = ? and set_code = ?", 3)
	Migrate_legacy_acl_rows(db, "select name, coverage, data from other where name in ('bbs_view_acl_all', 'bbs_acl_all', 'bbs_edit_acl_all', 'bbs_comment_acl_all')", "update other set data = ? where name = ? and coverage = ?", 2)
	Migrate_legacy_acl_rows(db, "select id, acl from vote where user = '' and type != 'option'", "update vote set acl = ? where id = ? and user = '' and type != 'option'", 1)
}

func Update_init(db *sql.DB) {
	if err := DB_transaction(db, func(tx *sql.Tx) error {
		Migrate_legacy_acl(tx)
		return nil
	}); err != nil {
		panic(err)
	}
}

func Init_rankup_conditions(db *sql.DB) {
	initialized := ""
	if QueryRow_DB(
		db,
		"select data from other where name = 'rankup_condition_initialized' limit 1",
		[]any{&initialized},
	) {
		return
	}

	if len(Get_setting(db, "rankup_condition", "")) == 0 {
		for _, condition_data := range [][]string{
			{"trust_a", "edit 50"},
			{"trust_b", "time 30"},
			{"trust_c", "edit 50"},
			{"trust_c", "time 30"},
			{"trust_d", "edit 100"},
			{"trust_d", "time 90"},
		} {
			Exec_DB(
				db,
				"insert into other (name, data, coverage) values ('rankup_condition', ?, ?)",
				condition_data[1],
				condition_data[0],
			)
		}
	}

	Exec_DB(
		db,
		"insert into other (name, data, coverage) values ('rankup_condition_initialized', '1', '')",
	)
}

func Init_bbs_comment_count(db *sql.DB) {
	initialized := ""
	if QueryRow_DB(
		db,
		"select data from other where name = 'bbs_comment_count_initialized' limit 1",
		[]any{&initialized},
	) {
		return
	}
	log.Println("[DB] updating BBS comment count")

	rows := Query_DB(
		db,
		"select set_id, set_code from bbs_data where set_name = 'title'",
	)
	post_list := [][]string{}
	for rows.Next() {
		post_data := []string{"", ""}
		if rows.Scan(&post_data[0], &post_data[1]) == nil {
			post_list = append(post_list, post_data)
		}
	}
	rows.Close()

	for _, post_data := range post_list {
		post_id := post_data[0] + "-" + post_data[1]
		comment_count := 0
		QueryRow_DB(
			db,
			"select count(*) from bbs_data where set_name = 'comment' and set_data != '' and (set_id = ? or set_id like ?)",
			[]any{&comment_count},
			post_id,
			post_id+"-%",
		)

		current := ""
		if QueryRow_DB(
			db,
			"select set_data from bbs_data where set_name = 'comment_count' and set_id = ? and set_code = ? limit 1",
			[]any{&current},
			post_data[0],
			post_data[1],
		) {
			Exec_DB(
				db,
				"update bbs_data set set_data = ? where set_name = 'comment_count' and set_id = ? and set_code = ?",
				strconv.Itoa(comment_count),
				post_data[0],
				post_data[1],
			)
		} else {
			Exec_DB(
				db,
				"insert into bbs_data (set_name, set_id, set_code, set_data) values ('comment_count', ?, ?, ?)",
				post_data[0],
				post_data[1],
				strconv.Itoa(comment_count),
			)
		}
	}

	Exec_DB(
		db,
		"insert into other (name, data, coverage) values ('bbs_comment_count_initialized', '1', '')",
	)
	log.Printf("[DB] BBS comment count update complete: %d posts", len(post_list))
}

func Init_bbs_last_activity(db *sql.DB) {
	initialized := ""
	if QueryRow_DB(
		db,
		"select data from other where name = 'bbs_last_activity_initialized' limit 1",
		[]any{&initialized},
	) {
		return
	}

	type bbs_post_key struct {
		set_id   string
		set_code string
	}
	type bbs_comment_date struct {
		set_id string
		date   string
	}

	post_list := map[bbs_post_key]bool{}
	post_id_list := map[string]bbs_post_key{}
	post_date_list := map[bbs_post_key]string{}
	last_activity_exists := map[bbs_post_key]bool{}
	last_activity_list := map[bbs_post_key]string{}
	comment_date_list := []bbs_comment_date{}

	rows := Query_DB(
		db,
		"select set_name, set_id, set_code, set_data from bbs_data where set_name in ('title', 'date', 'comment_date', 'last_activity')",
	)
	for rows.Next() {
		var set_name_value sql.NullString
		var set_id_value sql.NullString
		var set_code_value sql.NullString
		var set_data_value sql.NullString
		if err := rows.Scan(&set_name_value, &set_id_value, &set_code_value, &set_data_value); err != nil {
			rows.Close()
			panic(err)
		}
		if !set_name_value.Valid || !set_id_value.Valid || !set_code_value.Valid {
			continue
		}
		set_name := set_name_value.String
		set_id := set_id_value.String
		set_code := set_code_value.String
		set_data := set_data_value.String

		post_key := bbs_post_key{set_id: set_id, set_code: set_code}
		switch set_name {
		case "title":
			post_list[post_key] = true
			post_id_list[set_id+"-"+set_code] = post_key
		case "date":
			post_date_list[post_key] = set_data
		case "comment_date":
			if set_data != "" {
				comment_date_list = append(comment_date_list, bbs_comment_date{set_id: set_id, date: set_data})
			}
		case "last_activity":
			last_activity_exists[post_key] = true
			if set_data != "" {
				last_activity_list[post_key] = set_data
			}
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		panic(err)
	}
	rows.Close()

	activity_list := map[bbs_post_key]string{}
	for post_key := range post_list {
		activity_list[post_key] = post_date_list[post_key]
	}
	for _, comment_date := range comment_date_list {
		comment_set_id := comment_date.set_id
		for comment_set_id != "" {
			if post_key, ok := post_id_list[comment_set_id]; ok {
				if comment_date.date > activity_list[post_key] {
					activity_list[post_key] = comment_date.date
				}
				break
			}

			last_hyphen := strings.LastIndex(comment_set_id, "-")
			if last_hyphen < 0 {
				break
			}
			comment_set_id = comment_set_id[:last_hyphen]
		}
	}

	update_count := 0
	if err := DB_transaction(db, func(tx *sql.Tx) error {
		update_stmt, err := tx.Prepare(DB_change("update bbs_data set set_data = ? where set_name = 'last_activity' and set_id = ? and set_code = ?"))
		if err != nil {
			return err
		}
		defer update_stmt.Close()

		insert_stmt, err := tx.Prepare(DB_change("insert into bbs_data (set_name, set_id, set_code, set_data) values ('last_activity', ?, ?, ?)"))
		if err != nil {
			return err
		}
		defer insert_stmt.Close()

		for post_key := range post_list {
			if last_activity_list[post_key] != "" {
				continue
			}
			activity_date := activity_list[post_key]
			if activity_date == "" {
				continue
			}

			if last_activity_exists[post_key] {
				_, err = update_stmt.Exec(activity_date, post_key.set_id, post_key.set_code)
			} else {
				_, err = insert_stmt.Exec(post_key.set_id, post_key.set_code, activity_date)
			}
			if err != nil {
				return err
			}
			update_count++
		}

		_, err = tx.Exec(DB_change("insert into other (name, data, coverage) values ('bbs_last_activity_initialized', '1', '')"))
		return err
	}); err != nil {
		panic(err)
	}
	log.Printf("[DB] BBS last activity update complete: %d posts", update_count)
}

func Init_audio_extensions(db *sql.DB) {
	initialized := ""
	if QueryRow_DB(
		db,
		"select data from other where name = 'audio_extension_initialized' limit 1",
		[]any{&initialized},
	) {
		return
	}

	extension_list := Get_ext_allow_list(db)
	for _, extension := range file_audio_extensions {
		if extension_list[extension] {
			continue
		}

		Exec_DB(
			db,
			"insert into html_filter (html, kind, plus, plus_t) values (?, 'extension', '', '')",
			extension,
		)
	}

	Exec_DB(
		db,
		"insert into other (name, data, coverage) values ('audio_extension_initialized', '1', '')",
	)
}

func Init_video_extensions(db *sql.DB) {
	initialized := ""
	if QueryRow_DB(
		db,
		"select data from other where name = 'video_extension_initialized' limit 1",
		[]any{&initialized},
	) {
		return
	}

	extension_list := Get_ext_allow_list(db)
	for _, extension := range file_video_extensions {
		if extension_list[extension] {
			continue
		}

		Exec_DB(
			db,
			"insert into html_filter (html, kind, plus, plus_t) values (?, 'extension', '', '')",
			extension,
		)
	}

	Exec_DB(
		db,
		"insert into other (name, data, coverage) values ('video_extension_initialized', '1', '')",
	)
}

func Init_document_extensions(db *sql.DB) {
	initialized := ""
	if QueryRow_DB(
		db,
		"select data from other where name = 'document_extension_initialized' limit 1",
		[]any{&initialized},
	) {
		return
	}

	extension_list := Get_ext_allow_list(db)
	for _, extension := range file_document_extensions {
		if extension_list[extension] {
			continue
		}

		Exec_DB(
			db,
			"insert into html_filter (html, kind, plus, plus_t) values (?, 'extension', '', '')",
			extension,
		)
	}

	Exec_DB(
		db,
		"insert into other (name, data, coverage) values ('document_extension_initialized', '1', '')",
	)
}

func Init_captcha(db *sql.DB) {
	values, found, err := Captcha_settings_read(db)
	if err != nil {
		log.Printf("[CAPTCHA] initialization stopped because global CAPTCHA settings are ambiguous or unreadable")
		return
	}

	provider, supported := Captcha_provider_normalize(values["recaptcha_ver"])
	if !supported {
		log.Printf("[CAPTCHA] initialization stopped because the saved provider is unsupported; review External settings")
		return
	}

	provider_changed := false
	if provider == "" {
		if strings.TrimSpace(values["recaptcha"]) != "" || strings.TrimSpace(values["sec_re"]) != "" {
			provider = "v2"
		} else {
			provider = "altcha_high"
		}
		provider_changed = true
	}

	altcha_secret_key := values["altcha_sec_re"]
	altcha_secret_key_changed := false
	legacy_altcha_secret_migration := false
	if _, altcha_enabled := Captcha_altcha_cost(provider); altcha_enabled && strings.TrimSpace(altcha_secret_key) == "" {
		if !found["altcha_sec_re"] && strings.TrimSpace(values["recaptcha"]) == "" && strings.TrimSpace(values["sec_re"]) != "" {
			altcha_secret_key = values["sec_re"]
			legacy_altcha_secret_migration = true
		} else {
			altcha_secret_key = Get_random_key(128)
		}
		altcha_secret_key_changed = true
	}

	if err := Captcha_config_validate(provider, values["recaptcha"], values["sec_re"], altcha_secret_key); err != nil {
		log.Printf("[CAPTCHA] provider configuration is incomplete; review the selected provider and its required keys in External settings")
	}
	if !provider_changed && !altcha_secret_key_changed {
		return
	}

	if err := DB_transaction(db, func(tx *sql.Tx) error {
		if provider_changed {
			if found["recaptcha_ver"] {
				if _, err := tx.Exec(DB_change(`update other set data = ? where name = ? and coverage = ''`), provider, "recaptcha_ver"); err != nil {
					return err
				}
			} else if _, err := tx.Exec(DB_change(`insert into other (name, data, coverage) values (?, ?, '')`), "recaptcha_ver", provider); err != nil {
				return err
			}
		}
		if altcha_secret_key_changed {
			if found["altcha_sec_re"] {
				if _, err := tx.Exec(DB_change(`update other set data = ? where name = ? and coverage = ''`), altcha_secret_key, "altcha_sec_re"); err != nil {
					return err
				}
			} else if _, err := tx.Exec(DB_change(`insert into other (name, data, coverage) values (?, ?, '')`), "altcha_sec_re", altcha_secret_key); err != nil {
				return err
			}
		}
		if legacy_altcha_secret_migration {
			if _, err := tx.Exec(DB_change(`update other set data = '' where name = ? and coverage = ''`), "sec_re"); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		log.Printf("[CAPTCHA] initialization failed while saving safe provider defaults: %v", err)
	}
}

// Init_altcha_secret_key 는 ALTCHA 비밀키가 비어 있는 설치를 스스로 복구한다.
// 공란/누락이면 새 키를 생성해 저장하고, 이미 값이 있으면 건드리지 않는다.
func Init_altcha_secret_key(db *sql.DB) {
	if db == nil {
		return
	}

	rows := Query_DB(
		db,
		"select coalesce(data, '') from other where name = 'altcha_sec_re' and coverage = ''",
	)
	defer rows.Close()

	has_value := false
	has_blank := false
	for rows.Next() {
		value := ""
		if err := rows.Scan(&value); err != nil {
			log.Printf("[CAPTCHA] ALTCHA secret key read failed: %v", err)
			return
		}
		if strings.TrimSpace(value) == "" {
			has_blank = true
			continue
		}
		has_value = true
	}
	if err := rows.Err(); err != nil {
		log.Printf("[CAPTCHA] ALTCHA secret key read failed: %v", err)
		return
	}

	// 이미 사용할 키가 있으면 공란 중복 행이 있어도 그대로 둔다.
	if has_value {
		return
	}

	secret_key := Get_random_key(128)
	if has_blank {
		Exec_DB(
			db,
			"update other set data = ? where name = 'altcha_sec_re' and coverage = ''",
			secret_key,
		)
	} else {
		Exec_DB(
			db,
			"insert into other (name, data, coverage) values ('altcha_sec_re', ?, '')",
			secret_key,
		)
	}

	check := ""
	QueryRow_DB(
		db,
		"select coalesce(data, '') from other where name = 'altcha_sec_re' and coverage = '' limit 1",
		[]any{&check},
	)
	if strings.TrimSpace(check) == "" {
		log.Printf("[CAPTCHA] ALTCHA secret key initialization failed")
		return
	}

	log.Printf("[CAPTCHA] ALTCHA secret key was empty; generated a new key")
}

func Always_init(db *sql.DB, version string) {
	// 버전 기입
	if err := DB_transaction(db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(DB_change("delete from other where name = \"ver\"")); err != nil {
			return err
		}
		_, err := tx.Exec(DB_change("insert into other (name, data, coverage) values ('ver', ?, '')"), version)
		return err
	}); err != nil {
		panic(err)
	}
	// legacy ban management permissions
	legacy_groups := []string{}
	legacy_rows := Query_DB(
		db,
		"select distinct name from alist where acl in ('ban_manage', 'ban') and name not in ('ban', 'ban_without_login', 'ban_without_site')",
	)
	for legacy_rows.Next() {
		name := ""
		if legacy_rows.Scan(&name) == nil && name != "" {
			legacy_groups = append(legacy_groups, name)
		}
	}
	legacy_rows.Close()

	for _, name := range legacy_groups {
		for _, acl := range []string{"edit_filter_manage", "application_manage"} {
			current := ""
			QueryRow_DB(
				db,
				"select acl from alist where name = ? and acl = ? limit 1",
				[]any{&current},
				name,
				acl,
			)
			if current == "" {
				Exec_DB(
					db,
					"insert into alist (name, acl) values (?, ?)",
					name,
					acl,
				)
			}
		}
	}
	Exec_DB(db, "delete from alist where acl = 'ban_manage'")
	Exec_DB(db, "delete from alist where acl = 'ban' and name not in ('ban', 'ban_without_login', 'ban_without_site')")

	Exec_DB(
		db,
		`delete from alist where name = "owner"`,
	)
	Exec_DB(
		db,
		`insert into alist (name, acl) values ("owner", "owner")`,
	)

	for _, auth_data := range [][]string{{"admin", "admin"}, {"user", "user"}, {"ip", "ip"}} {
		acl := ""
		QueryRow_DB(
			db,
			"select acl from alist where name = ? and acl = ? limit 1",
			[]any{&acl},
			auth_data[0],
			auth_data[1],
		)
		if acl == "" {
			Exec_DB(
				db,
				"insert into alist (name, acl) values (?, ?)",
				auth_data[0],
				auth_data[1],
			)
		}
	}

	for _, ban_data := range [][]string{{"ip", "image_view"}, {"ban", "view"}, {"ban", "login_available"}, {"ban", "image_view"}, {"ban_without_login", "view"}, {"ban_without_login", "image_view"}, {"ban_without_site", "nothing"}} {
		ban_acl := ""
		QueryRow_DB(
			db,
			"select acl from alist where name = ? and acl = ? limit 1",
			[]any{&ban_acl},
			ban_data[0], ban_data[1],
		)
		if ban_acl == "" {
			Exec_DB(
				db,
				"insert into alist (name, acl) values (?, ?)",
				ban_data[0], ban_data[1],
			)
		}
	}
	for _, trust_name := range []string{"email_verified", "up_to_level_10", "up_to_level_3", "trust_a", "trust_b", "trust_c", "trust_d"} {
		trust_acl := ""
		QueryRow_DB(
			db,
			"select acl from alist where name = ? and acl = ? limit 1",
			[]any{&trust_acl},
			trust_name, trust_name,
		)
		if trust_acl == "" {
			Exec_DB(
				db,
				"insert into alist (name, acl) values (?, ?)",
				trust_name, trust_name,
			)
		}
	}
	Init_rankup_conditions(db)
	Init_bbs_comment_count(db)
	Init_dedupe_duplicate_rows(db)
	Init_bbs_last_activity(db)
	Init_audio_extensions(db)
	Init_video_extensions(db)
	Init_document_extensions(db)
	Init_captcha(db)
	Init_altcha_secret_key(db)
	Exec_DB(
		db,
		"update rb set end = ? where ongoing = '1' and band in ('', 'private', 'regex', 'cidr') and (end = '' or end = '0')",
		Get_auth_default_end_date(),
	)
	legacy_user_bans := [][]string{}
	rows := Query_DB(
		db,
		"select block, login, end from rb where (band = '' or band = 'private') and ongoing = '1' order by today",
	)
	for rows.Next() {
		ban_data := []string{"", "", ""}
		if rows.Scan(&ban_data[0], &ban_data[1], &ban_data[2]) == nil {
			legacy_user_bans = append(legacy_user_bans, ban_data)
		}
	}
	rows.Close()
	for _, ban_data := range legacy_user_bans {
		user_id := ""
		user_exists := IP_or_user(ban_data[0])
		if !user_exists {
			user_exists = QueryRow_DB(db, "select id from user_set where id = ? limit 1", []any{&user_id}, ban_data[0])
		}
		if !user_exists {
			continue
		}
		auth := Get_ban_auth_group(db, ban_data[1])
		Exec_DB(db, "delete from user_set where id = ? and name = 'acl'", ban_data[0])
		Exec_DB(db, "insert into user_set (id, name, data) values (?, 'acl', ?)", ban_data[0], auth)
		Exec_DB(db, "delete from user_set where id = ? and name = 'acl_end'", ban_data[0])
		if ban_data[2] != "" && ban_data[2] != "release" {
			Exec_DB(db, "insert into user_set (id, name, data) values (?, 'acl_end', ?)", ban_data[0], ban_data[2])
		}
	}

	length := 0
	QueryRow_DB(
		db,
		`select count(*) from bbs_set where set_id = "0" and set_name = "bbs_name"`,
		[]any{&length},
	)

	if length > 1 {
		Exec_DB(
			db,
			`delete from bbs_set where set_id = "0" and set_name = "bbs_name"`,
		)
		Exec_DB(
			db,
			`delete from bbs_set where set_id = "0" and set_name = "bbs_type"`,
		)

		length = 0
	}

	if length == 0 {
		Exec_DB(
			db,
			`insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_name', '', '0', 'document_comment')`,
		)
		Exec_DB(
			db,
			`insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_type', '', '0', 'comment')`,
		)
	}

	length = 0
	QueryRow_DB(
		db,
		`select count(*) from bbs_set where set_id = "-1" and set_name = "bbs_name"`,
		[]any{&length},
	)
	if length > 1 {
		Exec_DB(db, `delete from bbs_set where set_id = "-1"`)
		length = 0
	}
	if length == 0 {
		Exec_DB(
			db,
			`insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_name', '', '-1', 'thread')`,
		)
		Exec_DB(
			db,
			`insert into bbs_set (set_name, set_code, set_id, set_data) values ('bbs_type', '', '-1', 'thread')`,
		)
	}
	for _, value := range [][]string{
		{"bbs_name", "report_bbs"},
		{"bbs_type", "comment"},
		{"bbs_markup", "plain"},
		{"bbs_view_acl", "bbs_manage"},
	} {
		length = 0
		QueryRow_DB(
			db,
			"select count(*) from bbs_set where set_id = ? and set_code = '' and set_name = ?",
			[]any{&length},
			"-2",
			value[0],
		)
		if length == 0 {
			Exec_DB(db, "insert into bbs_set (set_name, set_code, set_id, set_data) values (?, '', '-2', ?)", value[0], value[1])
		} else {
			Exec_DB(db, "update bbs_set set set_data = ? where set_id = '-2' and set_code = '' and set_name = ?", value[1], value[0])
		}
	}

	// DB 저장 모드에서는 업로드 파일이 file_blob 테이블에 들어가므로
	// 로컬 이미지 디렉터리를 만들지 않는다(읽기 전용 파일시스템 대응).
	if Get_file_storage_type(db) != "db" {
		image_url := Get_image_url(db)
		exists_folder := false

		_, err := os.Stat(image_url)
		if err == nil {
			exists_folder = true
		}

		if !exists_folder {
			if err := os.MkdirAll(image_url, 0o755); err != nil {
				panic(fmt.Errorf("image directory creation failed: %w", err))
			}
		}
	}

	key := ""
	exists := QueryRow_DB(
		db,
		`select data from other where name = "key"`,
		[]any{&key},
	)
	if !exists {
		Exec_DB(
			db,
			`insert into other (name, data, coverage) values ("key", ?, "")`,
			Get_random_key(128),
		)
	}

	session_key := ""
	exists = QueryRow_DB(
		db,
		`select data from other where name = "session_key"`,
		[]any{&session_key},
	)
	if !exists {
		Exec_DB(
			db,
			`insert into other (name, data, coverage) values ("session_key", ?, "")`,
			Get_random_key(128),
		)
	}

	salt := ""
	exists = QueryRow_DB(
		db,
		`select data from other where name = "salt_key"`,
		[]any{&salt},
	)
	if !exists {
		Exec_DB(
			db,
			`insert into other (name, data, coverage) values ("salt_key", ?, "")`,
			Get_random_key(4),
		)
	}

	document_count := ""
	exists = QueryRow_DB(
		db,
		`select data from other where name = "count_all_title"`,
		[]any{&document_count},
	)
	if !exists {
		Exec_DB(
			db,
			`insert into other (name, data, coverage) values ("count_all_title", "0", "")`,
		)
	}
}

// DB_make_Postgres creates the target database. CREATE DATABASE cannot run
// inside a transaction, so it is executed directly.
func DB_make_Postgres(db *sql.DB, new_db_set map[string]string) error {
	name := new_db_set["db_name"]
	if name == "" {
		name = "data"
	}
	for _, ch := range name {
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_') {
			return fmt.Errorf("invalid postgres database name: %s", name)
		}
	}

	exists := false
	// DB_change_skip: PostgreSQL 카탈로그 조회 (방언 변환 불필요)
	if err := db.QueryRow(`select exists (select 1 from pg_database where datname = $1)`, name).Scan(&exists); err != nil {
		return fmt.Errorf("postgres database check: %w", err)
	}
	if !exists {
		// DB_change_skip: PostgreSQL DDL (식별자 인용을 방언 변환이 건드리면 안 됨)
		if _, err := db.Exec(`create database "` + name + `"`); err != nil {
			return fmt.Errorf("postgres database create: %w", err)
		}
	}

	return nil
}

// Init_dedupe_duplicate_rows removes duplicated setting rows that older builds
// could leave behind (same name+coverage in "other", same name+id in
// "user_set"). The last row read wins, so reads stop being arbitrary. It runs
// once and is recorded with a marker like the other data repairs.
func Init_dedupe_duplicate_rows(db *sql.DB) {
	initialized := ""
	if QueryRow_DB(
		db,
		"select data from other where name = 'duplicate_rows_dedupe_initialized' limit 1",
		[]any{&initialized},
	) {
		return
	}

	type duplicate_key struct {
		first_column  string
		second_column string
	}
	targets := []duplicate_key{{"name", "coverage"}, {"name", "id"}}
	removed := 0

	for _, target := range targets {
		table_name := "other"
		if target.second_column == "id" {
			table_name = "user_set"
		}

		keys := Query_DB(
			db,
			"select "+target.first_column+", "+target.second_column+" from "+table_name+
				" group by "+target.first_column+", "+target.second_column+
				" having count(*) > 1",
		)
		type key_pair struct{ first, second string }
		duplicate_keys := []key_pair{}
		for keys.Next() {
			first := ""
			second := ""
			if err := keys.Scan(&first, &second); err == nil {
				duplicate_keys = append(duplicate_keys, key_pair{first, second})
			}
		}
		keys.Close()

		for _, key := range duplicate_keys {
			values := []string{}
			rows := Query_DB(
				db,
				"select data from "+table_name+" where "+target.first_column+" = ? and "+target.second_column+" = ?",
				key.first,
				key.second,
			)
			for rows.Next() {
				value := ""
				if err := rows.Scan(&value); err == nil {
					values = append(values, value)
				}
			}
			rows.Close()
			if len(values) < 2 {
				continue
			}
			keep := values[len(values)-1]
			if err := DB_transaction(db, func(tx *sql.Tx) error {
				if _, err := tx.Exec(
					DB_change("delete from "+table_name+" where "+target.first_column+" = ? and "+target.second_column+" = ?"),
					key.first,
					key.second,
				); err != nil {
					return err
				}
				if table_name == "other" {
					_, err := tx.Exec(
						DB_change("insert into other (name, coverage, data) values (?, ?, ?)"),
						key.first,
						key.second,
						keep,
					)
					return err
				}
				_, err := tx.Exec(
					DB_change("insert into user_set (name, id, data) values (?, ?, ?)"),
					key.first,
					key.second,
					keep,
				)
				return err
			}); err != nil {
				log.Printf("[DB WARNING] duplicate row cleanup failed for %s=%q: %v", target.first_column, key.first, err)
				continue
			}
			removed += len(values) - 1
		}
	}

	// 게시판 카운터(댓글/추천/조회)도 이동·동시성 문제로 중복 행이 생길 수 있다.
	// 글별로 하나만 남기고 가장 큰 숫자를 유지한다.
	counter_names := []string{"comment_count", "tabom_count", "tabom_down_count", "view_count"}
	counter_keys := Query_DB(
		db,
		"select set_id, set_code, set_name, count(*) from bbs_data where set_name in ('comment_count', 'tabom_count', 'tabom_down_count', 'view_count') group by set_id, set_code, set_name having count(*) > 1",
	)
	type counter_key struct{ set_id, set_code, set_name string }
	duplicate_counters := []counter_key{}
	for counter_keys.Next() {
		key := counter_key{}
		count := 0
		if err := counter_keys.Scan(&key.set_id, &key.set_code, &key.set_name, &count); err == nil {
			duplicate_counters = append(duplicate_counters, key)
		}
	}
	counter_keys.Close()
	for _, key := range duplicate_counters {
		best := 0
		rows := Query_DB(
			db,
			"select set_data from bbs_data where set_name = ? and set_id = ? and set_code = ?",
			key.set_name,
			key.set_id,
			key.set_code,
		)
		for rows.Next() {
			value := ""
			if err := rows.Scan(&value); err == nil {
				if numeric := Str_to_int(value); numeric > best {
					best = numeric
				}
			}
		}
		rows.Close()
		_ = counter_names
		if err := DB_transaction(db, func(tx *sql.Tx) error {
			if _, err := tx.Exec(
				DB_change("delete from bbs_data where set_name = ? and set_id = ? and set_code = ?"),
				key.set_name,
				key.set_id,
				key.set_code,
			); err != nil {
				return err
			}
			_, err := tx.Exec(
				DB_change("insert into bbs_data (set_name, set_id, set_code, set_data) values (?, ?, ?, ?)"),
				key.set_name,
				key.set_id,
				key.set_code,
				strconv.Itoa(best),
			)
			return err
		}); err != nil {
			log.Printf("[DB WARNING] duplicate counter cleanup failed for %s/%s: %v", key.set_id, key.set_code, err)
			continue
		}
		removed++
	}

	if removed > 0 {
		log.Printf("[DB] removed %d duplicated rows", removed)
	}
	Exec_DB(db, "insert into other (name, data, coverage) values ('duplicate_rows_dedupe_initialized', '1', '')")
}
