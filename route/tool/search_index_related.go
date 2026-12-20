package tool

import (
	"errors"
	"strings"

	"github.com/blevesearch/bleve/v2"
	bleve_query "github.com/blevesearch/bleve/v2/search/query"
)

const (
	search_related_candidate_limit      = 20
	Search_related_result_limit         = 5
	search_related_title_boost          = 3.0
	search_related_body_boost           = 1.0
	search_related_query_body_max_runes = 6000
	Search_related_relative_threshold   = 0.35
)

type Search_related_hit struct {
	ID    string
	Score float64
}

func Search_index_related(doc_name string, raw_data string) ([]Search_related_hit, error) {
	if doc_name == "" {
		return []Search_related_hit{}, nil
	}
	return Search_index_related_text(doc_name, raw_data, doc_name)
}

func Search_index_related_text(title string, raw_data string, exclude_id string) ([]Search_related_hit, error) {
	if title == "" && raw_data == "" {
		return []Search_related_hit{}, nil
	}
	if !Search_index_ready() {
		return nil, errors.New("search index is not ready")
	}

	search_index_lock.RLock()
	index := search_index
	if index == nil || !search_index_ready {
		search_index_lock.RUnlock()
		return nil, errors.New("search index is not ready")
	}
	related_hits, err := Search_index_related_text_with_index(index, title, raw_data, exclude_id)
	search_index_lock.RUnlock()
	if err != nil {
		Search_index_mark_unavailable("related-document read failed", err)
	}
	return related_hits, err
}

func Search_index_related_with_index(index bleve.Index, doc_name string, raw_data string) ([]Search_related_hit, error) {
	if doc_name == "" {
		return []Search_related_hit{}, nil
	}
	return Search_index_related_text_with_index(index, doc_name, raw_data, doc_name)
}

func Search_index_related_text_with_index(index bleve.Index, title string, raw_data string, exclude_id string) ([]Search_related_hit, error) {
	if index == nil || (title == "" && raw_data == "") {
		return []Search_related_hit{}, nil
	}

	queries := []bleve_query.Query{}
	if title != "" {
		title_query := bleve.NewMatchQuery(Do_remove_spaces(title))
		title_query.SetField("title_search")
		title_query.SetBoost(search_related_title_boost)
		queries = append(queries, title_query)
	}

	query_body := strings.ReplaceAll(strings.ReplaceAll(raw_data, "\r", ""), "\n", " ")
	query_body = Get_slice(query_body, 0, search_related_query_body_max_runes)
	if query_body != "" {
		body_query := bleve.NewMatchQuery(query_body)
		body_query.SetField("data")
		body_query.SetBoost(search_related_body_boost)
		queries = append(queries, body_query)
	}

	if len(queries) == 0 {
		return []Search_related_hit{}, nil
	}

	var search_query bleve_query.Query = queries[0]
	if len(queries) > 1 {
		search_query = bleve.NewDisjunctionQuery(queries...)
	}
	request := bleve.NewSearchRequestOptions(search_query, search_related_candidate_limit, 0, false)

	result, err := index.Search(request)
	if err != nil {
		return nil, err
	}

	related_hits := make([]Search_related_hit, 0, len(result.Hits))
	for _, hit := range result.Hits {
		if exclude_id != "" && hit.ID == exclude_id {
			continue
		}
		related_hits = append(related_hits, Search_related_hit{ID: hit.ID, Score: hit.Score})
	}

	return related_hits, nil
}
