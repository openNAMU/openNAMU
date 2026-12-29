package main

import (
	"io"
	"net/http"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

func Register_wiki_template_routes(r *gin.Engine) {
	r.GET("/backup/template", func(c *gin.Context) {
		data := route.View_wiki_template(Make_route_config(c), nil)
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})

	r.GET("/backup/template/export", func(c *gin.Context) {
		sections := c.QueryArray("section")
		if c.Query("section_form") != "" && len(sections) == 0 {
			data := route.View_wiki_template(Make_route_config(c), &route.Wiki_template_view_result{Response: tool.Api_status_error})
			Write_data(c, http.StatusBadRequest, "text/html; charset=utf-8", []byte(data))
			return
		}
		payload, api_err := route.Api_wiki_template_export(Make_route_config(c), sections)
		if api_err != nil {
			status := http.StatusBadRequest
			if api_err.Status == tool.Api_status_require_auth {
				status = http.StatusForbidden
			}
			data := route.View_wiki_template(Make_route_config(c), &route.Wiki_template_view_result{Response: api_err.Status})
			Write_data(c, status, "text/html; charset=utf-8", []byte(data))
			return
		}
		if payload.Data == nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Header("Content-Disposition", `attachment; filename="opennamu-wiki-template.json"`)
		c.Data(http.StatusOK, "application/json; charset=utf-8", payload.Data)
	})

	r.POST("/backup/template/import", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, wiki_template_max_size+1024*1024)
		if err := c.Request.ParseMultipartForm(wiki_template_max_size); err != nil {
			data := route.View_wiki_template(Make_route_config(c), &route.Wiki_template_view_result{Response: tool.Api_status_error})
			Write_data(c, http.StatusBadRequest, "text/html; charset=utf-8", []byte(data))
			return
		}
		sections := c.PostFormArray("section")
		if c.PostForm("section_form") != "" && len(sections) == 0 {
			data := route.View_wiki_template(Make_route_config(c), &route.Wiki_template_view_result{Response: tool.Api_status_error})
			Write_data(c, http.StatusBadRequest, "text/html; charset=utf-8", []byte(data))
			return
		}
		file, _, err := c.Request.FormFile("template")
		if err != nil {
			data := route.View_wiki_template(Make_route_config(c), &route.Wiki_template_view_result{Response: tool.Api_status_error})
			Write_data(c, http.StatusBadRequest, "text/html; charset=utf-8", []byte(data))
			return
		}
		defer file.Close()

		raw_data, err := io.ReadAll(file)
		if err != nil || len(raw_data) == 0 || len(raw_data) > wiki_template_max_size {
			data := route.View_wiki_template(Make_route_config(c), &route.Wiki_template_view_result{Response: tool.Api_status_error})
			Write_data(c, http.StatusBadRequest, "text/html; charset=utf-8", []byte(data))
			return
		}

		payload, api_err := route.Api_wiki_template_import(Make_route_config(c), raw_data, sections)
		view_result := &route.Wiki_template_view_result{Response: payload.Response, Imported: payload.Imported}
		if api_err != nil {
			view_result.Response = api_err.Status
		}
		data := route.View_wiki_template(Make_route_config(c), view_result)
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})
}

const wiki_template_max_size = 4 * 1024 * 1024
