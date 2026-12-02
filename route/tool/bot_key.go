package tool

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Bot_identity_context_key carries the verified bot key owner for one request.
// Only Bot_key_middleware sets it, and only for /api/ requests, so web routes
// keep using the session/IP identity.
const Bot_identity_context_key = "opennamu_bot_user"

const bot_key_user_set_name = "bot_key"
const bot_key_prefix_size = 8
const bot_key_secret_size = 43
const bot_key_max_count = 10
const bot_key_label_size = 64
const bot_key_touch_interval = time.Hour

// Bot_key_record is stored as JSON in user_set.data. Only the hash is kept, so
// a database leak does not expose usable keys.
type Bot_key_record struct {
	User      string `json:"-"`
	Owner     string `json:"owner"`
	Hash      string `json:"hash"`
	Label     string `json:"label"`
	Read_only bool   `json:"read_only"`
	Created   string `json:"created"`
	Last_used string `json:"last_used"`
}

// Bot_key_clean_label keeps stored labels short and free of control characters.
func Bot_key_clean_label(label string) string {
	label = strings.Map(func(letter rune) rune {
		if letter == '\n' || letter == '\r' || letter == '\t' {
			return ' '
		}
		if letter < ' ' {
			return -1
		}

		return letter
	}, strings.TrimSpace(label))

	letters := []rune(label)
	if len(letters) > bot_key_label_size {
		label = string(letters[:bot_key_label_size])
	}

	return strings.TrimSpace(label)
}

// Bot_key_secret returns a random key secret, or false when the system random
// source fails. A failure must not silently produce a weak key.
func Bot_key_secret() (string, bool) {
	secret := Get_random_key(bot_key_secret_size)

	// Get_random_key falls back to "0" when the system random source fails, so
	// an all-zero secret means "no entropy" here.
	if secret == "" || strings.Trim(secret, "0") == "" {
		return "", false
	}

	return secret, true
}

// Bot_key_hash hashes a key secret for storage and comparison.
func Bot_key_hash(secret string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(secret)))
	return hex.EncodeToString(sum[:])
}

// Bot_key_prefix returns the lookup prefix of a stored hash.
func Bot_key_prefix(hash string) string {
	if len(hash) < bot_key_prefix_size {
		return hash
	}

	return hash[:bot_key_prefix_size]
}

// Bot_key_display builds the key the user sees once: onb_<prefix>_<secret>.
func Bot_key_display(secret string) string {
	return "onb_" + Bot_key_prefix(Bot_key_hash(secret)) + "_" + secret
}

// Bot_key_parse splits a presented key into its lookup prefix and secret.
func Bot_key_parse(key string) (string, string, bool) {
	key = strings.TrimSpace(key)
	parts := strings.Split(key, "_")
	if len(parts) != 3 || parts[0] != "onb" {
		return "", "", false
	}
	if len(parts[1]) != bot_key_prefix_size || parts[2] == "" {
		return "", "", false
	}

	return parts[1], parts[2], true
}

// Bot_key_make issues a key for the user and returns the plain text once.
func Bot_key_make(db *sql.DB, user_id string, label string, read_only bool) (string, string) {
	user_id = strings.TrimSpace(user_id)
	if user_id == "" || !Get_user_set_exists(db, user_id, "pw") {
		return "", "not exist"
	}

	label = Bot_key_clean_label(label)

	count := len(Get_bot_key_list(db, user_id))
	if count >= bot_key_max_count {
		return "", "too many"
	}

	secret := ""
	for attempt := 0; attempt < 5; attempt++ {
		generated, ok := Bot_key_secret()
		if !ok {
			return "", "error"
		}

		candidate := Bot_key_record{
			Owner:     user_id,
			Hash:      Bot_key_hash(generated),
			Label:     label,
			Read_only: read_only,
			Created:   time.Now().Format("2006-01-02 15:04:05"),
		}
		data, err := json.Marshal(candidate)
		if err != nil {
			return "", "error"
		}

		// The row id is the lookup prefix, so verification is one indexed read.
		result, err := db.Exec(
			DB_change("insert into user_set (id, name, data) values (?, ?, ?)"),
			Bot_key_prefix(candidate.Hash),
			bot_key_user_set_name,
			string(data),
		)
		if err != nil {
			continue
		}
		if count, err := result.RowsAffected(); err == nil && count == 0 {
			continue
		}

		secret = generated
		break
	}
	if secret == "" {
		return "", "error"
	}

	return Bot_key_display(secret), "ok"
}

// Bot_key_verify resolves a presented key to its owner. Comparison is constant
// time over the stored hash.
func Bot_key_verify(db *sql.DB, key string) (string, bool, bool) {
	prefix, secret, valid := Bot_key_parse(key)
	if !valid {
		return "", false, false
	}

	hash := Bot_key_hash(secret)
	data := ""
	if !QueryRow_DB(
		db,
		"select data from user_set where id = ? and name = ? limit 1",
		[]any{&data},
		prefix,
		bot_key_user_set_name,
	) {
		return "", false, false
	}

	record := Bot_key_record{}
	if json.Unmarshal([]byte(data), &record) != nil || record.Owner == "" {
		return "", false, false
	}
	if subtle.ConstantTimeCompare([]byte(record.Hash), []byte(hash)) != 1 {
		return "", false, false
	}

	// The account behind the key must still exist; a removed account must not
	// keep acting with the anonymous IP permissions.
	if !Get_user_set_exists(db, record.Owner, "pw") {
		return "", false, false
	}

	Bot_key_touch(db, prefix, data)

	return record.Owner, record.Read_only, true
}

