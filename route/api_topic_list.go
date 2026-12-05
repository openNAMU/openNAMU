package route

import "opennamu/route/tool"

func Api_topic_list(config tool.Config, num string, doc_name string, do_type string) (Api_topic_list_result, *tool.Api_error) {
	return Api_topic_list_bbs(config, num, doc_name, do_type)
}
