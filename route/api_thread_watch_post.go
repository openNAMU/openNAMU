package route

import "opennamu/route/tool"

func Api_thread_watch_post(config tool.Config, topic_num string) *tool.Api_error {
	return Api_bbs_watch_post(config, thread_bbs_id, topic_num)
}