// Bot_key_touch records the last use at most once per interval, so a busy bot
// does not write on every request.
func Bot_key_touch(db *sql.DB, prefix string, old_data string) {
	record := Bot_key_record{}
	if json.Unmarshal([]byte(old_data), &record) != nil {
		return
	}

	now := time.Now()
	if record.Last_used != "" {
		last_used, err := time.ParseInLocation("2006-01-02 15:04:05", record.Last_used, time.Local)
		if err == nil && now.Sub(last_used) < bot_key_touch_interval {
			return
		}
	}

	record.Last_used = now.Format("2006-01-02 15:04:05")
	raw, err := json.Marshal(record)
	if err != nil {
		return
	}

	// Best effort: a failed bookkeeping write must not fail the API request.
	_, _ = db.Exec(
		DB_change("update user_set set data = ? where id = ? and name = ? and data = ?"),
		string(raw),
		prefix,
		bot_key_user_set_name,
		old_data,
	)
}

// Get_bot_key_list returns the keys of one user, or every key when user_id is
// empty.
func Get_bot_key_list(db *sql.DB, user_id string) []Bot_key_record {
	query := "select id, data from user_set where name = ?"
	values := []any{bot_key_user_set_name}

	rows := Query_DB(db, query, values...)
	defer rows.Close()

	data_list := []Bot_key_record{}
	for rows.Next() {
		record := Bot_key_record{}
		prefix := ""
		data := ""
		if rows.Scan(&prefix, &data) != nil {
			continue
		}
		if json.Unmarshal([]byte(data), &record) != nil {
			continue
		}
		if user_id != "" && record.Owner != user_id {
			continue
		}

		record.User = record.Owner
		record.Hash = prefix
		data_list = append(data_list, record)
	}

	return data_list
}

// Bot_key_revoke removes one key (prefix) or every key of the user. An empty
// user_id together with an empty prefix removes every key.
func Bot_key_revoke(db *sql.DB, user_id string, prefix string) int {
	if strings.TrimSpace(prefix) != "" {
		data := ""
		if !QueryRow_DB(
			db,
			"select data from user_set where id = ? and name = ? limit 1",
			[]any{&data},
			prefix,
			bot_key_user_set_name,
		) {
			return 0
		}
		record := Bot_key_record{}
		if json.Unmarshal([]byte(data), &record) != nil {
			return 0
		}
		if user_id != "" && record.Owner != user_id {
			return 0
		}

		result, err := db.Exec(
			DB_change("delete from user_set where id = ? and name = ? and data = ?"),
			prefix,
			bot_key_user_set_name,
			data,
		)
		if err != nil {
			return 0
		}
		count, err := result.RowsAffected()
		if err != nil {
			return 0
		}

		return int(count)
	}

	rows := Query_DB(db, "select id, data from user_set where name = ?", bot_key_user_set_name)
	defer rows.Close()

	matches := [][2]string{}
	for rows.Next() {
		var prefix_key string
		var data string
		if rows.Scan(&prefix_key, &data) != nil {
			continue
		}
		record := Bot_key_record{}
		if json.Unmarshal([]byte(data), &record) != nil {
			continue
		}
		if user_id != "" && record.Owner != user_id {
			continue
		}

		matches = append(matches, [2]string{prefix_key, data})
	}
	rows.Close()

	removed := 0
	for _, match := range matches {
		result, err := db.Exec(
			DB_change("delete from user_set where id = ? and name = ? and data = ?"),
			match[0],
			bot_key_user_set_name,
			match[1],
		)
		if err != nil {
			continue
		}

		count, err := result.RowsAffected()
		if err == nil {
			removed += int(count)
		}
	}

	return removed
}

// Bot_key_from_request reads a key from the Authorization or bot key header.
// Keys in the query string or body are deliberately not accepted.
func Bot_key_from_request(c *gin.Context) string {
	auth_header := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(auth_header) > len("bearer ") && strings.EqualFold(auth_header[:len("bearer ")], "bearer ") {
		key := strings.TrimSpace(auth_header[len("bearer "):])
		if strings.HasPrefix(key, "onb_") {
			return key
		}
	}

	key := strings.TrimSpace(c.GetHeader("X-OpenNAMU-Bot-Key"))
	if strings.HasPrefix(key, "onb_") {
		return key
	}

	return ""
}

// Bot_key_middleware authenticates /api/ requests that present a bot key. It
// never touches other paths and does nothing when no key is presented.
func Bot_key_middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Next()
			return
		}

		key := Bot_key_from_request(c)
		if key == "" {
			c.Next()
			return
		}

		db := DB_connect()
		user_id, read_only, valid := Bot_key_verify(db, key)
		DB_close(db)

		if !valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, map[string]any{
				"response": "require auth",
				"data":     "bot key",
			})
			return
		}

		if read_only && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.AbortWithStatusJSON(http.StatusForbidden, map[string]any{
				"response": "require auth",
				"data":     "bot key read only",
			})
			return
		}

		c.Set(Bot_identity_context_key, user_id)
		c.Next()
	}
}
