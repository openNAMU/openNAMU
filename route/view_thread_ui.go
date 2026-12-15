package route

import (
	"database/sql"
)

func Get_thread_ui_with_render(db *sql.DB, user_name string, date string, rendered_data string, code string, color string, blind string, add_style string, topic_num string) string {
	return Get_thread_ui_with_render_code(db, user_name, date, rendered_data, code, code, color, blind, add_style, topic_num)
}

func Get_thread_ui_with_render_copy(db *sql.DB, user_name string, date string, rendered_data string, code string, color string, blind string, add_style string, topic_num string) string {
	return Get_thread_ui_with_render_code(db, user_name, date, rendered_data, "pinned-"+code, code, color, blind, add_style, topic_num)
}

func Get_thread_ui_with_render_code(db *sql.DB, user_name string, date string, rendered_data string, code string, display_code string, color string, blind string, add_style string, topic_num string) string {
	color_b := ""
	class_b := ""

	if blind == "O" {
		if rendered_data == "" {
			color_b = "opennamu_comment_blind"
		} else {
			color_b = "opennamu_comment_blind_admin"
		}

		class_b = "opennamu_comment_blind_js opennamu_list_hidden"
	} else {
		color_b = "opennamu_comment_blind_not"
	}

	return `
        <span class="` + class_b + `">
            <table class="opennamu_comment" style="` + add_style + `">
                <tr>
                    <td class="opennamu_comment_color_` + color + `">
                        <a href="#thread_shortcut" id="` + code + `">#` + display_code + `</a>
                        ` + user_name + `
                        <span style="float: right;">` + date + `</span>
                    </td>
                </tr>
                <tr>
                    <td class="` + color_b + ` opennamu_comment_data_main" id="thread_` + code + `">
                        <div class="opennamu_comment_scroll" id="opennamu_thread_render_` + code + `">` + rendered_data + `</div>
                    </td>
                </tr>
            </table>
            <hr class="main_hr">
        </span>
    `
}
