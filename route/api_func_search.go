package route

import (
	"database/sql"
	"strings"

	"opennamu/route/tool"
)

const (
	search_result_page_size  = 50
	search_result_fetch_size = 200
)

func Api_func_search_ui(config tool.Config, title_list []string, keyword string, search_type string) []map[string]string {
	data_list := []map[string]string{}
	if search_type != "data" {
		for _, title := range title_list {
			data_list = append(data_list, map[string]string{
				"title":      title,
				"title_html": Search_highlight(title, keyword),
			})
		}
		return data_list
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	data_map := map[string]string{}
	if len(title_list) > 0 {
		placeholder_list := []string{}
		values := []any{}
		for _, title := range title_list {
			placeholder_list = append(placeholder_list, "?")
			values = append(values, title)
		}

		rows := tool.Query_DB(
			db,
			"select title, coalesce(data, '') from data where title in ("+strings.Join(placeholder_list, ", ")+")",
			values...,
		)
		defer rows.Close()

		for rows.Next() {
			title := ""
			data := ""
			if rows.Scan(&title, &data) != nil {
				continue
			}
			data_map[title] = data
		}
	}

	auth_info := tool.Get_auth_info(db, config.IP)
	for _, title := range title_list {
		temp_data := map[string]string{
			"title":      title,
			"title_html": Search_highlight(title, keyword),
		}
		if tool.Check_acl_with_auth(db, title, "", "render", config.IP, auth_info) {
			temp_data["search_snippet_html"] = Search_snippet(data_map[title], keyword)
		}
		data_list = append(data_list, temp_data)
	}
	return data_list
}

// Api_func_search_result는 검색 결과다.
type Api_func_search_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
	Has_next bool            `json:"has_next"`
}

func Api_func_search(config tool.Config, keyword string, num_str string, search_type string) Api_func_search_result {
	page := tool.Str_to_int(num_str)
	num := 0
	if page*search_result_page_size > 0 {
		num = page*search_result_page_size - search_result_page_size
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	title_list, has_next := Search_allowed_title_list(config, db, keyword, search_type, num, search_result_page_size+1)

	return Api_func_search_result{Response: tool.Api_status_ok, Data: title_list, Has_next: has_next}
}

// Search_sql_title_list reads one chunk of search results from the database.
func Search_sql_title_list(db *sql.DB, query string, pattern string, offset int, limit int) []string {
	title_list := []string{}

	rows := tool.Query_DB(db, query, pattern, offset, limit)
	defer rows.Close()

	for rows.Next() {
		var title string

		err := rows.Scan(&title)
		if err != nil {
			panic(err)
		}

		title_list = append(title_list, title)
	}

	return title_list
}

// Search_allowed_title_list collects search result titles the requester may
// render. Restricted documents are skipped and later results are read instead,
// so a page still fills up; the LIKE wildcards of the keyword are escaped so a
// search cannot be used as a wildcard oracle against restricted bodies.
func Search_allowed_title_list(config tool.Config, db *sql.DB, keyword string, search_type string, offset int, want int) ([]string, bool) {
	name := keyword
	query := "select title from data where data collate nocase like ? escape '!' order by title limit ?, ?"
	if search_type == "title" {
		name = tool.Do_remove_spaces(name)
		query = "select title from data where replace(title, ' ', '') collate nocase like ? escape '!' order by title limit ?, ?"
	}

	// Move_all_like_escape는 이동 기능과 같은 LIKE escape 규칙(!)을 쓴다.
	pattern := "%" + Move_all_like_escape(name) + "%"

	allowed_list := []string{}
	scan_offset := offset
	use_index := false
	source_decided := false
	more := true

	// 제목이 수백 개여도 권한 정보는 한 번만 조회한다.
	auth_info := tool.Get_auth_info(db, config.IP)

	for more && len(allowed_list) < want {
		batch_list := []string{}

		if !source_decided {
			source_decided = true

			if keyword != "" {
				if index_list, ok := tool.Search_index_search(name, search_type, scan_offset, search_result_fetch_size); ok {
					use_index = true
					batch_list = index_list
				}
			}

			if !use_index {
				batch_list = Search_sql_title_list(db, query, pattern, scan_offset, search_result_fetch_size)
			}
		} else if use_index {
			index_list, ok := tool.Search_index_search(name, search_type, scan_offset, search_result_fetch_size)
			if ok {
				batch_list = index_list
			} else {
				// 인덱스를 더 쓸 수 없으면 같은 위치부터 SQL로 이어서 읽는다.
				use_index = false
				batch_list = Search_sql_title_list(db, query, pattern, scan_offset, search_result_fetch_size)
			}
		} else {
			batch_list = Search_sql_title_list(db, query, pattern, scan_offset, search_result_fetch_size)
		}

		if len(batch_list) < search_result_fetch_size {
			more = false
		}
		if len(batch_list) == 0 {
			break
		}

		scan_offset += len(batch_list)

		for _, title := range batch_list {
			if !tool.Check_acl_with_auth(db, title, "", "render", config.IP, auth_info) {
				continue
			}

			allowed_list = append(allowed_list, title)
			if len(allowed_list) >= want {
				break
			}
		}
	}

	has_next := len(allowed_list) >= want
	if has_next {
		allowed_list = allowed_list[:want-1]
	}

	return allowed_list, has_next
}
