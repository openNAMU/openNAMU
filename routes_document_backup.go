package main

import (
	"io"
	"net/http"

	"opennamu/route"
	"opennamu/route/tool"

	"github.com/gin-gonic/gin"
)

const document_backup_max_size = 64 * 1024 * 1024

func Register_document_backup_routes(r *gin.Engine) {
	r.GET("/backup", func(c *gin.Context) {
		data := route.View_document_backup(Make_route_config(c), nil)
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})
	r.POST("/backup", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, document_backup_max_size)
		file, _, err := c.Request.FormFile("backup")
		if err != nil {
			data := route.View_document_backup(Make_route_config(c), &route.Document_backup_view_result{Response: tool.Api_status_error})
			Write_data(c, http.StatusBadRequest, "text/html; charset=utf-8", []byte(data))
			return
		}
		defer file.Close()

		raw_data, err := io.ReadAll(file)
		if err != nil || len(raw_data) > document_backup_max_size {
			data := route.View_document_backup(Make_route_config(c), &route.Document_backup_view_result{Response: tool.Api_status_error})
			Write_data(c, http.StatusBadRequest, "text/html; charset=utf-8", []byte(data))
			return
		}

		payload, api_err := route.Api_document_backup_import(Make_route_config(c), raw_data)
		view_result := &route.Document_backup_view_result{Response: payload.Response, Imported: payload.Imported, Skipped: payload.Skipped}
		if api_err != nil {
			view_result.Response = api_err.Status
		}
		data := route.View_document_backup(Make_route_config(c), view_result)
		Write_data(c, http.StatusOK, "text/html; charset=utf-8", []byte(data))
	})
	r.GET("/backup/export", func(c *gin.Context) {
		payload, api_err := route.Api_document_backup_export(Make_route_config(c))
		if api_err != nil {
			data := route.View_document_backup(Make_route_config(c), &route.Document_backup_view_result{Response: api_err.Status})
			Write_data(c, http.StatusForbidden, "text/html; charset=utf-8", []byte(data))
			return
		}

		raw_data := payload.Data
		if raw_data == nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Header("Content-Disposition", `attachment; filename="opennamu-document-backup.json"`)
		c.Data(http.StatusOK, "application/json; charset=utf-8", raw_data)
	})
}
