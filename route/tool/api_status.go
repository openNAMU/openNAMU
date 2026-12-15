package tool

type Api_status string

const (
	Api_status_ok           Api_status = "ok"
	Api_status_error        Api_status = "error"
	Api_status_require_auth Api_status = "require auth"
	Api_status_not_exist    Api_status = "not exist"

	Api_status_invalid         Api_status = "invalid"
	Api_status_partial_failure Api_status = "partial_failure"
	Api_status_failure         Api_status = "failure"
)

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
