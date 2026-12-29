package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

type Wiki_template_view_result struct {
	Response tool.Api_status
	Imported int
}

func Wiki_template_section_checks(db *sql.DB, config tool.Config) string {
	available := Wiki_template_sections_available(db, config.IP)
	labels := map[string]string{
		"main":              tool.Get_language(db, "wiki_template_section_main", true),
		"phrase":            tool.Get_language(db, "wiki_template_section_phrase", true),
		"permission_groups": tool.Get_language(db, "wiki_template_section_permission_groups", true),
	}
	data := strings.Builder{}
	for _, section := range []string{"main", "phrase", "permission_groups"} {
		if !tool.Arr_in_str(available, section) {
			continue
		}
		data.WriteString(`<label><input type="checkbox" name="section" value="` + section + `" checked> ` + labels[section] + `</label><br>`)
	}
	return data.String()
}

func View_wiki_template(config tool.Config, result *Wiki_template_view_result) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	available := Wiki_template_sections_available(db, config.IP)
	if len(available) == 0 {
		return tool.Get_error_page(db, config, "auth")
	}

	message := ""
	if result != nil {
		switch result.Response {
		case tool.Api_status_ok:
			message = `<p>` + tool.Get_language(db, "wiki_template_imported", true) + `: ` + strconv.Itoa(result.Imported) + `</p><hr class="main_hr">`
		case tool.Api_status_require_auth:
			return tool.Get_error_page(db, config, "auth")
		default:
			message = `<p>` + tool.Get_language(db, "wiki_template_invalid", true) + `</p><hr class="main_hr">`
		}
	}

	checks := Wiki_template_section_checks(db, config)
	body := message +
		`<p>` + tool.Get_language(db, "wiki_template_help", true) + `</p>` + Main_hr() +
		`<h2>` + tool.Get_language(db, "wiki_template_export", true) + `</h2>` +
		`<form method="get" action="/backup/template/export">` +
		`<input type="hidden" name="section_form" value="1">` +
		checks +
		`<hr class="main_hr"><button type="submit">` + tool.Get_language(db, "wiki_template_export", true) + `</button></form>` +
		Main_hr() +
		`<h2>` + tool.Get_language(db, "wiki_template_import", true) + `</h2>` +
		`<form method="post" enctype="multipart/form-data" action="/backup/template/import">` +
		`<input type="hidden" name="section_form" value="1">` +
		`<input type="file" name="template" accept=".json,.txt,application/json,text/plain"><hr class="main_hr">` +
		checks +
		`<hr class="main_hr"><button type="submit">` + tool.Get_language(db, "wiki_template_import", true) + `</button></form>`

	return tool.Get_template(
		db,
		config,
		tool.Get_language(db, "wiki_template", true),
		body,
		[]any{},
		[][]any{{"backup", tool.Get_language(db, "return", true)}},
		map[string]string{},
	)
}
