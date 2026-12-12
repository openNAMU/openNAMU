package route

import (
	"strconv"
	"strings"

	"opennamu/route/tool"
)

func View_bbs_in(config tool.Config, set_id string, page_num string, sort_type string) string {
	return View_bbs_in_internal(config, set_id, page_num, sort_type, bbs_filter{}, "", false)
}

func View_bbs_in_filter(config tool.Config, set_id string, filter_data string) string {
	page_num, filter_data := Bbs_filter_path_data(filter_data)
	filter := Bbs_filter_parse(filter_data)
	filter_path := Bbs_filter_path(filter)
	return View_bbs_in_internal(config, set_id, page_num, "", filter, filter_path, true)
}

func View_bbs_in_filter_post(set_id string, comment_min string, commented string, comment_user string, tabom_min string, mine string, participate string, tabom_user string, author string, prefix string, tag string) string {
	commented_state := 0
	if commented == "1" {
		commented_state = 1
	} else if commented == "0" {
		commented_state = 2
	}
	filter := bbs_filter{
		comment_min:  Bbs_filter_number(comment_min),
		commented:    commented_state,
		comment_user: strings.TrimSpace(comment_user),
		tabom_min:    Bbs_filter_number(tabom_min),
		mine:         mine == "1",
		participate:  participate == "1",
		tabom_user:   tabom_user == "1",
		author:       strings.TrimSpace(author),
		prefix:       strings.TrimSpace(prefix),
		tag:          strings.TrimSpace(tag),
	}
	filter_path := Bbs_filter_path(filter)
	target := "/bbs/in/" + tool.Url_parser(set_id) + "/filter/"
	if filter_path != "" {
		target += filter_path + "/"
	}
	target += "1"

	return tool.Get_redirect(target)
}

