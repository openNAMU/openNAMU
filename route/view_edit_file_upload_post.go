package route

import (
	"bytes"
	"io"

	"opennamu/route/tool"
)

type Upload_file_data struct {
	File_name    string
	File_data    []byte
	File_reader  io.ReadCloser
	File_ext     string
	License      string
	License_text string
	Replace      string
	Captcha      string
}

func View_edit_file_upload_post(config tool.Config, upload_files []Upload_file_data) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	captcha := ""
	if len(upload_files) > 0 {
		captcha = upload_files[0].Captcha
	}
	for _, v := range upload_files {
		if v.File_reader != nil {
			defer v.File_reader.Close()
		}
	}
	if !tool.Captcha_check(db, config.Session, config.IP, captcha) {
		return tool.Get_error_page(db, config, "recaptcha")
	}

	last_doc := ""
	for _, v := range upload_files {
		var file_reader io.Reader = v.File_reader
		if file_reader == nil {
			file_reader = bytes.NewReader(v.File_data)
		}

		upload_result, api_err := Api_file_upload_post_reader(
			config,
			v.File_name,
			file_reader,
			v.File_ext,
			v.License,
			v.License_text,
			"",
			false,
			len(upload_files) > 1,
			v.Replace == "1",
		)
		if api_err != nil {
			if api_err.Status == tool.Api_status_require_auth {
				return tool.Get_error_page(db, config, "auth")
			}

			error_name := api_err.Code
			if error_name == "" {
				error_name = "upload error"
			}
			return tool.Get_error_page(db, config, error_name)
		}
		last_doc = upload_result.Doc_name
	}

	if last_doc == "" {
		return tool.Get_error_page(db, config, "invalid data")
	}
	return tool.Get_redirect("/w/" + tool.Url_parser(last_doc))
}
