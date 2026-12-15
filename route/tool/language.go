package tool

import (
	"database/sql"
	"log"
	"sync"

	lang_data "opennamu/lang"
)

var global_lang_data = map[string]string{}
var global_lang_load = map[string]bool{}
var global_lang_lock sync.RWMutex

var lang_db_lock sync.RWMutex
var lang_db_pool *sql.DB
var lang_db_key string

func Db_identity_key() string {
	key := Get_DB_type() + "|" + db_set["db_name"]
	if Get_DB_type() == "mysql" {
		key += "|" + db_set["db_mysql_user"] + "|" + db_set["db_mysql_pw"] +
			"|" + db_set["db_mysql_host"] + "|" + db_set["db_mysql_port"]
	}
	return key
}

func Ensure_lang_db_locked(identity string) *sql.DB {
	if lang_db_pool != nil && lang_db_key == identity {
		return lang_db_pool
	}

	old := lang_db_pool
	lang_db_pool = DB_connect()
	lang_db_key = identity
	if old != nil {
		_ = old.Close()
	}

	return lang_db_pool
}

func Get_language_shared(key string, safe bool) string {
	identity := Db_identity_key()

	lang_db_lock.RLock()
	if lang_db_pool != nil && lang_db_key == identity {
		defer lang_db_lock.RUnlock()
		return Get_language(lang_db_pool, key, safe)
	}
	lang_db_lock.RUnlock()

	lang_db_lock.Lock()
	defer lang_db_lock.Unlock()
	db := Ensure_lang_db_locked(Db_identity_key())
	return Get_language(db, key, safe)
}

func Get_lang_db() *sql.DB {
	lang_db_lock.Lock()
	defer lang_db_lock.Unlock()
	return Ensure_lang_db_locked(Db_identity_key())
}

func Get_language(db *sql.DB, data string, safe bool) string {
	language := "ko-KR"
	Query_row_DB(
		db,
		"select data from other where name = 'language'",
		[]any{&language},
	)

	lang_value, ok := Get_lang_cache(language, data)
	if !ok {
		Load_lang_data(language)
		lang_value, ok = Get_lang_cache(language, data)
	}

	if ok {
		if safe {
			return lang_value
		} else {
			return HTML_escape(lang_value)
		}
	}
	if language != "ko-KR" {
		fallback, fallback_ok := Get_lang_cache("ko-KR", data)
		if !fallback_ok {
			Load_lang_data("ko-KR")
			fallback, fallback_ok = Get_lang_cache("ko-KR", data)
		}
		if fallback_ok {
			if safe {
				return fallback
			}
			return HTML_escape(fallback)
		}
	}
	log.Default().Println(data + " (" + language + ")")
	return data + " (" + language + ")"
}

func Get_lang_cache(language string, data string) (string, bool) {
	global_lang_lock.RLock()
	defer global_lang_lock.RUnlock()

	lang_value, ok := global_lang_data[language+"_"+data]
	return lang_value, ok
}

func Load_lang_data(language string) {
	global_lang_lock.RLock()
	lang_load := global_lang_load[language]
	global_lang_lock.RUnlock()
	if lang_load {
		return
	}

	raw, err := lang_data.Read(language)
	if err != nil && language != "ko-KR" {
		raw, err = lang_data.Read("ko-KR")
	}
	if err != nil {
		panic(err)
	}

	lang_json := map[string]string{}
	if err := json.Unmarshal(raw, &lang_json); err != nil {
		panic(err)
	}

	global_lang_lock.Lock()
	defer global_lang_lock.Unlock()

	for k, v := range lang_json {
		global_lang_data[language+"_"+k] = v
	}
	global_lang_load[language] = true
}
