package tool

import (
	"crypto/sha3"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
)

// Vote_is_secret reports whether the vote type stores voter identities only as
// salted hashes. Existing public and private vote types keep their old
// behaviour.
func Vote_is_secret(vote_type string) bool {
	return vote_type == "secret_open" || vote_type == "secret_close"
}

func Vote_identity_hash(salt string, identity string) string {
	hash := sha3.Sum256([]byte(salt + "\x00" + identity))
	return hex.EncodeToString(hash[:])
}

func Vote_identity_key(db *sql.DB, id string, vote_type string, identity string) string {
	if !Vote_is_secret(vote_type) {
		return identity
	}
	return Vote_identity_hash(Get_vote_value(db, id, "hash_salt"), identity)
}

func Vote_user_exists(db *sql.DB, id string, vote_type string, identity string) bool {
	value := ""
	return QueryRow_DB(
		db,
		"select user from vote where id = ? and user = ?",
		[]any{&value},
		id,
		Vote_identity_key(db, id, vote_type, identity),
	)
}

// Vote_owner_matches checks the hashed owner for new secret votes and falls
// back to the legacy raw open_user row for existing votes.
func Vote_owner_matches(db *sql.DB, id string, identity string) bool {
	owner_hash := Get_vote_value(db, id, "open_user_hash")
	if owner_hash != "" {
		salt := Get_vote_value(db, id, "hash_salt")
		identity_hash := Vote_identity_hash(salt, identity)
		return subtle.ConstantTimeCompare([]byte(owner_hash), []byte(identity_hash)) == 1
	}

	owner := Get_vote_value(db, id, "open_user")
	return owner != "" && owner == identity
}
