package tool

import (
	"crypto/sha256"
	"crypto/sha3"
	"database/sql"
	"encoding/hex"
)

func Get_main_encode(db *sql.DB) string {
	encode := ""
	Query_row_DB(
		db,
		`select data from other where name = "encode"`,
		[]any{&encode},
	)

	if encode == "" {
		encode = "sha3"
	}

	return encode
}

func Password_encode(db *sql.DB, password string, encode string) string {
	if encode == "" {
		encode = Get_main_encode(db)
	}

	switch encode {
	case "sha256":
		hash_data := sha256.Sum256([]byte(password))
		return hex.EncodeToString(hash_data[:])
	case "sha3":
		hash_data := sha3.Sum256([]byte(password))
		return hex.EncodeToString(hash_data[:])
	case "sha3-512":
		hash_data := sha3.Sum512([]byte(password))
		return hex.EncodeToString(hash_data[:])
	}

	salt_key := ""
	Query_row_DB(
		db,
		`select data from other where name = "salt_key"`,
		[]any{&salt_key},
	)

	salted_password := password + salt_key

	if encode == "sha3-salt" {
		hash_data := sha3.Sum256([]byte(salted_password))
		return hex.EncodeToString(hash_data[:])
	}

	hash_data := sha3.Sum512([]byte(salted_password))
	return hex.EncodeToString(hash_data[:])
}

func Get_user_encode(db *sql.DB, id string) string {
	encode := ""
	Query_row_DB(
		db,
		`select data from user_set where id = ? and name = "encode"`,
		[]any{&encode},
		id,
	)

	if encode == "" {
		encode = Get_main_encode(db)
	}

	return encode
}

func Password_check(db *sql.DB, id string, password string) bool {
	db_password := ""

	Query_row_DB(
		db,
		`select data from user_set where id = ? and name = 'pw'`,
		[]any{&db_password},
		id,
	)

	password_encode := Password_encode(db, password, Get_user_encode(db, id))

	return db_password == password_encode
}
