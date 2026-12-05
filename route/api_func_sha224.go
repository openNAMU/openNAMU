package route

import (
	"opennamu/route/tool"
)

// Api_func_sha224_result는 SHA-224 해시 결과다.
type Api_func_sha224_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data"`
}

func Api_func_sha224(config tool.Config, data string) Api_func_sha224_result {
	hash_str := tool.Sha224(data)

	return Api_func_sha224_result{Response: tool.Api_status_ok, Data: hash_str}
}
