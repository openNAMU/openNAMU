package tool

import (
	"crypto/sha256"
	"crypto/sha512"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/memstore"
	"github.com/gin-gonic/gin"
	gorilla_sessions "github.com/gorilla/sessions"
)

const session_cookie_name = "opennamu_session"

func Session_middleware() gin.HandlerFunc {
	secret := os.Getenv("NAMU_SESSION_KEY")
	if secret == "" {
		db := DB_shared_connect()
		Query_row_DB(db, `select data from other where name = "session_key"`, []any{&secret})
		DB_close(db)
	}
	if secret == "" {
		secret = Get_random_key(128)
	}
	auth_key := sha512.Sum512([]byte(secret))
	encryption_key := sha256.Sum256([]byte("opennamu-session:" + secret))

	store := memstore.NewStore(auth_key[:], encryption_key[:])
	store.Options(Session_options(false))

	return sessions.Sessions(session_cookie_name, store)
}

func Get_session(c *gin.Context) sessions.Session {
	session := sessions.Default(c)
	session.Options(Session_options(Is_https(c)))

	return session
}

func Session_options(secure bool) sessions.Options {
	return sessions.Options{
		Path:     Base_cookie_path(),
		MaxAge:   0,
		Secure:   secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

type Session_accessor interface {
	Session() *gorilla_sessions.Session
}

const Session_pending_key_ttl_seconds int64 = 10 * 60

func Session_pending_key_stamp(session sessions.Session, name string) {
	session.Set(name, time.Now().Unix())
}

func Session_pending_key_expired(session sessions.Session, name string) bool {
	stamp, _ := session.Get(name).(int64)
	return stamp <= 0 || time.Now().Unix()-stamp > Session_pending_key_ttl_seconds
}

func Session_options_from_cookie(options *gorilla_sessions.Options) sessions.Options {
	return sessions.Options{
		Path:     options.Path,
		Domain:   options.Domain,
		MaxAge:   options.MaxAge,
		Secure:   options.Secure,
		HttpOnly: options.HttpOnly,
		SameSite: options.SameSite,
	}
}

func Destroy_session(session sessions.Session) error {
	accessor, ok := session.(Session_accessor)
	if !ok {
		session.Clear()
		return session.Save()
	}
	options := Session_options_from_cookie(accessor.Session().Options)
	options.MaxAge = -1
	session.Options(options)
	return session.Save()
}

func Rotate_session(session sessions.Session) error {
	accessor, ok := session.(Session_accessor)
	if !ok {
		session.Clear()
		return session.Save()
	}
	inner := accessor.Session()
	original_options := Session_options_from_cookie(inner.Options)
	expired_options := original_options
	expired_options.MaxAge = -1
	session.Options(expired_options)
	if err := session.Save(); err != nil {
		return err
	}
	session.Options(original_options)
	inner.ID = ""
	return nil
}

func Is_https(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	peer, ok := Parse_remote_addr(c.Request.RemoteAddr)
	if !ok || !Is_trusted_peer(peer) {
		return false
	}
	return strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}
