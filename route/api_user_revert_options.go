package route

import (
	"net/url"
	"strings"
	"time"

	"opennamu/route/tool"
)

const (
	user_revert_default_max_docs   = 100
	user_revert_max_docs_limit     = 500
	user_revert_default_batch_size = 25
	user_revert_batch_limit        = 200
	user_revert_default_window     = 24 * time.Hour
	user_revert_default_send       = "관리자 일괄 되돌리기"
	user_revert_max_filter         = 20
)

// User_revert_options is the parsed request of the bulk user revert tool.
type User_revert_options struct {
	User          string
	Confirm       string
	Confirm_force bool
	Since         string
	Until         string
	All_time      bool
	Prefix        []string
	ExcludePrefix []string
	OnlyDoc       string
	Types         []string
	Mode          string
	Conflict      string
	Deleted       string
	Acl_denied    string
	IncludeHidden bool
	MaxDocs       int
	BatchSize     int
	Cursor        string
	Done          int
	Send          string
}

// User_revert_options_parse reads one request. It only normalizes values; the
// permission, time window and confirm fields are validated separately.
func User_revert_options_parse(values url.Values) User_revert_options {
	options := User_revert_options{
		User:          strings.TrimSpace(values.Get("user")),
		Confirm:       strings.TrimSpace(values.Get("confirm")),
		Confirm_force: values.Get("confirm_force") != "",
		Since:         strings.TrimSpace(values.Get("since")),
		Until:         strings.TrimSpace(values.Get("until")),
		All_time:      values.Get("all_time") != "",
		OnlyDoc:       strings.TrimSpace(values.Get("only_doc")),
		Mode:          strings.TrimSpace(values.Get("mode")),
		Conflict:      strings.TrimSpace(values.Get("conflict")),
		Deleted:       strings.TrimSpace(values.Get("deleted")),
		Acl_denied:    strings.TrimSpace(values.Get("acl_denied")),
		IncludeHidden: values.Get("include_hidden") != "",
		Cursor:        strings.TrimSpace(values.Get("cursor")),
		Done:          tool.Str_to_int(values.Get("done")),
		Send:          strings.TrimSpace(values.Get("send")),
		MaxDocs:       tool.Str_to_int(values.Get("max_docs")),
		BatchSize:     tool.Str_to_int(values.Get("batch_size")),
	}

	options.Prefix = User_revert_option_lines(values.Get("prefix"))
	options.ExcludePrefix = User_revert_option_lines(values.Get("exclude_prefix"))
	options.Types = User_revert_option_lines(values.Get("types"))

	if options.Mode == "" {
		options.Mode = "before_first"
	}
	if options.Conflict == "" {
		options.Conflict = "skip"
	}
	if options.Deleted == "" {
		options.Deleted = "skip"
	}
	if options.Acl_denied == "" {
		options.Acl_denied = "skip"
	}
	if options.BatchSize < 1 || options.BatchSize > user_revert_batch_limit {
		options.BatchSize = user_revert_default_batch_size
	}
	if options.MaxDocs < 0 || options.MaxDocs > user_revert_max_docs_limit {
		options.MaxDocs = user_revert_default_max_docs
	}
	if options.Send == "" {
		options.Send = user_revert_default_send
	}

	now := time.Now()
	until := now
	if options.Until != "" {
		if parsed, ok := User_revert_time_parse(options.Until); ok {
			until = parsed
		}
	}
	since := until.Add(-user_revert_default_window)
	if options.Since != "" {
		if parsed, ok := User_revert_time_parse(options.Since); ok {
			since = parsed
		}
	}
	options.Since = since.Format("2006-01-02 15:04:05")
	options.Until = until.Format("2006-01-02 15:04:05")

	return options
}

// User_revert_time_parse accepts a date or a date and time.
func User_revert_time_parse(value string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, true
		}
	}

	return time.Time{}, false
}

// User_revert_option_lines splits a newline list option and keeps it bounded.
func User_revert_option_lines(value string) []string {
	list := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(value, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		list = append(list, line)
		if len(list) >= user_revert_max_filter {
			break
		}
	}

	return list
}

// User_revert_options_validate enforces the required confirmation fields.
func User_revert_options_validate(options User_revert_options, for_run bool) *tool.Api_error {
	if options.User == "" {
		return tool.Api_error_general("user")
	}
	if len([]rune(options.User)) > 255 {
		return tool.Api_error_general("user")
	}
	if !for_run {
		return nil
	}

	// 실행 전 확인: 대상 문자열을 그대로 다시 입력해야 한다.
	if options.Confirm != options.User {
		return tool.Api_error_general("confirm")
	}
	if options.Conflict == "force" && !options.Confirm_force {
		return tool.Api_error_general("confirm force")
	}

	return nil
}
