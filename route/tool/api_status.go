package tool

// API 응답 상태. JSON의 response 값과 같은 문자열이다.
type Api_status string

const (
	Api_status_ok           Api_status = "ok"
	Api_status_error        Api_status = "error"
	Api_status_require_auth Api_status = "require auth"
	Api_status_not_exist    Api_status = "not exist"
	// backlink 재생성처럼 부분 성공/실패를 상태로 돌려주는 API가 쓴다.
	Api_status_invalid         Api_status = "invalid"
	Api_status_partial_failure Api_status = "partial_failure"
	Api_status_failure         Api_status = "failure"
)

// Api_error는 API 실패를 표현한다. Status는 response 값이고 Code는 선택적인
// 상세 오류 코드(data)다. 성공 payload와 타입이 분리되어 호출부에서 섞이지 않는다.
type Api_error struct {
	Status Api_status
	Code   string
}

func (api_err *Api_error) Error() string {
	if api_err == nil {
		return ""
	}
	if api_err.Code != "" {
		return api_err.Code
	}

	return string(api_err.Status)
}

func New_api_error(status Api_status, code string) *Api_error {
	return &Api_error{Status: status, Code: code}
}

func Api_error_require_auth(code string) *Api_error {
	return &Api_error{Status: Api_status_require_auth, Code: code}
}

func Api_error_not_exist(code string) *Api_error {
	return &Api_error{Status: Api_status_not_exist, Code: code}
}

func Api_error_general(code string) *Api_error {
	return &Api_error{Status: Api_status_error, Code: code}
}
