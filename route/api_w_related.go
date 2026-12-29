package route

import (
	"database/sql"
	"fmt"
	"log"
	"strings"

	"opennamu/route/tool"
)

const (
	related_namespace_prefix_user     = "user:"
	related_namespace_prefix_file     = "file:"
	related_namespace_prefix_category = "category:"
	related_document_enabled_setting  = "related_document_enabled"
)

func Related_document_enabled(db *sql.DB) bool {
	return tool.Get_setting_value_exact(db, related_document_enabled_setting, "", "1") != "0"
}

func Related_is_namespace(name string) bool {
	return strings.HasPrefix(name, related_namespace_prefix_user) ||
		strings.HasPrefix(name, related_namespace_prefix_file) ||
		strings.HasPrefix(name, related_namespace_prefix_category)
}

func Query_related_redirects(db tool.DB_runner, candidate_ids []string) (map[string]bool, error) {
	redirect_set := map[string]bool{}
	if len(candidate_ids) == 0 {
		return redirect_set, nil
	}

	placeholder := ""
	for range candidate_ids {
		if placeholder != "" {
			placeholder += ", "
		}
		placeholder += "?"
	}

	id_args := make([]any, len(candidate_ids))
	for i, id := range candidate_ids {
		id_args[i] = id
	}

	query := "select link from back where type = 'redirect' and link in (" + placeholder + ")"
	stmt, err := db.Prepare(tool.DB_change(query))
	if err != nil {
		return nil, fmt.Errorf("prepare redirect lookup: %w", err)
	}
	defer stmt.Close()

	rows, err := stmt.Query(id_args...)
	if err != nil {
		return nil, fmt.Errorf("query redirect lookup: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var link string
		if err := rows.Scan(&link); err != nil {
			return nil, fmt.Errorf("scan redirect lookup: %w", err)
		}
		redirect_set[link] = true
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate redirect lookup: %w", err)
	}

	return redirect_set, nil
}

type Api_w_related_result struct {
	Response tool.Api_status `json:"response"`
	Data     []string        `json:"data"`
}

func Api_w_related(config tool.Config, doc_name string, raw_data string) (return_data Api_w_related_result, api_err *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	if !Related_document_enabled(db) {
		return Empty_related_result(), nil
	}
	return Api_w_related_core_with_db(db, config, doc_name, raw_data)
}

func Api_w_related_core(config tool.Config, doc_name string, raw_data string) (return_data Api_w_related_result, api_err *tool.Api_error) {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)
	return Api_w_related_core_with_db(db, config, doc_name, raw_data)
}

func Api_w_related_core_with_db(db *sql.DB, config tool.Config, doc_name string, raw_data string) (return_data Api_w_related_result, api_err *tool.Api_error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			return_data, api_err = Related_failure_result("related document processing", fmt.Errorf("%v", recovered))
		}
	}()

	if doc_name == "" {
		return Api_w_related_result{}, tool.Api_error_general("invalid document")
	}

	if !tool.Check_acl(db, doc_name, "", "render", config.IP) {
		return Api_w_related_result{}, tool.Api_error_require_auth("")
	}

	if raw_data == "" || Related_is_namespace(doc_name) {
		return Empty_related_result(), nil
	}

	redirect_source_set, err := Query_related_redirects(db, []string{doc_name})
	if err != nil {
		return Related_failure_result("redirect source lookup", err)
	}
	if redirect_source_set[doc_name] {
		return Empty_related_result(), nil
	}

	candidates, err := tool.Search_index_related(doc_name, raw_data)
	if err != nil {
		return Related_failure_result("Bleve search", err)
	}

	related_ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		related_ids = append(related_ids, candidate.ID)
	}

	redirect_set, err := Query_related_redirects(db, related_ids)
	if err != nil {
		return Related_failure_result("redirect candidate lookup", err)
	}

	result := Related_candidate_names(candidates, redirect_set, func(candidate_name string) bool {
		return tool.Check_acl(db, candidate_name, "", "render", config.IP)
	})

	return Api_w_related_result{Response: tool.Api_status_ok, Data: result}, nil
}

func Empty_related_result() Api_w_related_result {
	return Api_w_related_result{Response: tool.Api_status_ok, Data: []string{}}
}

func Related_failure_result(operation string, err error) (Api_w_related_result, *tool.Api_error) {
	log.Printf("[RELATED] %s failed: %v", operation, err)
	return Api_w_related_result{}, tool.Api_error_general("")
}

func Related_candidate_names(candidates []tool.Search_related_hit, redirect_set map[string]bool, can_render func(string) bool) []string {
	valid_candidates := make([]tool.Search_related_hit, 0, len(candidates))
	best_score := 0.0

	for _, candidate := range candidates {
		if Related_is_namespace(candidate.ID) || redirect_set[candidate.ID] || !can_render(candidate.ID) {
			continue
		}
		valid_candidates = append(valid_candidates, candidate)
		if candidate.Score > best_score {
			best_score = candidate.Score
		}
	}

	result := make([]string, 0, len(valid_candidates))
	if best_score > 0 {
		threshold := tool.Search_related_relative_threshold * best_score
		for _, candidate := range valid_candidates {
			if candidate.Score >= threshold {
				result = append(result, candidate.ID)
				if len(result) == tool.Search_related_result_limit {
					break
				}
			}
		}
	}

	return result
}
