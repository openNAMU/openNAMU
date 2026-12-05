package route

import "opennamu/route/tool"

// Api_topic_bbs_comment는 토픽 댓글 정보다.
type Api_topic_bbs_comment struct {
	Id        string `json:"id"`
	Data      string `json:"data"`
	Date      string `json:"date"`
	Ip        string `json:"ip"`
	Ip_render string `json:"ip_render"`
	Blind     string `json:"blind"`
}

// Api_topic_bbs_language는 토픽 UI 언어 문자열이다.
type Api_topic_bbs_language struct {
	Tool   string `json:"tool"`
	Render string `json:"render"`
}

// Api_topic_bbs_result는 토픽 조회 결과다.
type Api_topic_bbs_result struct {
	Response tool.Api_status         `json:"response"`
	Length   string                  `json:"length,omitempty"`
	Data     []Api_topic_bbs_comment `json:"data,omitempty"`
	Language *Api_topic_bbs_language `json:"language,omitempty"`
}

func Api_topic_bbs(config tool.Config, tool_name string, topic_num string, s_num string, e_num string) (Api_topic_bbs_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	if tool_name == "length" {
		if blocked, is_blocked := Api_thread_bbs_length_check(config, topic_num); is_blocked {
			if blocked.Missing != nil {
				return Api_topic_bbs_result{Response: blocked.Missing.Response}, nil
			}
			return Api_topic_bbs_result{Response: blocked.Denied.Response}, nil
		}
		length_data, length_err := Api_thread_bbs_length(config, topic_num)
		if length_err != nil {
			return Api_topic_bbs_result{Response: length_err.Status}, length_err
		}
		return Api_topic_bbs_result{Response: length_data.Response, Length: length_data.Comment}, nil
	}

	thread_data, thread_err := Api_thread_bbs(config, tool_name, topic_num, s_num, e_num)
	if thread_err != nil {
		return Api_topic_bbs_result{Response: thread_err.Status}, thread_err
	}
	result := Api_topic_bbs_result{Response: thread_data.Response}

	comments := thread_data.Data
	data_list := []Api_topic_bbs_comment{}
	for _, comment := range comments {
		data_list = append(data_list, Api_topic_bbs_comment{
			Id:        comment["code"],
			Data:      comment["comment"],
			Date:      comment["comment_date"],
			Ip:        comment["comment_user_id"],
			Ip_render: comment["comment_user_id_render"],
			Blind:     comment["blind"],
		})
	}

	result.Data = data_list
	result.Language = &Api_topic_bbs_language{
		Tool:   tool.Get_language(db, "tool", false),
		Render: tool.Get_language(db, "render", false),
	}

	return result, nil
}
