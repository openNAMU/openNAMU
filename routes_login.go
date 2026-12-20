package main

import (
	"net/http"

	"opennamu/route"

	"github.com/gin-gonic/gin"
)

func Register_login_routes(r *gin.Engine) {
	for _, provider := range route.Oauth_provider_ids() {
		provider := provider
		r.GET("/login/"+provider, func(c *gin.Context) {
			Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_oauth(Make_route_config(c), provider, "login")))
		})
		r.GET("/login/"+provider+"/link", func(c *gin.Context) {
			Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_oauth(Make_route_config(c), provider, "link")))
		})
		r.GET("/login/"+provider+"/callback", func(c *gin.Context) {
			Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_oauth_callback(Make_route_config(c), provider, c.Query("code"), c.Query("state"), c.Query("error"))))
		})
		r.POST("/login/"+provider+"/unlink", func(c *gin.Context) {
			Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_oauth_unlink(Make_route_config(c), provider)))
		})
	}
	r.GET("/login/2fa", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_2fa(Make_route_config(c), nil)))
	})
	r.POST("/login/2fa", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_2fa(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/login/2fa/email", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_2fa_email(Make_route_config(c), nil)))
	})
	r.POST("/login/2fa/email", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_2fa_email(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/login/find", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find(Make_route_config(c), nil)))
	})
	r.POST("/login/find", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/login/find/key", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find_key(Make_route_config(c), nil)))
	})
	r.POST("/login/find/key", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find_key(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/login/find/email", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find_email(Make_route_config(c), nil)))
	})
	r.POST("/login/find/email", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find_email(Make_route_config(c), c.Request.PostForm)))
	})
	r.GET("/login/find/email/check", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find_email_check(Make_route_config(c), nil)))
	})
	r.POST("/login/find/email/check", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_login_find_email_check(Make_route_config(c), c.Request.PostForm)))
	})
}
