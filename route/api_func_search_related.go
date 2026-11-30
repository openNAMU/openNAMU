package route

import (
	"strings"

	"opennamu/route/tool"
)

// Api_func_search_related : 검색 결과 페이지에서 기준 문서 하나를 받아 그 문서의 관련 문서를 반환한다.
//
// 검색 페이지가 이미 ACL을 통과한 결과 목록을 가지고 있으므로 View는 그중 첫 문서 이름만 넘긴다.
// 문서 본문 읽기와 ACL 검사는 Api_w_raw가, 관련 문서 후보 생성·필터·점수 계산은 Api_w_related가
// 각각 담당하므로 관련 문서 기능과 동일한 색인 질의·redirect/namespace 제외·상대 임계·개수 제한을
// 그대로 재사용한다. 이 API는 View 없이 단독 호출해도 동작한다.
func Api_func_search_related(config tool.Config, doc_name string) map[string]any {
	doc_name = strings.TrimSpace(doc_name)
	if doc_name == "" {
		return Empty_related_result()
	}

	db := tool.DB_connect()
	enabled := Related_document_enabled(db)
	tool.DB_close(db)
	if !enabled {
		return Empty_related_result()
	}

	raw_api := Api_w_raw(config, doc_name, "", "")
	response, _ := raw_api["response"].(string)
	if response == "require auth" {
		return map[string]any{"response": "require auth"}
	}
	raw_data, _ := raw_api["data"].(string)
	if response != "ok" || raw_data == "" {
		return Empty_related_result()
	}

	return Api_w_related(config, doc_name, raw_data)
}
