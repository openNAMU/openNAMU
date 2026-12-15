package main

import (
	"net/http"
	"strings"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

func Register_api_extra_routes(r *gin.Engine) {
	r.GET("/api/v2/skin/name", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_func_skin_name(Make_route_config(c), ""))
	})

	r.GET("/api/v2/skin/template", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_func_skin_name(Make_route_config(c), "0"))
	})

	r.GET("/api/v2/wiki/set", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_wiki_set(Make_route_config(c)))
	})

	r.GET("/api/v2/wiki/custom", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_wiki_custom(Make_route_config(c)))
	})

	r.POST("/api/v2/ai/prompt", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		prompt := c.PostForm("prompt")
		if prompt == "" {
			prompt = c.PostForm("question")
		}
		c.JSON(http.StatusOK, route.Api_ai_prompt_post(Make_route_config(c), prompt, c.PostForm("model")))
	})

	r.POST("/api/v2/ai/llm", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		prompt := c.PostForm("prompt")
		if prompt == "" {
			prompt = c.PostForm("question")
		}
		c.JSON(http.StatusOK, route.Api_func_llm(Make_route_config(c), prompt))
	})

	r.GET("/api/v2/user/ban", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_func_ban(Make_route_config(c), "", c.Query("ban_type")))
	})

	r.GET("/api/v2/user/ban/:ban_type", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_func_ban(Make_route_config(c), "", c.Param("ban_type")))
	})

	r.GET("/api/v2/user/ban/:ban_type/*user_name", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_func_ban(Make_route_config(c), strings.TrimPrefix(c.Param("user_name"), "/"), c.Param("ban_type")))
	})

	r.GET("/api/v2/user/setting/skin_main", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_user_setting_skin_set_main(Make_route_config(c)))
	})

	r.POST("/api/v2/user/setting/skin_main", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		user_set_list := map[string]string{}
		for key := range c.Request.PostForm {
			user_set_list[key] = c.PostForm(key)
		}
		c.JSON(http.StatusOK, route.Api_user_setting_skin_set_main_post(Make_route_config(c), user_set_list).To_response())
	})

	r.POST("/api/v2/user/setting", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		c.JSON(http.StatusOK, route.Api_user_setting_post(Make_route_config(c), c.Request.PostForm).To_response())
	})

	r.POST("/api/v2/user/password", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		current_password := c.PostForm("password_now")
		if current_password == "" {
			current_password = c.PostForm("current_password")
		}
		password := c.PostForm("password_new")
		if password == "" {
			password = c.PostForm("password")
		}
		password_repeat := c.PostForm("password_new_repeat")
		if password_repeat == "" {
			password_repeat = c.PostForm("password_check")
		}
		c.JSON(http.StatusOK, route.Api_user_password_post(Make_route_config(c), current_password, password, password_repeat).To_response())
	})

	user_name_post := func(c *gin.Context, target string) {
		_ = c.Request.ParseForm()
		value := c.PostForm("new_user_name")
		if value == "" {
			value = c.PostForm("data")
		}
		config := Make_route_config(c)
		if target == "" {
			target = config.IP
		}
		c.JSON(http.StatusOK, route.Api_user_name_post(config, target, value).To_response())
	}

	r.POST("/api/v2/user/name", func(c *gin.Context) {
		user_name_post(c, "")
	})

	r.POST("/api/v2/user/name/*user_name", func(c *gin.Context) {
		user_name_post(c, strings.TrimPrefix(c.Param("user_name"), "/"))
	})

	r.POST("/api/v2/user/email/check", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		config := Make_route_config(c)
		key, _ := config.Session.Get("c_key").(string)
		email, _ := config.Session.Get("c_email").(string)
		api_err := route.Api_user_email_check_post(config, key, email, c.PostForm("key"))
		if api_err == nil && config.Session != nil {
			config.Session.Delete("c_key")
			config.Session.Delete("c_email")
			_ = config.Session.Save()
		}
		c.JSON(http.StatusOK, api_err.To_response())
	})

	r.POST("/api/v2/user/email/delete", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_user_field_delete_post(Make_route_config(c), "email").To_response())
	})

	r.POST("/api/v2/user/key", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_user_key_post(Make_route_config(c)).To_response())
	})

	r.DELETE("/api/v2/user/key", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_user_key_delete_post(Make_route_config(c)).To_response())
	})

	user_head_post := func(c *gin.Context, skin_name string) {
		_ = c.Request.ParseForm()
		config := Make_route_config(c)
		content := c.PostForm("content")
		if !c.Request.PostForm.Has("content") {
			content = c.PostForm("data")
		}
		storage_name := "custom_css"
		session_name := "head"
		if skin_name != "" {
			storage_name += "_" + skin_name
			session_name += "_" + skin_name
		}
		api_err := route.Api_user_head_skin_post(config, storage_name, content)
		if api_err == nil && config.Session != nil {
			config.Session.Set(session_name, content)
			_ = config.Session.Save()
		}
		c.JSON(http.StatusOK, api_err.To_response())
	}

	r.POST("/api/v2/user/head", func(c *gin.Context) {
		user_head_post(c, "")
	})

	r.POST("/api/v2/user/head/skin/:skin_name", func(c *gin.Context) {
		user_head_post(c, c.Param("skin_name"))
	})

	r.POST("/api/v2/user/head/reset", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		config := Make_route_config(c)
		skin_name := c.PostForm("skin_name")
		if skin_name == "" {
			skin_name = route.Api_func_skin_name(config, "").Data
		}
		api_err := route.Api_user_head_reset_post(config, skin_name)
		if api_err == nil && config.Session != nil {
			config.Session.Set("head", "")
			config.Session.Set("head_"+skin_name, "")
			_ = config.Session.Save()
		}
		c.JSON(http.StatusOK, api_err.To_response())
	})

	r.POST("/api/v2/user/top_menu", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		content := c.PostForm("content")
		if !c.Request.PostForm.Has("content") {
			content = c.PostForm("data")
		}
		c.JSON(http.StatusOK, route.Api_user_top_menu_post(Make_route_config(c), content).To_response())
	})

	r.POST("/api/v2/thread/0/*doc_name", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		c.JSON(http.StatusOK, route.Api_thread_bbs_post(
			Make_route_config(c),
			"0",
			strings.TrimPrefix(c.Param("doc_name"), "/"),
			c.PostForm("content"),
			c.PostForm("topic"),
			c.PostForm("title"),
		))
	})

	r.POST("/api/v2/thread/:topic_num/change", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		c.JSON(http.StatusOK, route.Api_thread_change_post(
			Make_route_config(c),
			c.Param("topic_num"),
			c.PostForm("title"),
			c.PostForm("sub"),
		).To_response())
	})

	r.POST("/api/v2/thread/:topic_num", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		c.JSON(http.StatusOK, route.Api_thread_bbs_post(
			Make_route_config(c),
			c.Param("topic_num"),
			"",
			c.PostForm("content"),
			c.PostForm("topic"),
			c.PostForm("title"),
		))
	})

	r.POST("/api/v2/bbs/w/:set_id", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		config := Make_route_config(c)
		if !route.Api_document_captcha_check(config, c.Request.PostForm) {
			api_err := tool.Api_error_general("recaptcha")
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		data := c.PostForm("data")
		if data == "" {
			data = c.PostForm("content")
		}
		c.JSON(http.StatusOK, route.Api_bbs_w_post(config, c.Param("set_id"), c.PostForm("title"), data))
	})

	r.POST("/api/v2/bbs/w/:set_id/:set_code/comment", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		config := Make_route_config(c)
		if !route.Api_document_captcha_check(config, c.Request.PostForm) {
			c.JSON(http.StatusOK, tool.Api_error_general("recaptcha").To_response())
			return
		}
		data := c.PostForm("data")
		if data == "" {
			data = c.PostForm("content")
		}
		c.JSON(http.StatusOK, route.Api_bbs_w_comment_post(
			config,
			c.Param("set_id"),
			c.Param("set_code"),
			c.PostForm("comment_select"),
			data,
		))
	})

	r.POST("/api/v2/alarm/send/:user_name", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		c.JSON(http.StatusOK, route.Api_alarm_send_post(Make_route_config(c), c.Param("user_name"), c.PostForm("data")).To_response())
	})
}
