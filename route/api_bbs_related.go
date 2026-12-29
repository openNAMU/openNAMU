package route

import (
	"log"
	"strings"

	"opennamu/route/tool"
)

type Api_bbs_related_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_bbs_related(config tool.Config, set_id string, set_code string) (Api_bbs_related_result, *tool.Api_error) {
	return_data := Api_bbs_related_result{Response: tool.Api_status_ok, Data: []string{}}
	set_id = strings.TrimSpace(set_id)
	set_code = strings.TrimSpace(set_code)
	if set_id == "" || set_code == "" {
		return return_data, tool.Api_error_general("invalid data")
	}

	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !Related_document_enabled(db) {
		return return_data, nil
	}

	post := Api_bbs_w(config, set_id, set_code)
	if post.Response == tool.Api_status_require_auth {
		return return_data, tool.Api_error_require_auth("")
	}
	if post.Response != tool.Api_status_ok || len(post.Data) == 0 {
		return return_data, tool.Api_error_not_exist("")
	}

	title := strings.TrimSpace(post.Data["title"])
	raw_data := post.Data["data"]
	if title == "" && strings.TrimSpace(raw_data) == "" {
		return return_data, nil
	}

	candidates, err := tool.Search_index_related_text(title, raw_data, post.Data["document"])
	if err != nil {
		log.Printf("[RELATED] bbs related document processing failed: %v", err)
		return Api_bbs_related_result{}, tool.Api_error_general("")
	}

	related_ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		related_ids = append(related_ids, candidate.ID)
	}

	redirect_set, err := Query_related_redirects(db, related_ids)
	if err != nil {
		log.Printf("[RELATED] bbs related document redirect lookup failed: %v", err)
		return Api_bbs_related_result{}, tool.Api_error_general("")
	}

	result := Related_candidate_names(candidates, redirect_set, func(candidate_name string) bool {
		return tool.Check_acl(db, candidate_name, "", "render", config.IP)
	})
	return Api_bbs_related_result{Response: tool.Api_status_ok, Data: result}, nil
}
