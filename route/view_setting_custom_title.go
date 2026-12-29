package route

import (
	"strconv"
	"strings"

	"opennamu/route/tool"
)

func View_setting_custom_title(config tool.Config) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "rankup_manage", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	titles := tool.Custom_title_list(db)
	data := strings.Builder{}
	data.WriteString(`<form method="post" action="/setting/custom_title">`)
	data.WriteString(`<input type="hidden" name="action" value="save">`)
	data.WriteString(`<h2>` + lang("custom_title_add") + `</h2>`)
	data.WriteString(`<label for="custom_title_label">` + lang("user_title") + `</label>` + Main_hr())
	data.WriteString(`<input id="custom_title_label" name="label" type="text">` + Main_hr())
	data.WriteString(`<label for="custom_title_conditions">` + lang("custom_title_conditions") + `</label>` + Main_hr())
	data.WriteString(`<textarea class="opennamu_textarea_100" id="custom_title_conditions" name="conditions"></textarea>` + Main_hr())
	data.WriteString(`<p>` + lang("custom_title_conditions_help") + `</p>` + Main_hr())
	data.WriteString(`<button type="submit">` + lang("save") + `</button></form>`)
	data.WriteString(`<hr class="main_hr"><h2>` + lang("custom_title_existing") + `</h2>`)
	if len(titles) == 0 {
		data.WriteString(`<p>` + lang("data_missing") + `</p>`)
	}
	for index, title := range titles {
		index_text := strconv.Itoa(index)
		label_id := "custom_title_label_" + index_text
		conditions_id := "custom_title_conditions_" + index_text
		condition_text := strings.Join(title.Conditions, "\n")
		data.WriteString(`<form method="post" action="/setting/custom_title">`)
		data.WriteString(`<input type="hidden" name="action" value="save">`)
		data.WriteString(`<input type="hidden" name="id" value="` + tool.HTML_escape(title.Id) + `">`)
		data.WriteString(`<label for="` + label_id + `">` + lang("user_title") + `</label>` + Main_hr())
		data.WriteString(`<input id="` + label_id + `" name="label" type="text" value="` + tool.HTML_escape(title.Label) + `">` + Main_hr())
		data.WriteString(`<label for="` + conditions_id + `">` + lang("custom_title_conditions") + `</label>` + Main_hr())
		data.WriteString(`<textarea class="opennamu_textarea_100" id="` + conditions_id + `" name="conditions">` + tool.HTML_escape(condition_text) + `</textarea>` + Main_hr())
		data.WriteString(`<button type="submit">` + lang("save") + `</button></form>`)
		data.WriteString(`<form method="post" action="/setting/custom_title">`)
		data.WriteString(`<input type="hidden" name="action" value="delete">`)
		data.WriteString(`<input type="hidden" name="id" value="` + tool.HTML_escape(title.Id) + `">`)
		data.WriteString(`<button type="submit">` + lang("delete") + `</button></form><hr class="main_hr">`)
	}
	if len(titles) > 0 {
		data.WriteString(`<h2>` + lang("custom_title_manual") + `</h2>`)
		data.WriteString(`<form method="post" action="/setting/custom_title">`)
		data.WriteString(`<label for="custom_title_user_name">` + lang("user_name") + `</label>` + Main_hr())
		data.WriteString(`<input id="custom_title_user_name" name="user_name" type="text">` + Main_hr())
		data.WriteString(`<label for="custom_title_title_id">` + lang("user_title") + `</label>` + Main_hr())
		data.WriteString(`<select id="custom_title_title_id" name="title_id">`)
		for _, title := range titles {
			data.WriteString(`<option value="` + tool.HTML_escape(title.Id) + `">` + tool.HTML_escape(title.Label) + `</option>`)
		}
		data.WriteString(`</select>` + Main_hr())
		data.WriteString(`<label for="custom_title_action">` + lang("custom_title_action") + `</label>` + Main_hr())
		data.WriteString(`<select id="custom_title_action" name="action">`)
		for _, option := range [][]string{{"grant", lang("custom_title_grant")}, {"revoke", lang("custom_title_revoke")}, {"clear", lang("custom_title_clear")}} {
			data.WriteString(`<option value="` + option[0] + `">` + option[1] + `</option>`)
		}
		data.WriteString(`</select>` + Main_hr())
		data.WriteString(`<button type="submit">` + lang("custom_title_execute") + `</button></form>`)
	}

	return Setting_page(db, config, lang("custom_title_setting"), data.String(), "setting")
}
