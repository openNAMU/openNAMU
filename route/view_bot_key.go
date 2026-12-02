package route

import (
	"net/url"
	"strings"

	"opennamu/route/tool"
)

// View_bot_key manages the bot keys of the logged in user.
func View_bot_key(config tool.Config, values url.Values) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool.IP_or_user(config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	lang := func(name string) string {
		return tool.Get_language(db, name, true)
	}

	created_key := ""
	if values != nil {
		if values.Get("make") != "" {
			result := Api_bot_key_post(
				config,
				"make",
				values.Get("label"),
				"",
				values.Get("read_only") == "on",
			)
			response, _ := result["response"].(string)
			if response == "require auth" {
				return tool.Get_error_page(db, config, "auth")
			} else if response != "ok" {
				return tool.Get_error_page(db, config, response)
			}

			created_key, _ = result["key"].(string)
		} else if prefix := strings.TrimSpace(values.Get("revoke")); prefix != "" {
			result := Api_bot_key_post(config, "revoke", "", prefix, false)
			response, _ := result["response"].(string)
			if response == "require auth" {
				return tool.Get_error_page(db, config, "auth")
			}

			return tool.Get_redirect("/bot_key")
		}
	}

	api_data := Api_bot_key_list(config)
	if response, _ := api_data["response"].(string); response != "ok" {
		return tool.Get_error_page(db, config, "auth")
	}
	key_list, _ := api_data["data"].([][]string)

	data := `<p>` + lang("bot_key_help") + `</p>` + Main_hr()

	if created_key != "" {
		data += `<p>` + lang("bot_key_created_notice") + `</p><code>` + tool.HTML_escape(created_key) + `</code>` + Main_hr()
	}

	data += `<form method="post">`
	data += `<div><label for="bot_key_label">` + lang("bot_key_label") + `</label></div>`
	data += `<div><input type="text" id="bot_key_label" name="label" maxlength="64"></div>`
	data += `<div><label><input type="checkbox" name="read_only"> ` + lang("bot_key_read_only") + `</label></div>`
	data += `<div><button type="submit" name="make" value="1">` + lang("bot_key_make") + `</button></div>`
	data += `</form>` + Main_hr()

	if len(key_list) == 0 {
		data += `<p>` + lang("bot_key_none") + `</p>`
	} else {
		data += `<table style="width: 100%; border-collapse: collapse;">`
		data += `<tr>`
		data += `<td>` + lang("bot_key_label") + `</td>`
		data += `<td style="width: 90px;">` + lang("bot_key_prefix") + `</td>`
		data += `<td style="width: 80px;">` + lang("bot_key_read_only") + `</td>`
		data += `<td style="width: 150px;">` + lang("bot_key_created") + `</td>`
		data += `<td style="width: 150px;">` + lang("bot_key_last_used") + `</td>`
		data += `<td style="width: 60px;">` + lang("tool") + `</td>`
		data += `</tr>`

		for _, key_data := range key_list {
			label := key_data[1]
			if strings.TrimSpace(label) == "" {
				label = "-"
			}
			read_only := lang("off")
			if key_data[2] == "true" {
				read_only = lang("on")
			}
			last_used := key_data[4]
			if strings.TrimSpace(last_used) == "" {
				last_used = "-"
			}

			data += `<tr>`
			data += `<td>` + tool.HTML_escape(label) + `</td>`
			data += `<td><code>` + tool.HTML_escape(key_data[0]) + `</code></td>`
			data += `<td>` + read_only + `</td>`
			data += `<td>` + tool.HTML_escape(key_data[3]) + `</td>`
			data += `<td>` + tool.HTML_escape(last_used) + `</td>`
			data += `<td><form method="post"><input type="hidden" name="revoke" value="` + tool.HTML_escape(key_data[0]) + `"><button type="submit">` + lang("bot_key_revoke") + `</button></form></td>`
			data += `</tr>`
		}

		data += `</table>`
	}

	return tool.Get_template(
		db,
		config,
		lang("bot_key"),
		data,
		[]any{"(" + lang("bot_key") + ")"},
		[][]any{{"change", lang("return")}},
		map[string]string{},
	)
}
