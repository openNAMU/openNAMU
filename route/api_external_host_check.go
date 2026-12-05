package route

import (
	"opennamu/route/tool"
)

const external_host_check_page_size = 50

// Api_external_dead_list_result는 외부 링크 사망 목록 결과다.
type Api_external_dead_list_result struct {
	Response tool.Api_status `json:"response"`
	Data     [][]string      `json:"data"`
	Total    int             `json:"total"`
}

// Api_external_status_result는 외부 호스트 검사 상태다.
type Api_external_status_result struct {
	Response     tool.Api_status `json:"response"`
	Counts       map[string]int  `json:"counts"`
	Last_checked string          `json:"last_checked"`
}

func Api_external_host_check_dead_list(config tool.Config, page_str string) Api_external_dead_list_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_external_dead_list_result{}
	if !tool.Check_permission(db, "setting_backlink", config.IP) {
		return_data.Response = tool.Api_status_require_auth
		return_data.Data = [][]string{}
		return return_data
	}

	total := 0
	tool.QueryRow_DB(
		db,
		`select count(*)
		from back b
		inner join external_host_check c on c.host = b.title
		inner join data d on d.title = b.link
		where b.type = 'external' and c.status = 'dead'`,
		[]any{&total},
	)

	page := tool.Str_to_int(page_str)
	offset := 0
	if page*external_host_check_page_size > 0 {
		offset = page*external_host_check_page_size - external_host_check_page_size
	}

	rows := tool.Query_DB(
		db,
		`select b.link, b.title, c.fail_since, c.last_checked, c.last_code
		from back b
		inner join external_host_check c on c.host = b.title
		inner join data d on d.title = b.link
		where b.type = 'external' and c.status = 'dead'
		order by c.fail_since asc, b.link asc
		limit ?, ?`,
		offset,
		external_host_check_page_size,
	)
	defer rows.Close()

	data := [][]string{}
	for rows.Next() {
		doc_name := ""
		host := ""
		fail_since := ""
		last_checked := ""
		last_code := ""
		if err := rows.Scan(&doc_name, &host, &fail_since, &last_checked, &last_code); err != nil {
			return_data.Response = tool.Api_status_error
			return_data.Data = [][]string{}
			return return_data
		}
		data = append(data, []string{doc_name, host, fail_since, last_checked, last_code})
	}
	if err := rows.Err(); err != nil {
		return_data.Response = tool.Api_status_error
		return_data.Data = [][]string{}
		return return_data
	}

	return_data.Response = tool.Api_status_ok
	return_data.Data = data
	return_data.Total = total

	return return_data
}

func Api_external_host_check_status(config tool.Config) Api_external_status_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_external_status_result{}
	if !tool.Check_permission(db, "setting_backlink", config.IP) {
		return_data.Response = tool.Api_status_require_auth
		return_data.Counts = map[string]int{}
		return return_data
	}

	counts := map[string]int{}
	rows := tool.Query_DB(db, "select status, count(*) from external_host_check where host not like 'youtube:%' group by status")
	for rows.Next() {
		status := ""
		count := 0
		if rows.Scan(&status, &count) != nil {
			continue
		}
		counts[status] = count
	}
	rows.Close()

	last_checked := ""
	tool.QueryRow_DB(
		db,
		"select coalesce(max(last_checked), '') from external_host_check where host not like 'youtube:%'",
		[]any{&last_checked},
	)

	return_data.Response = tool.Api_status_ok
	return_data.Counts = counts
	return_data.Last_checked = last_checked

	return return_data
}

// Api_external_video_check_dead_list lists documents that link to YouTube
// videos whose availability check reached the dead threshold. The list is
// capped because it is an admin overview, not an API pagination surface.
func Api_external_video_check_dead_list(config tool.Config) Api_external_dead_list_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_external_dead_list_result{}
	if !tool.Check_permission(db, "setting_backlink", config.IP) {
		return_data.Response = tool.Api_status_require_auth
		return_data.Data = [][]string{}
		return return_data
	}

	rows := tool.Query_DB(
		db,
		`select b.link, b.title, c.fail_since, c.last_checked, c.last_code
		from back b
		inner join external_host_check c on c.host = b.title
		inner join data d on d.title = b.link
		where b.type = 'external_video' and c.status = 'dead'
		order by c.fail_since asc, b.link asc
		limit 100`,
	)
	defer rows.Close()

	data := [][]string{}
	for rows.Next() {
		doc_name := ""
		key := ""
		fail_since := ""
		last_checked := ""
		last_code := ""
		if rows.Scan(&doc_name, &key, &fail_since, &last_checked, &last_code) != nil {
			continue
		}
		video_id, ok := tool.Ext_video_check_video_id(key)
		if !ok {
			continue
		}
		data = append(data, []string{doc_name, video_id, fail_since, last_checked, last_code})
	}
	if err := rows.Err(); err != nil {
		return_data.Response = tool.Api_status_error
		return_data.Data = [][]string{}
		return return_data
	}

	return_data.Response = tool.Api_status_ok
	return_data.Data = data

	return return_data
}
