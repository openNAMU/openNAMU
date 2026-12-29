package main

import (
	"net/http"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

func Set_skin_language_cookie(c *gin.Context) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	language := "ko-KR"
	tool.Query_row_DB(db, "select data from other where name = 'language'", []any{&language})
	if language == "" {
		language = "ko-KR"
	}
	user_language := language
	tool.Query_row_DB(db, "select data from user_set where name = 'lang' and id = ?", []any{&user_language}, tool.Get_IP(c))
	if user_language == "" {
		user_language = language
	}

	http.SetCookie(c.Writer, &http.Cookie{Name: "language", Value: language, Path: tool.Base_cookie_path()})
	http.SetCookie(c.Writer, &http.Cookie{Name: "user_language", Value: user_language, Path: tool.Base_cookie_path()})
}

func Register_user_routes(r *gin.Engine) {
	r.GET("/challenge", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_challenge(Make_route_config(c), nil)))
	})
	r.POST("/challenge", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_challenge(Make_route_config(c), c.Request.PostForm)))
	})

	r.GET("/change", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_setting(Make_route_config(c), nil)))
	})
	r.POST("/change", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_setting(Make_route_config(c), c.Request.PostForm)))
	})

	r.GET("/user_revert", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_revert(Make_route_config(c), nil, "")))
	})
	r.POST("/user_revert", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_revert(Make_route_config(c), c.Request.PostForm, "")))
	})
	r.GET("/user_revert/:user_name", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_revert(Make_route_config(c), nil, c.Param("user_name"))))
	})
	r.GET("/bot_key", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_bot_key(Make_route_config(c), nil)))
	})
	r.POST("/bot_key", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_bot_key(Make_route_config(c), c.Request.PostForm)))
	})

	r.GET("/change/pw", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_password(Make_route_config(c), nil)))
	})
	r.POST("/change/pw", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_password(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/change/key", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_key(Make_route_config(c), nil)))
	})
	r.POST("/change/key", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_key(Make_route_config(c), c.Request.PostForm)))
	})

	r.GET("/change/email", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_email(Make_route_config(c), nil)))
	})
	r.POST("/change/email", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_email(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/change/head", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_head_skin(Make_route_config(c), "", nil)))
	})
	r.POST("/change/head", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_head_skin(Make_route_config(c), "", c.Request.PostForm)))
	})
	r.GET("/change/top_menu", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_top_menu(Make_route_config(c), nil)))
	})
	r.POST("/change/top_menu", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_top_menu(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/change/user_name", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_name_for(Make_route_config(c), "", nil)))
	})
	r.POST("/change/user_name", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_name_for(Make_route_config(c), "", c.Request.PostForm)))
	})

	r.GET("/change/skin_set", func(c *gin.Context) {
		Set_skin_language_cookie(c)
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_skin_set(Make_route_config(c))))
	})
	r.POST("/change/skin_set", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Set_skin_language_cookie(c)
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_user_skin_set(Make_route_config(c))))
	})
}
