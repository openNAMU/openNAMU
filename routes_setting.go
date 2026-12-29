package main

import (
	"net/http"

	"opennamu/route"

	"github.com/gin-gonic/gin"
)

func Register_setting_routes(r *gin.Engine) {
	r.GET("/setting", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting(Make_route_config(c))))
	})

	r.GET("/setting/main", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_main(Make_route_config(c))))
	})
	r.POST("/setting/main", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_main_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/rankup", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_rankup(Make_route_config(c))))
	})
	r.POST("/setting/rankup", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_rankup_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/custom_title", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_custom_title(Make_route_config(c))))
	})
	r.POST("/setting/custom_title", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_custom_title_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/main/logo", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_main_logo(Make_route_config(c))))
	})
	r.POST("/setting/main/logo", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_main_logo_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/phrase", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_phrase(Make_route_config(c))))
	})
	r.POST("/setting/phrase", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_phrase_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/top_menu", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_top_menu(Make_route_config(c))))
	})
	r.POST("/setting/top_menu", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_top_menu_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/head", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_head(Make_route_config(c), "head", "")))
	})
	r.GET("/setting/head/:skin_name", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_head(Make_route_config(c), "head", c.Param("skin_name"))))
	})
	r.POST("/setting/head", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_head_post(Make_route_config(c), "head", "", c.PostForm("content"))))
	})
	r.POST("/setting/head/:skin_name", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_head_post(Make_route_config(c), "head", c.Param("skin_name"), c.PostForm("content"))))
	})

	r.GET("/setting/robot", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_robot(Make_route_config(c))))
	})
	r.POST("/setting/robot", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_robot_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/external", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_external(Make_route_config(c))))
	})
	r.POST("/setting/external", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_external_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/ext_link", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_ext_link(Make_route_config(c))))
	})
	r.POST("/setting/ext_link", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_ext_link_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/sitemap", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_sitemap(Make_route_config(c))))
	})
	r.POST("/setting/sitemap", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_sitemap_post(Make_route_config(c))))
	})

	r.GET("/setting/sitemap_set", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_sitemap_set(Make_route_config(c))))
	})
	r.POST("/setting/sitemap_set", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_sitemap_set_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/skin_set", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_skin_set(Make_route_config(c))))
	})
	r.POST("/setting/skin_set", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_skin_set_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/404_page", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_404_page(Make_route_config(c))))
	})
	r.POST("/setting/404_page", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_404_page_post(Make_route_config(c), Setting_form(c))))
	})
	r.GET("/setting/email_test", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_email_test(Make_route_config(c))))
	})
	r.POST("/setting/email_test", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_email_test_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/setting/backlink_reset", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_backlink_reset(Make_route_config(c))))
	})
	r.POST("/setting/backlink_reset", func(c *gin.Context) {
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(route.View_setting_backlink_reset_post(Make_route_config(c), Setting_form(c))))
	})

	r.GET("/api/v2/setting/:set_name", func(c *gin.Context) {
		payload, api_err := route.Api_setting(Make_route_config(c), c.Param("set_name"), "")
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, payload)
	})
	r.GET("/api/v2/setting/:set_name/:coverage", func(c *gin.Context) {
		payload, api_err := route.Api_setting(Make_route_config(c), c.Param("set_name"), c.Param("coverage"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, payload)
	})
	r.PUT("/api/v2/setting/:set_name", func(c *gin.Context) {
		api_err := route.Api_setting_put(Make_route_config(c), c.Param("set_name"), c.PostForm("data"), c.PostForm("coverage"))
		c.JSON(http.StatusOK, api_err.To_response())
	})
	r.DELETE("/api/v2/setting/:set_name", func(c *gin.Context) {
		api_err := route.Api_setting_delete(Make_route_config(c), c.Param("set_name"))
		c.JSON(http.StatusOK, api_err.To_response())
	})

	r.GET("/robots.txt", func(c *gin.Context) {
		data := route.View_robots_txt(Make_route_config(c), c.Request.Host)
		Write_data(c, http.StatusOK, "text/plain; charset=utf-8", []byte(data))
	})
	route.Register_sitemap_file_routes(r)
}

func Setting_form(c *gin.Context) map[string]string {
	_ = c.Request.ParseForm()
	form := map[string]string{}
	for name, values := range c.Request.PostForm {
		if len(values) > 0 {
			form[name] = values[0]
		}
	}

	return form
}