func View_bbs_in_internal(config tool.Config, set_id string, page_num string, sort_type string, filter bbs_filter, filter_path string, show_filter bool) string {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, set_id, "", "bbs_view", config.IP) {
		return tool.Get_error_page(db, config, "auth")
	}

	bbs_name := Api_bbs_num_to_name(db, set_id).Data
	if bbs_name == "" {
		return tool.Get_error_page(db, config, "error")
	}
	if bbs_name == "" {
		return tool.Get_redirect("/bbs/main")
	}

	var data_api Api_bbs_rows_result
	if show_filter {
		data_api = Api_bbs_internal(config, set_id, page_num, sort_type, filter)
	} else {
		data_api = Api_bbs(config, set_id, page_num, sort_type)
	}
	api_response := data_api.Response
	if api_response == tool.Api_status_require_auth {
		return tool.Get_error_page(db, config, "auth")
	}
	if api_response != tool.Api_status_ok {
		return tool.Get_error_page(db, config, "error")
	}
	data_api_in := data_api.Data
	has_next := data_api.Has_next

	data_html := ""
	if show_filter {
		mine_checked := ""
		if filter.mine {
			mine_checked = " checked"
		}
		participate_checked := ""
		if filter.participate {
			participate_checked = " checked"
		}
		tabom_user_checked := ""
		if filter.tabom_user {
			tabom_user_checked = " checked"
		}
		commented_html := `<label>` + tool.Get_language(db, "bbs_comment_status", true) + ` <select name="commented"><option value="">` + tool.Get_language(db, "all", true) + `</option>`
		if filter.commented == 1 {
			commented_html += `<option value="1" selected>` + tool.Get_language(db, "bbs_has_comment", true) + `</option>`
		} else {
			commented_html += `<option value="1">` + tool.Get_language(db, "bbs_has_comment", true) + `</option>`
		}
		if filter.commented == 2 {
			commented_html += `<option value="0" selected>` + tool.Get_language(db, "bbs_no_comment", true) + `</option>`
		} else {
			commented_html += `<option value="0">` + tool.Get_language(db, "bbs_no_comment", true) + `</option>`
		}
		commented_html += `</select></label>`
		prefix_html := `<label>` + tool.Get_language(db, "bbs_prefix", true) + ` <select name="prefix"><option value="">` + tool.Get_language(db, "all", true) + `</option>`
		for _, prefix := range Bbs_prefix_list(db, set_id) {
			selected := ""
			if prefix == filter.prefix {
				selected = " selected"
			}
			prefix_html += `<option value="` + tool.HTML_escape(prefix) + `"` + selected + `>` + tool.HTML_escape(prefix) + `</option>`
		}
		prefix_html += `</select></label>`
		data_html += `<form method="post" action="/bbs/in/` + tool.Url_parser(set_id) + `/filter">
        <div><label>` + tool.Get_language(db, "comment", true) + ` <input name="comment_min" value="` + strconv.Itoa(filter.comment_min) + `"></label></div><hr class="main_hr">
        <div>` + commented_html + `</div><hr class="main_hr">
        <div><label>` + tool.Get_language(db, "upvote", true) + ` <input name="tabom_min" value="` + strconv.Itoa(filter.tabom_min) + `"></label></div><hr class="main_hr">
        <div><label><input type="checkbox" name="mine" value="1"` + mine_checked + `>` + tool.Get_language(db, "my_bbs_post", true) + `</label></div><hr class="main_hr">
        <div><label><input type="checkbox" name="participate" value="1"` + participate_checked + `>` + tool.Get_language(db, "participate_bbs_post", true) + `</label></div><hr class="main_hr">
        <div><label><input type="checkbox" name="tabom_user" value="1"` + tabom_user_checked + `>` + tool.Get_language(db, "my_tabom_bbs_post", true) + `</label></div><hr class="main_hr">
        <div><label>` + tool.Get_language(db, "bbs_comment_author", true) + ` <input name="comment_user" value="` + tool.HTML_escape(filter.comment_user) + `"></label></div><hr class="main_hr">
        <div><label>` + tool.Get_language(db, "bbs_author", true) + ` <input name="author" value="` + tool.HTML_escape(filter.author) + `"></label></div><hr class="main_hr">
        <div>` + prefix_html + `</div><hr class="main_hr">
        <div><label>` + tool.Get_language(db, "tag", true) + ` <input name="tag" value="` + tool.HTML_escape(filter.tag) + `"></label></div><hr class="main_hr">
        <div><button class="__ON_BUTTON__" type="submit">` + tool.Get_language(db, "filter", true) + `</button></div><hr class="main_hr">
        <div><a href="/bbs/in/` + tool.Url_parser(set_id) + `/1">(` + tool.Get_language(db, "reset", true) + `)</a></div>
    </form><hr class="main_hr">`
	}
	data_html += Bbs_list_example_ui(db)

	sort_path := "bbs/in/" + tool.Url_parser(set_id) + "/view/1"
	sort_name := tool.Get_language(db, "page_view_sort", true)
	if sort_type == "view" {
		sort_path = "bbs/in/" + tool.Url_parser(set_id) + "/1"
		sort_name = tool.Get_language(db, "recent", true)
	}
	filter_menu_path := "bbs/in/" + tool.Url_parser(set_id) + "/filter/"
	if filter_path != "" {
		filter_menu_path += filter_path + "/"
	}
	filter_menu_path += "1"
	data_html += `<hr class="main_hr">`
	data_html += `(<a href="/bbs/in/` + tool.Url_parser(set_id) + `/activity/1">` + tool.Get_language(db, "activity_sort", false) + `</a>) `
	data_html += `(<a href="/bbs/in/` + tool.Url_parser(set_id) + `/comment/1">` + tool.Get_language(db, "comment_sort", false) + `</a>) `
	data_html += `(<a href="/bbs/in/` + tool.Url_parser(set_id) + `/tabom/1">` + tool.Get_language(db, "upvote_sort", false) + `</a>) `
	data_html += `(<a href="/bbs/in/` + tool.Url_parser(set_id) + `/excellent/1">` + tool.Get_language(db, "excellent_post", false) + `</a>) `
	data_html += `(<a href="/bbs/in/` + tool.Url_parser(set_id) + `/filter/mine/1">` + tool.Get_language(db, "my_bbs_post", false) + `</a>) `
	data_html += `(<a href="/bbs/in/` + tool.Url_parser(set_id) + `/filter/participate/1">` + tool.Get_language(db, "participate_bbs_post", false) + `</a>) `
	data_html += `(<a href="/bbs/in/` + tool.Url_parser(set_id) + `/filter/tabom_user/1">` + tool.Get_language(db, "my_tabom_bbs_post", false) + `</a>) `
	data_html += `(<a href="/` + filter_menu_path + `">` + tool.Get_language(db, "filter", false) + `</a>)`
	data_html += `<hr class="main_hr">`
	// 관리 권한이 있으면 글 선택 체크박스와 일괄 관리 폼을 노출한다.
	selectable := Bbs_bulk_any_permission(db, config, set_id)
	if selectable {
		data_html += `<form method="post" action="/bbs/bulk/` + tool.Url_parser(set_id) + `">`
	}
	data_html += Get_bbs_list_ui(db, config, data_api_in, map[string]string{}, selectable)
	if selectable {
		data_html += `<hr class="main_hr"><p><button type="submit">` + tool.Get_language(db, "bbs_bulk_select", true) + `</button></p></form>`
	}
	page_path := "/bbs/in/" + tool.Url_parser(set_id) + "/{}"
	if show_filter {
		page_path = "/bbs/in/" + tool.Url_parser(set_id) + "/filter/"
		if filter_path != "" {
			page_path += filter_path + "/"
		}
		page_path += "{}"
	} else if sort_type == "activity" {
		page_path = "/bbs/in/" + tool.Url_parser(set_id) + "/activity/{}"
	} else if sort_type == "view" {
		page_path = "/bbs/in/" + tool.Url_parser(set_id) + "/view/{}"
	} else if sort_type == "comment" {
		page_path = "/bbs/in/" + tool.Url_parser(set_id) + "/comment/{}"
	} else if sort_type == "tabom" {
		page_path = "/bbs/in/" + tool.Url_parser(set_id) + "/tabom/{}"
	} else if sort_type == "excellent" {
		page_path = "/bbs/in/" + tool.Url_parser(set_id) + "/excellent/{}"
	}
	data_html += tool.Get_page_control(
		db,
		tool.Str_to_int(page_num),
		len(data_api_in),
		50,
		page_path,
		has_next,
	)

	if !Bbs_is_special_board(set_id) || set_id == "0" || set_id == thread_bbs_id {
		data_html += `<hr class="main_hr"><div>(<a href="/bbs/set/` + tool.Url_parser(set_id) + `">` + tool.Get_language(db, "bbs_set", false) + `</a>)</div>`
	}

	menu := [][]any{
		{"bbs/main", tool.Get_language(db, "return", true)},
		{"bbs/search/" + tool.Url_parser(set_id), tool.Get_language(db, "search", true)},
	}
	if !tool.IP_or_user(config.IP) {
		board_watch_label := tool.Get_language(db, "bbs_board_watch", true)
		if watch_data := Api_bbs_board_watch_view(config, set_id); watch_data.Response == tool.Api_status_ok {
			if watch_data.Data["watched"] == "true" {
				board_watch_label = tool.Get_language(db, "bbs_board_watch_remove", true)
			}
		}
		menu = append(menu, []any{"bbs_board_watch/" + tool.Url_parser(set_id), board_watch_label})
	}
	if !Bbs_is_special_board(set_id) || set_id == thread_bbs_id {
		add_path := "bbs/edit/" + tool.Url_parser(set_id)
		if set_id == thread_bbs_id && filter.tag != "" {
			add_path += "/document/" + tool.Base64_encode(filter.tag)
		}
		menu = append(menu, []any{add_path, tool.Get_language(db, "post_add", true)})
	}
	menu = append(menu,
		[]any{sort_path, sort_name},
	)

	out := tool.Get_template(
		db,
		config,
		bbs_name,
		data_html,
		[]any{},
		menu,
		map[string]string{},
	)

	return out
}
