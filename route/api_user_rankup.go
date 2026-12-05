package route

import (
	"strings"

	"opennamu/route/tool"
)

func User_rankup_condition(data string) string {
	return tool.Rankup_condition_type(data)
}

// Api_user_rankup_condition은 승급 조건 값이다.
type Api_user_rankup_condition struct {
	Edit *int `json:"edit,omitempty"`
	Time *int `json:"time,omitempty"`
}

// Api_user_rankup_result는 승급 조건 결과다.
type Api_user_rankup_result struct {
	Response tool.Api_status            `json:"response"`
	Trust_a  *Api_user_rankup_condition `json:"trust_a,omitempty"`
	Trust_b  *Api_user_rankup_condition `json:"trust_b,omitempty"`
	Trust_c  *Api_user_rankup_condition `json:"trust_c,omitempty"`
	Trust_d  *Api_user_rankup_condition `json:"trust_d,omitempty"`
	Language *map[string]string         `json:"language,omitempty"`
}

// Rankup_result_slot은 승급 그룹 이름에 해당하는 결과 필드를 돌려준다.
// 그룹 목록(tool.Rankup_group_list)과 반드시 일치해야 한다.
func Rankup_result_slot(result *Api_user_rankup_result, group string) **Api_user_rankup_condition {
	switch group {
	case "trust_a":
		return &result.Trust_a
	case "trust_b":
		return &result.Trust_b
	case "trust_c":
		return &result.Trust_c
	case "trust_d":
		return &result.Trust_d
	}

	return nil
}

func Api_user_rankup(config tool.Config, rankup_name string) Api_user_rankup_result {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	ip := config.IP
	if tool.IP_or_user(ip) {
		language := map[string]string{
			"authority_error": tool.Get_language(db, "authority_error", false),
		}

		return Api_user_rankup_result{Response: tool.Api_status_require_auth, Language: &language}
	}

	coverage := ""
	if rankup_name != "" {
		coverage = rankup_name
	}

	end_data := Api_user_rankup_result{Response: tool.Api_status_ok}
	for _, condition_data := range tool.Get_setting(db, "rankup_condition", coverage) {
		if len(condition_data) < 2 || !tool.Auth_group_name_rankup(condition_data[1]) {
			continue
		}

		condition_list, ok := tool.Rankup_condition_list(condition_data[0])
		if !ok {
			continue
		}

		slot := Rankup_result_slot(&end_data, condition_data[1])
		if slot == nil {
			continue
		}
		if *slot == nil {
			*slot = &Api_user_rankup_condition{}
		}

		for _, condition := range condition_list {
			split_data := strings.Fields(condition)
			if len(split_data) != 2 || User_rankup_condition(split_data[0]) != "int" {
				continue
			}

			condition_value := tool.Str_to_int(split_data[1])
			switch split_data[0] {
			case "edit":
				(*slot).Edit = &condition_value
			case "time":
				(*slot).Time = &condition_value
			}
		}
	}

	return end_data
}
