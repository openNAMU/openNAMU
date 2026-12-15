package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"opennamu/route"

	"github.com/gin-gonic/gin"
)

func Register_api_routes(r *gin.Engine) {
	r.GET("/api/v2/acl/:tool_name/*name", func(c *gin.Context) {
		result, api_err := route.Api_acl_check(Make_route_config(c), strings.TrimPrefix(c.Param("name"), "/"), c.Param("tool_name"), c.Query("topic_number"), c.Query("ip"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, result)
	})

	r.GET("/api/v2/document/setting/:set_name/*doc_name", func(c *gin.Context) {
		result, api_err := route.Api_document_setting_get(Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"), c.Param("set_name"), c.Query("rev"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, result)
	})

	r.PUT("/api/v2/document/setting/:set_name/*doc_name", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		api_err := route.Api_w_set_put(Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"), c.Param("set_name"), c.PostForm("data"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, api_err.To_response())
	})

	r.POST("/api/v2/file/upload", func(c *gin.Context) {
		config := Make_route_config(c)
		if !route.Api_document_api_edit_allowed(config) {
			c.JSON(http.StatusOK, route.Api_document_api_edit_denied_error().To_response())
			return
		}
		_ = c.Request.ParseForm()
		result, api_err := route.Api_file_upload_post_secure(
			config,
			c.PostForm("name"),
			c.PostForm("data"),
			c.PostForm("ext"),
			c.PostForm("license"),
			c.PostForm("license_text"),
			c.PostForm("captcha"),
		)
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, result)
	})

	r.POST("/api/v2/login", func(c *gin.Context) {
		password := c.PostForm("password")
		if password == "" {
			password = c.PostForm("pw")
		}
		result, api_err := route.Api_login_post(Make_route_config(c), c.PostForm("id"), password, c.PostForm("captcha"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, result)
	})

	r.POST("/api/v2/register", func(c *gin.Context) {
		password := c.PostForm("password")
		if password == "" {
			password = c.PostForm("pw")
		}
		password_check := c.PostForm("password_check")
		if password_check == "" {
			password_check = c.PostForm("pw2")
		}
		result, api_err := route.Api_register_post(
			Make_route_config(c),
			c.PostForm("id"),
			password,
			password_check,
			c.PostForm("captcha"),
			c.PostForm("invite"),
		)
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, result)
	})

	r.GET("/api/version", func(c *gin.Context) {
		route_data := route.Api_version(Make_route_config(c))
		c.JSON(http.StatusOK, route_data)
	})

	r.POST("/api/render", func(c *gin.Context) {
		route_data, api_err := route.Api_w_render(Make_route_config(c), c.PostForm("name"), c.PostForm("data"), "api_view", c.PostForm("option"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.POST("/api/render/:tool", func(c *gin.Context) {
		render_type := "api_thread"
		switch c.Param("tool") {
		case "from":
			render_type = "api_from"
		case "include":
			render_type = "api_include"
		case "backlink":
			render_type = "backlink"
		}
		route_data, api_err := route.Api_w_render(Make_route_config(c), c.PostForm("name"), c.PostForm("data"), render_type, c.PostForm("option"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.POST("/api/v2/vote/add", func(c *gin.Context) {
		data := c.PostForm("data")
		if data == "" && strings.HasPrefix(c.GetHeader("Content-Type"), "application/json") {
			body := map[string]any{}
			if c.ShouldBindJSON(&body) == nil {
				encoded, _ := json.Marshal(body)
				data = string(encoded)
			}
		}
		payload, api_err := route.Api_vote_add_post(Make_route_config(c), data)
		if api_err != nil {
			Compat_api_data(c, api_err.To_response())
			return
		}
		Compat_api_data(c, payload)
	})
	r.POST("/api/vote/add", func(c *gin.Context) {
		_ = c.Request.ParseForm()
		payload, api_err := route.Api_vote_add_post(Make_route_config(c), c.Request.PostForm.Encode())
		if api_err != nil {
			Compat_api_data(c, api_err.To_response())
			return
		}
		Compat_api_data(c, payload)
	})

	r.POST("/api/v2/set_reset/*doc_name", func(c *gin.Context) {
		route_data := route.Api_w_set_reset(
			Make_route_config(c),
			strings.TrimPrefix(c.Param("doc_name"), "/"),
		)
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/list/markup", func(c *gin.Context) {
		route_data := route.Api_list_markup(Make_route_config(c))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/list/acl/:type", func(c *gin.Context) {
		route_data := route.Api_list_acl(Make_route_config(c), c.Param("type"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/user_info/:user_name", func(c *gin.Context) {
		route_data := route.Api_user_info(Make_route_config(c), c.Param("user_name"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/recent_change", func(c *gin.Context) {
		route_data := route.Api_list_recent_change(Make_route_config(c), "normal", "10", "1")
		Compat_api_data_cors(c, route_data)
	})

	r.GET("/api/recent_change/:limit", func(c *gin.Context) {
		route_data := route.Api_list_recent_change(Make_route_config(c), "normal", c.Param("limit"), "1")
		Compat_api_data_cors(c, route_data)
	})

	r.GET("/api/recent_discuss", func(c *gin.Context) {
		route_data := route.Api_list_recent_discuss(Make_route_config(c), "10", "1", "normal")
		Compat_api_data_cors(c, route_data)
	})

	r.GET("/api/v2/bbs/recent/:set_id/:limit", func(c *gin.Context) {
		if c.Param("set_id") != "-1" {
			c.JSON(http.StatusNotFound, map[string]any{"response": "not exist", "data": [][]string{}})
			return
		}
		route_data := route.Api_list_recent_discuss(Make_route_config(c), c.Param("limit"), "1", "normal")
		c.JSON(http.StatusOK, route_data)
	})

	r.POST("/api/v2/lang", func(c *gin.Context) {
		data := c.PostForm("data")
		safe := c.PostForm("safe")
		legacy := c.PostForm("legacy")

		if legacy != "" {
			c.JSON(http.StatusOK, route.Api_func_language_legacy(Make_route_config(c), data, safe))
			return
		}
		c.JSON(http.StatusOK, route.Api_func_language(Make_route_config(c), data, safe))
	})

	r.GET("/api/v2/ip/*ip", func(c *gin.Context) {
		route_data := route.Api_func_ip(Make_route_config(c), Compat_doc_name(c, "ip"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/ip_menu/*ip", func(c *gin.Context) {
		route_data := route.Api_func_ip_menu(Make_route_config(c), Compat_doc_name(c, "ip"), "user")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/user/setting/editor", func(c *gin.Context) {
		route_data := route.Api_user_setting_editor(Make_route_config(c))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/page_view/*doc_name", func(c *gin.Context) {
		route_data := route.Api_w_page_view(Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"))
		c.JSON(http.StatusOK, route_data)
	})

	r.POST("/api/v2/user/setting/editor", func(c *gin.Context) {
		route_data := route.Api_user_setting_editor_post(Make_route_config(c), c.Request.FormValue("data"))
		c.JSON(http.StatusOK, route_data)
	})

	r.DELETE("/api/v2/user/setting/editor", func(c *gin.Context) {
		route_data := route.Api_user_setting_editor_delete(Make_route_config(c), c.Request.FormValue("data"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/page_view_post/*doc_name", func(c *gin.Context) {
		route_data := route.Api_w_page_view_post(Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/w/page_view_post/:set_id/:set_code", func(c *gin.Context) {
		c.JSON(http.StatusOK, route.Api_bbs_w_page_view_post(Make_route_config(c), c.Param("set_id"), c.Param("set_code")).To_response())
	})

	r.GET("/api/v2/bbs/w/page_view/:set_id/:set_code", func(c *gin.Context) {
		route_data := route.Api_bbs_w_page_view(Make_route_config(c), c.Param("set_id"), c.Param("set_code"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/main", func(c *gin.Context) {
		route_data := route.Api_bbs(Make_route_config(c), "", "1", "")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs", func(c *gin.Context) {
		route_data := route.Api_bbs_list(Make_route_config(c))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/in/:set_id/:page", func(c *gin.Context) {
		route_data := route.Api_bbs(Make_route_config(c), c.Param("set_id"), c.Param("page"), "")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/in/:set_id/view/:page", func(c *gin.Context) {
		route_data := route.Api_bbs(Make_route_config(c), c.Param("set_id"), c.Param("page"), "view")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/in/:set_id/comment/:page", func(c *gin.Context) {
		route_data := route.Api_bbs(Make_route_config(c), c.Param("set_id"), c.Param("page"), "comment")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/in/:set_id/tabom/:page", func(c *gin.Context) {
		route_data := route.Api_bbs(Make_route_config(c), c.Param("set_id"), c.Param("page"), "tabom")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/in/:set_id/filter/*filter_data", func(c *gin.Context) {
		route_data := route.Api_bbs_filter(Make_route_config(c), c.Param("set_id"), c.Param("filter_data"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/set/:set_id/:set_name", func(c *gin.Context) {
		route_data := route.Api_bbs_w_set(Make_route_config(c), c.Param("set_id"), c.Param("set_name"))
		c.JSON(http.StatusOK, route_data)
	})

	r.PUT("/api/v2/bbs/set/:set_id/:set_name", func(c *gin.Context) {
		route_data := route.Api_bbs_w_set_put(
			Make_route_config(c),
			c.Param("set_id"),
			c.Param("set_name"),
			c.Request.FormValue("data"),
			c.Request.FormValue("coverage"),
		)
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/w/tabom/:sub_code", func(c *gin.Context) {
		set_id, set_code := Parse_bbs_code(c.Param("sub_code"))
		route_data := route.Api_bbs_w_tabom(Make_route_config(c), set_id, set_code)
		c.JSON(http.StatusOK, route_data)
	})

	r.POST("/api/v2/bbs/w/tabom/:sub_code", func(c *gin.Context) {
		set_id, set_code := Parse_bbs_code(c.Param("sub_code"))
		route_data, api_err := route.Api_bbs_w_tabom_post(Make_route_config(c), set_id, set_code, c.Request.FormValue("vote_type"))
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/w/comment/:sub_code/:tool", func(c *gin.Context) {
		if c.Param("tool") == "length" {
			if blocked, is_blocked := route.Api_bbs_w_comment_length_check(Make_route_config(c), c.Param("sub_code")); is_blocked {
				c.JSON(http.StatusOK, blocked)
				return
			}
			c.JSON(http.StatusOK, route.Api_bbs_w_comment_length(Make_route_config(c), c.Param("sub_code")))
			return
		}
		c.JSON(http.StatusOK, route.Api_bbs_w_comment(Make_route_config(c), c.Param("tool"), c.Param("sub_code")))
	})

	r.GET("/api/v2/bbs/w/comment_one/:sub_code/:tool", func(c *gin.Context) {
		route_data := route.Api_bbs_w_comment_one(Make_route_config(c), false, c.Param("tool"), c.Param("sub_code"))
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/w/:sub_code", func(c *gin.Context) {
		set_id, set_code := Parse_bbs_code(c.Param("sub_code"))
		route_data := route.Api_bbs_w(Make_route_config(c), set_id, set_code)
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/thread/:topic_num/:tool/:end_num", func(c *gin.Context) {
		route_data, api_err := route.Api_topic(
			Make_route_config(c),
			"",
			c.Param("topic_num"),
			c.Param("tool"),
			c.Param("end_num"),
		)
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/thread/:topic_num/:tool", func(c *gin.Context) {
		route_data, api_err := route.Api_topic(Make_route_config(c), c.Param("tool"), c.Param("topic_num"), "", "")
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/thread/:topic_num", func(c *gin.Context) {
		route_data, api_err := route.Api_topic(Make_route_config(c), "", c.Param("topic_num"), "", "")
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	// Draft adapter: legacy thread data with the BBS comment response shape.
	r.GET("/api/v2/bbs/thread/:topic_num", func(c *gin.Context) {
		route_data, api_err := route.Api_thread_bbs(
			Make_route_config(c),
			"",
			c.Param("topic_num"),
			"",
			"",
		)
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/thread/:topic_num/:tool", func(c *gin.Context) {
		if c.Param("tool") == "length" {
			if blocked, is_blocked := route.Api_thread_bbs_length_check(Make_route_config(c), c.Param("topic_num")); is_blocked {
				if blocked.Missing != nil {
					c.JSON(http.StatusOK, blocked.Missing)
					return
				}
				c.JSON(http.StatusOK, blocked.Denied)
				return
			}
			route_data, api_err := route.Api_thread_bbs_length(Make_route_config(c), c.Param("topic_num"))
			if api_err != nil {
				c.JSON(http.StatusOK, api_err.To_response())
				return
			}
			c.JSON(http.StatusOK, route_data)
			return
		}
		route_data, api_err := route.Api_thread_bbs(
			Make_route_config(c),
			c.Param("tool"),
			c.Param("topic_num"),
			"",
			"",
		)
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/bbs/thread/:topic_num/:tool/:end_num", func(c *gin.Context) {
		route_data, api_err := route.Api_thread_bbs(
			Make_route_config(c),
			"",
			c.Param("topic_num"),
			c.Param("tool"),
			c.Param("end_num"),
		)
		if api_err != nil {
			c.JSON(http.StatusOK, api_err.To_response())
			return
		}
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/raw/*doc_name", func(c *gin.Context) {
		route_data := route.Api_w_raw(Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"), "", "")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/raw_exist/*doc_name", func(c *gin.Context) {
		route_data := route.Api_w_raw(Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"), "true", "")
		c.JSON(http.StatusOK, route_data)
	})

	r.GET("/api/v2/raw_rev/:rev/*doc_name", func(c *gin.Context) {
		route_data := route.Api_w_raw(Make_route_config(c), strings.TrimPrefix(c.Param("doc_name"), "/"), "", c.Param("rev"))
		c.JSON(http.StatusOK, route_data)
	})
}
