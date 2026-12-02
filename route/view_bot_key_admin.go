package route

import (
	"net/url"
	"strings"

	"opennamu/route/tool"
)

// View_bot_key_admin lists every bot key for the owner and allows revocation.
func View_bot_key_admin(config tool.Config, values url.Values) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "owner", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	if values != nil {
		user_id := strings.TrimSpace(values.Get("user"))
		prefix := strings.TrimSpace(values.Get("prefix"))
		if user_id != "" {
			result := Api_bot_key_admin_post(config, user_id, prefix)
			if response, _ := result["response"].(string); response == "require auth" {
				return tool.Get_error_page(db, config, "auth")
			}

			return tool.Get_redirect("/bot_key_admin")
		}
	}

	api_data := Api_bot_key_admin_list(config)
	if response, _ := api_data["response"].(string); response != "ok" {
		return tool.Get_error_page(db, config, "auth")
	}
	key_list, _ := api_data["data"].([][]string)

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	data := `<p>` + lang("bot_key_admin_help") + `</p>` + Main_hr()

	if len(key_list) == 0 {
		data += `<p>` + lang("bot_key_none") + `</p>`
	} else {
		data += `<table style="width: 100%; border-collapse: collapse;">`
		data += `<tr>`
		data += `<td>` + lang("bot_key_owner") + `</td>`
		data += `<td>` + lang("bot_key_label") + `</td>`
		data += `<td style="width: 90px;">` + lang("bot_key_prefix") + `</td>`
		data += `<td style="width: 80px;">` + lang("bot_key_read_only") + `</td>`
		data += `<td style="width: 150px;">` + lang("bot_key_created") + `</td>`
		data += `<td style="width: 150px;">` + lang("bot_key_last_used") + `</td>`
		data += `<td style="width: 60px;">` + lang("tool") + `</td>`
		data += `</tr>`

		for _, key_data := range key_list {
			label := key_data[2]
			if strings.TrimSpace(label) == "" {
				label = "-"
			}
			read_only := lang("off")
			if key_data[3] == "true" {
				read_only = lang("on")
			}
			last_used := key_data[5]
			if strings.TrimSpace(last_used) == "" {
				last_used = "-"
			}

			data += `<tr>`
			data += `<td><a href="/user_tool/` + tool.Url_parser(key_data[0]) + `">` + tool.HTML_escape(key_data[0]) + `</a></td>`
			data += `<td>` + tool.HTML_escape(label) + `</td>`
			data += `<td><code>` + tool.HTML_escape(key_data[1]) + `</code></td>`
			data += `<td>` + read_only + `</td>`
			data += `<td>` + tool.HTML_escape(key_data[4]) + `</td>`
			data += `<td>` + tool.HTML_escape(last_used) + `</td>`
			data += `<td><form method="post"><input type="hidden" name="user" value="` + tool.HTML_escape(key_data[0]) + `"><input type="hidden" name="prefix" value="` + tool.HTML_escape(key_data[1]) + `"><button type="submit">` + lang("bot_key_revoke") + `</button></form></td>`
			data += `</tr>`
		}

		data += `</table>`
	}

	return tool.Get_template(
		db,
		config,
		lang("bot_key_admin"),
		data,
		[]any{"(" + lang("bot_key_admin") + ")"},
		[][]any{{"manager", lang("return")}},
		map[string]string{},
	)
}
