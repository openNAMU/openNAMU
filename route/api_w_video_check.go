package route

import (
	"opennamu/route/tool"
)

// Api_w_video_check returns the YouTube video IDs linked from a document whose
// availability check reached the dead threshold. Access follows the document
// render ACL so a restricted document does not leak its links.
// Api_w_video_check_result는 사용 불가 영상 목록 결과다.
type Api_w_video_check_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_w_video_check(config tool.Config, doc_name string) (Api_w_video_check_result, *tool.Api_error) {
	if doc_name == "" {
		return Api_w_video_check_result{}, tool.Api_error_general("invalid document")
	}

	db := tool.DB_connect()
	defer tool.DB_close(db)

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return Api_w_video_check_result{}, tool.Api_error_require_auth("")
	}

	rows := tool.Query_DB(
		db,
		`select b.title from back b
		inner join external_host_check c on c.host = b.title
		where b.link = ? and b.type = 'external_video' and c.status = 'dead'
		order by b.title`,
		doc_name,
	)
	defer rows.Close()

	video_ids := []string{}
	for rows.Next() {
		key := ""
		if rows.Scan(&key) != nil {
			continue
		}
		if video_id, ok := tool.Ext_video_check_video_id(key); ok {
			video_ids = append(video_ids, video_id)
		}
	}
	if err := rows.Err(); err != nil {
		return Api_w_video_check_result{}, tool.Api_error_general("video check query failed")
	}

	return Api_w_video_check_result{Response: tool.Api_status_ok, Data: video_ids}, nil
}
