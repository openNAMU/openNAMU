package tool

// Api_error_response는 실패를 기존 JSON 형태로 직렬화하는 타입이다.
type Api_error_response struct {
	Response Api_status `json:"response"`
	Data     string     `json:"data,omitempty"`
}

func (api_err *Api_error) To_response() Api_error_response {
	response := Api_error_response{Response: Api_status_error}
	if api_err == nil {
		response.Response = Api_status_ok
		return response
	}
	if api_err.Status != "" {
		response.Response = api_err.Status
	}
	response.Data = api_err.Code

	return response
}
