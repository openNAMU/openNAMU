package main

import (
	"net/http"
	"strings"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

func Register_access_routes(r *gin.Engine) {
	r.GET("/wiki_access", func(c *gin.Context) {
		data := route.View_wiki_access(Make_route_config(c))
		Write_data(c, http.StatusForbidden, "text/html; charset=utf-8", []byte(data))
	})

	r.POST("/wiki_access", func(c *gin.Context) {
		password := c.PostForm("password")
		if !route.Check_wiki_access(password) {
			c.Redirect(http.StatusFound, tool.Url_with_base_path("/wiki_access"))
			return
		}

		http.SetCookie(c.Writer, &http.Cookie{
			Name:     "opennamu_wiki_access",
			Value:    tool.Url_parser(password),
			Path:     tool.Base_cookie_path(),
			HttpOnly: false,
			SameSite: http.SameSiteLaxMode,
		})
		next := c.PostForm("next")
		if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\r\n\\") {
			next = "/"
		}
		c.Redirect(http.StatusFound, tool.Url_with_base_path(next))
	})
}

func Wiki_access_middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/wiki_access" {
			c.Next()
			return
		}

		if _, exists := c.Get(tool.Bot_identity_context_key); exists {
			c.Next()
			return
		}

		db := tool.DB_connect()
		defer tool.DB_close(db)
		password_need := ""
		tool.Query_row_DB(db, "select data from other where name = 'wiki_access_password_need'", []any{&password_need})
		if password_need == "" {
			c.Next()
			return
		}

		password := ""
		tool.Query_row_DB(db, "select data from other where name = 'wiki_access_password'", []any{&password})
		if password == "" {
			c.Next()
			return
		}

		cookie, _ := c.Cookie("opennamu_wiki_access")
		if cookie == tool.Url_parser(password) {
			c.Next()
			return
		}

		next := tool.HTML_escape(tool.Url_with_base_path(c.Request.URL.RequestURI()))
		body := "<h2>" + tool.Get_language(db, "error_password_require_for_wiki_access", true) + "</h2>"
		body += `<form method="post" action="` + tool.Url_with_base_path("/wiki_access") + `"><input type="hidden" name="next" value="` + next + `"><div><input type="password" name="password"></div><hr class="main_hr"><div><button type="submit">` + tool.Get_language(db, "ok", true) + `</button></div></form>`
		Write_data(c, http.StatusForbidden, "text/html; charset=utf-8", []byte(body))
		c.Abort()
	}
}

func Site_view_middleware() gin.HandlerFunc {
	return route.Site_view_middleware()
}
