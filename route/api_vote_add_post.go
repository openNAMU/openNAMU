package route

import (
	"database/sql"
	stdjson "encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"opennamu/route/tool"
)

// Api_vote_add_result는 투표 생성 결과다.
type Api_vote_add_result struct {
	Response tool.Api_status `json:"response"`
	Id       string          `json:"data,omitempty"`
}

func Api_vote_add_post(config tool.Config, data string) (Api_vote_add_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_vote_add_result{}
	if !tool.Check_permission(db, "vote", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	values := url.Values{}
	if strings.TrimSpace(data) != "" {
		if err := stdjson.Unmarshal([]byte(data), &values); err != nil {
			parsed, parse_err := url.ParseQuery(data)
			if parse_err != nil {
				return return_data, tool.Api_error_general("invalid data")
			}
			values = parsed
		}
	}

	name := strings.TrimSpace(values.Get("name"))
	subject := values.Get("subject")
	options := Vote_options(values.Get("data"))
	if name == "" || len(options) < 2 {
		return return_data, tool.Api_error_general("invalid data")
	}

	for index := range options {
		options[index] = strings.TrimSpace(options[index])
		if options[index] == "" {
			return return_data, tool.Api_error_general("invalid data")
		}
	}

	acl := strings.TrimSpace(values.Get("acl_select"))
	if !Acl_value_valid(db, acl) {
		return return_data, tool.Api_error_general("invalid acl")
	}

	date := strings.TrimSpace(values.Get("date"))
	if date != "" {
		if parsed_date, err := time.Parse("2006-01-02", date); err != nil || parsed_date.Before(time.Now().AddDate(0, 0, -1)) {
			return return_data, tool.Api_error_general("invalid date")
		}
	}

	id := ""
	type_data := "n_open"
	secret_selected := values.Get("secret_select") == "Y" || values.Get("secret_select") == "on" || values.Get("secret") == "1"
	if secret_selected {
		type_data = "secret_open"
	} else if values.Get("open_select") == "Y" || values.Get("open_select") == "on" || values.Get("open") == "1" {
		type_data = "open"
	}

	if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
		last_id := "0"
		tool.QueryRow_DB(tx, "select id from vote where type != 'option' order by id + 0 desc limit 1", []any{&last_id})
		id = strconv.Itoa(tool.Str_to_int(last_id) + 1)

		if _, err := tx.Exec(
			tool.DB_change("insert into vote (name, id, subject, data, user, type, acl) values (?, ?, ?, ?, '', ?, ?)"),
			name,
			id,
			subject,
			strings.Join(options, "\n"),
			type_data,
			acl,
		); err != nil {
			return err
		}
		if type_data == "secret_open" {
			salt := tool.Get_random_key(32)
			if _, err := tx.Exec(
				tool.DB_change("insert into vote (name, id, subject, data, user, type, acl) values ('hash_salt', ?, '', ?, '', 'option', '')"),
				id,
				salt,
			); err != nil {
				return err
			}
			if _, err := tx.Exec(
				tool.DB_change("insert into vote (name, id, subject, data, user, type, acl) values ('open_user_hash', ?, '', ?, '', 'option', '')"),
				id,
				tool.Vote_identity_hash(salt, config.IP),
			); err != nil {
				return err
			}
		} else if _, err := tx.Exec(
			tool.DB_change("insert into vote (name, id, subject, data, user, type, acl) values ('open_user', ?, '', ?, '', 'option', '')"),
			id,
			config.IP,
		); err != nil {
			return err
		}
		if values.Get("limitless") == "" && values.Get("limitless") != "Y" && date != "" {
			if _, err := tx.Exec(
				tool.DB_change("insert into vote (name, id, subject, data, user, type, acl) values ('end_date', ?, '', ?, '', 'option', '')"),
				id,
				date,
			); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		panic(err)
	}

	return_data.Response = tool.Api_status_ok
	return_data.Id = id

	return return_data, nil
}
