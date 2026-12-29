package route

import (
	"database/sql"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

func View_setting_ext_link(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "setting_backlink", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	return View_setting_ext_link_data(db, config, Setting_load_fields(db, Setting_ext_link_fields()))
}

func Setting_ext_link_fields() []setting_field {
	return []setting_field{
		{name: "ext_link_check"},
		{name: "ext_link_check_dead_days", default_value: "7"},
		{name: "ext_video_check"},
	}
}

func View_setting_ext_link_data(db *sql.DB, config tool.Config, values map[string]string) string {
	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	status_counts := map[string]int{}
	last_checked := "-"
	if status_data := Api_external_host_check_status(config); status_data.Response == tool.Api_status_ok {
		status_counts = status_data.Counts
		if status_data.Last_checked != "" {
			last_checked = status_data.Last_checked
		}
	}

	data := strings.Builder{}
	data.WriteString(`<form method="post">`)
	data.WriteString(`<p>` + lang("ext_link_check_help") + `</p>` + Main_hr())
	data.WriteString(`<label><input type="checkbox" name="ext_link_check" ` + Setting_checked(values["ext_link_check"]) + `> ` + lang("ext_link_check") + `</label>` + Main_hr())
	data.WriteString(`<label for="ext_link_check_dead_days">` + lang("ext_link_check_dead_days") + `</label>` + Main_hr())
	data.WriteString(`<input id="ext_link_check_dead_days" type="number" min="1" max="365" name="ext_link_check_dead_days" value="` + tool.HTML_escape(values["ext_link_check_dead_days"]) + `">` + Main_hr())
	data.WriteString(`<label><input type="checkbox" name="ext_video_check" ` + Setting_checked(values["ext_video_check"]) + `> ` + lang("ext_video_check") + `</label>` + Main_hr())
	data.WriteString(`<span>` + lang("ext_video_check_help") + `</span>` + Main_hr())
	data.WriteString(`<button id="opennamu_save_button" type="submit">` + lang("save") + `</button>`)
	data.WriteString(`</form>`)
	data.WriteString(Main_hr())

	data.WriteString(`<h3>` + lang("ext_link_status") + `</h3>`)
	for _, status := range []string{"alive", "fail", "dead", "blocked"} {
		data.WriteString(`<div>` + lang("ext_link_status_"+status) + ` : ` + strconv.Itoa(status_counts[status]) + `</div>` + Main_hr())
	}
	data.WriteString(`<div>` + lang("ext_link_last_checked") + ` : ` + tool.HTML_escape(last_checked) + `</div>` + Main_hr())
	data.WriteString(`<a href="/ext_backlink_dead">(` + lang("ext_link_dead_list") + `)</a>`)

	return Setting_page(db, config, lang("ext_link_check"), data.String(), "setting")
}
