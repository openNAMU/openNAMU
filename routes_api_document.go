package main

import (
	"net/http"
	"net/url"
	"strings"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

// Register_api_document_routes exposes the document write APIs (edit, delete,
// move, revert, file maintenance, ACL, history maintenance) and the document
// read APIs (history, diff) over HTTP, so an API client such as a bot key can
// work without the web forms.
func Register_api_document_routes(r *gin.Engine) {
	document_name := func(c *gin.Context) string {
		return strings.TrimPrefix(c.Param("doc_name"), "/")
	}
	post_form := func(c *gin.Context) url.Values {
		_ = c.Request.ParseForm()

		return c.Request.PostForm
	}
	is_bot := func(c *gin.Context) bool {
		_, exists := c.Get(tool.Bot_identity_context_key)

		return exists
	}
	captcha_ok := func(c *gin.Context) bool {
		return route.Api_document_captcha_check(Make_route_config(c), post_form(c), is_bot(c))
	}
	captcha_error := func(c *gin.Context) {
		c.JSON(http.StatusOK, map[string]any{"response": "error", "data": "recaptcha"})
	}

	r.POST("/api/v2/document/edit/*doc_name", func(c *gin.Context) {
		if !captcha_ok(c) {
			captcha_error(c)
			return
		}

		data := route.Api_document_edit_values(Make_route_config(c), document_name(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/delete/*doc_name", func(c *gin.Context) {
		if !captcha_ok(c) {
			captcha_error(c)
			return
		}

		data := route.Api_document_delete_values(Make_route_config(c), document_name(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/revert/*doc_name", func(c *gin.Context) {
		if !captcha_ok(c) {
			captcha_error(c)
			return
		}

		data := route.Api_document_revert_values(Make_route_config(c), document_name(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/delete_multiple", func(c *gin.Context) {
		data := route.Api_document_delete_multiple_values(Make_route_config(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/move_all", func(c *gin.Context) {
		data := route.Api_document_move_all_values(Make_route_config(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/move/*doc_name", func(c *gin.Context) {
		data := route.Api_edit_move_post(Make_route_config(c), document_name(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/history_hide/*doc_name", func(c *gin.Context) {
		values := post_form(c)
		data := route.Api_history_hidden_post(Make_route_config(c), document_name(c), values.Get("rev"))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/history_delete/*doc_name", func(c *gin.Context) {
		values := post_form(c)
		data := route.Api_history_delete_post(Make_route_config(c), document_name(c), values.Get("rev"))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/history_send/*doc_name", func(c *gin.Context) {
		values := post_form(c)
		data := route.Api_history_send_post(Make_route_config(c), document_name(c), values.Get("rev"), values.Get("send"))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/history_reset/*doc_name", func(c *gin.Context) {
		data := route.Api_history_reset_post(Make_route_config(c), document_name(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/document/acl/*doc_name", func(c *gin.Context) {
		data := route.Api_acl_post(Make_route_config(c), document_name(c), false, post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/file/delete/*doc_name", func(c *gin.Context) {
		data := route.Api_edit_file_delete_post(Make_route_config(c), document_name(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.POST("/api/v2/file/rename/*doc_name", func(c *gin.Context) {
		data := route.Api_edit_file_rename_post(Make_route_config(c), document_name(c), post_form(c))
		c.JSON(http.StatusOK, data)
	})

	r.GET("/api/v2/document/history/:num/*doc_name", func(c *gin.Context) {
		data := route.Api_list_history(Make_route_config(c), document_name(c), "normal", c.Param("num"))
		c.JSON(http.StatusOK, data)
	})

	r.GET("/api/v2/document/diff/:before_rev/:after_rev/*doc_name", func(c *gin.Context) {
		data := route.Api_w_diff(
			Make_route_config(c),
			document_name(c),
			c.Param("before_rev"),
			c.Param("after_rev"),
		)
		c.JSON(http.StatusOK, data)
	})
}
