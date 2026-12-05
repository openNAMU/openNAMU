package route

import (
	"database/sql"

	"opennamu/route/tool"
)

const recent_change_fetch_size = 200

// Api_list_recent_change_result는 최근 변경 목록 결과다.
type Api_list_recent_change_result struct {
	Response tool.Api_status   `json:"response"`
	Language map[string]string `json:"language,omitempty"`
	Auth     map[string]bool   `json:"auth,omitempty"`
	Data     [][]string        `json:"data"`
}

func Api_list_recent_change(config tool.Config, set_type string, limit string, num string) Api_list_recent_change_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	watch_filter := set_type == "watch"
	if watch_filter {
		if tool.IP_or_user(config.IP) {
			return Api_list_recent_change_result{
				Response: tool.Api_status_require_auth,
				Data:     [][]string{},
			}
		}
		set_type = "normal"
	} else if set_type == "edit" {
		set_type = ""
	}

	limit_int := tool.Str_to_int(limit)
	if limit_int > 50 || limit_int < 0 {
		limit_int = 50
	}

	page_int := tool.Str_to_int(num)
	if page_int > 0 {
		page_int = (page_int * limit_int) - limit_int
	} else {
		page_int = 0
	}

	rc_count_query := "select count(*) from rc where type = ?"
	rc_count_values := []any{set_type}
	if watch_filter {
		rc_count_query += " and exists (select 1 from user_set w where w.id = ? and w.name = 'watchlist' and w.data = rc.title)"
		rc_count_values = append(rc_count_values, config.IP)
	}

	var rc_count int
	tool.QueryRow_DB(
		db,
		rc_count_query,
		[]any{&rc_count},
		rc_count_values...,
	)
	auth_info := tool.Get_auth_info(db, config.IP)
	history_auth := tool.Check_permission_with_auth("history_view", auth_info)

	id_title_list := [][]string{}
	if page_int < rc_count {
		rc_limit := limit_int
		if page_int+rc_limit > rc_count {
			rc_limit = rc_count - page_int
		}

		rc_query := "select id, title from rc where type = ?"
		rc_values := []any{set_type}
		if watch_filter {
			rc_query += " and exists (select 1 from user_set w where w.id = ? and w.name = 'watchlist' and w.data = rc.title)"
			rc_values = append(rc_values, config.IP)
		}
		rc_query += " order by date desc limit ?, ?"

		for _, row := range Recent_change_scan(db, rc_query, rc_values, page_int, rc_limit, config.IP, auth_info) {
			id_title_list = append(id_title_list, []string{row[0], row[1]})
		}
	}

	history_offset := page_int - rc_count
	if history_offset < 0 {
		history_offset = 0
	}
	history_limit := limit_int - len(id_title_list)
	if history_auth && history_limit > 0 {
		history_query := `select h.id, h.title from history h where `
		history_values := []any{}
		if set_type != "normal" {
			history_query += "h.type = ? and "
			history_values = append(history_values, set_type)
		}
		if watch_filter {
			history_query += "exists (select 1 from user_set w where w.id = ? and w.name = 'watchlist' and w.data = h.title) and "
			history_values = append(history_values, config.IP)
		}
		history_query += `not exists (
			select 1 from rc r
			where r.type = ? and r.id = h.id and r.title = h.title
		) order by h.date desc limit ?, ?`
		history_values = append(history_values, set_type)

		for _, row := range Recent_change_scan(db, history_query, history_values, history_offset, history_limit, config.IP, auth_info) {
			id_title_list = append(id_title_list, []string{row[0], row[1]})
		}
	}

	data_list := [][]string{}

	admin_auth := tool.Check_permission_with_auth("hidel", auth_info)
	ip_parser_temp := map[string][]string{}

	for _, id_title := range id_title_list {
		id := id_title[0]
		title := id_title[1]

		date := ""
		ip := ""
		send := ""
		leng := ""
		hide := ""
		type_data := ""
		tool.QueryRow_DB(
			db,
			"select date, ip, send, leng, hide, type from history where id = ? and title = ?",
			[]any{&date, &ip, &send, &leng, &hide, &type_data},
			id, title,
		)

		var ip_pre string
		var ip_render string

		if _, ok := ip_parser_temp[ip]; ok {
			ip_pre = ip_parser_temp[ip][0]
			ip_render = ip_parser_temp[ip][1]
		} else {
			ip_pre = tool.IP_preprocess(db, ip, config.IP)[0]
			ip_render = tool.IP_parser(db, ip, config.IP)

			ip_parser_temp[ip] = []string{ip_pre, ip_render}
		}

		if hide == "" || admin_auth {
			data_list = append(data_list, []string{
				id,
				title,
				date,
				ip_pre,
				send,
				leng,
				hide,
				ip_render,
				type_data,
			})
		} else {
			data_list = append(data_list, []string{"", "", "", "", "", "", hide, "", ""})
		}
	}

	return Api_list_recent_change_result{
		Response: tool.Api_status_ok,
		Language: Api_history_language(db),
		Auth:     Api_history_auth_from_info(auth_info),
		Data:     data_list,
	}
}

// Recent_change_scan reads recent change rows the requester may view. Rows of
// documents whose view ACL denies the requester are skipped and later rows are
// read instead, so one page still fills up.
func Recent_change_scan(db *sql.DB, query string, values []any, offset int, want int, ip string, auth_info map[string]bool) [][2]string {
	row_list := [][2]string{}
	scan_offset := offset
	more := true

	for more && len(row_list) < want {
		values_with_offset := append(append([]any{}, values...), scan_offset, recent_change_fetch_size)

		fetched := 0
		rows := tool.Query_DB(db, query, values_with_offset...)
		for rows.Next() {
			var id string
			var title string
			if err := rows.Scan(&id, &title); err != nil {
				rows.Close()
				panic(err)
			}

			fetched++
			if !tool.Check_acl_with_auth(db, title, "", "render", ip, auth_info) {
				continue
			}

			row_list = append(row_list, [2]string{id, title})
			if len(row_list) >= want {
				break
			}
		}
		rows.Close()

		if fetched < recent_change_fetch_size {
			more = false
		}
		scan_offset += fetched
	}

	return row_list
}
