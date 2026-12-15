package tool

import (
	"errors"
	"strings"

	"github.com/blevesearch/bleve/v2"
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
	if !Search_index_ready() {
		return nil, errors.New("search index is not ready")
	}

	search_index_lock.RLock()
	index := search_index
	if index == nil || !search_index_ready {
		search_index_lock.RUnlock()
		return nil, errors.New("search index is not ready")
	}
	related_hits, err := Search_index_related_with_index(index, doc_name, raw_data)
	search_index_lock.RUnlock()
	if err != nil {
		Search_index_mark_unavailable("related-document read failed", err)
	}
	return related_hits, err
}

func Search_index_related_with_index(index bleve.Index, doc_name string, raw_data string) ([]Search_related_hit, error) {
	if index == nil || doc_name == "" {
		return []Search_related_hit{}, nil
	}

	query_body := strings.ReplaceAll(strings.ReplaceAll(raw_data, "\r", ""), "\n", " ")
	query_body = Get_slice(query_body, 0, search_related_query_body_max_runes)

	title_query := bleve.NewMatchQuery(Do_remove_spaces(doc_name))
	title_query.SetField("title_search")
	title_query.SetBoost(search_related_title_boost)

	body_query := bleve.NewMatchQuery(query_body)
	body_query.SetField("data")
	body_query.SetBoost(search_related_body_boost)

	query := bleve.NewDisjunctionQuery(title_query, body_query)
	request := bleve.NewSearchRequestOptions(query, search_related_candidate_limit, 0, false)

	result, err := index.Search(request)
	if err != nil {
		return nil, err
	}

	related_hits := make([]Search_related_hit, 0, len(result.Hits))
	for _, hit := range result.Hits {
		if hit.ID == doc_name {
			continue
		}
		related_hits = append(related_hits, Search_related_hit{ID: hit.ID, Score: hit.Score})
	}

	return related_hits, nil
}
