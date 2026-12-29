package route

import (
	"database/sql"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"opennamu/route/tool"

	"github.com/dlclark/regexp2"
)

var filter_non_digit_regex = regexp.MustCompile(`[^0-9]`)

func Api_filter_add_post(config tool.Config, kind string, name string, values url.Values) *tool.Api_error {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	spec, ok := Get_filter_spec(kind)
	if !ok {
		return tool.Api_error_general("")
	}
	if !tool.Check_permission(db, "filter_manage", config.IP) {
		return tool.Api_error_require_auth("")
	}

	title := values.Get("title")
	if title == "" {
		title = values.Get("name")
	}
	if title == "" {
		title = name
	}
	if title == "" && kind != "external_image" && kind != "html" {
		title = "test"
	}

	run_write := func(write func(tool.DB_runner)) {
		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			write(tx)
			return nil
		}); err != nil {
			panic(err)
		}
	}

	if kind == "external_image" {
		title = strings.ToLower(strings.TrimSpace(title))
		parsed, err := url.Parse("https://" + title)
		if title == "" || err != nil || parsed.Host != title || parsed.Hostname() == "" || parsed.Port() != "" || parsed.User != nil {
			return tool.Api_error_general("")
		}
		run_write(func(tx tool.DB_runner) {
			if name != "" && name != title {
				tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", name, spec.db_kind)
			}
			tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", title, spec.db_kind)
			tool.Exec_DB(tx, "insert into html_filter (html, kind, plus, plus_t) values (?, ?, '', '')", title, spec.db_kind)
		})
	} else if kind == "html" {
		title = strings.ToLower(strings.TrimSpace(title))
		if !html_filter_tag_regex.MatchString(title) || html_filter_blocked_tags[title] {
			return tool.Api_error_general("")
		}
		run_write(func(tx tool.DB_runner) {
			if name != "" && name != title {
				tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", name, spec.db_kind)
			}
			tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", title, spec.db_kind)
			tool.Exec_DB(tx, "insert into html_filter (html, kind, plus, plus_t) values (?, ?, '', '')", title, spec.db_kind)
		})
	} else if kind == "inter_wiki" || kind == "outer_link" {
		run_write(func(tx tool.DB_runner) {
			if name != "" && name != title {
				tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", name, spec.db_kind)
			}
			tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", title, spec.db_kind)
			tool.Exec_DB(tx, "insert into html_filter (html, plus, plus_t, kind) values (?, ?, ?, ?)", title, values.Get("link"), values.Get("icon"), spec.db_kind)
			if kind == "inter_wiki" {
				if name != "" && name != title {
					tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = 'inter_wiki_sub'", name)
				}
				tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = 'inter_wiki_sub'", title)
				tool.Exec_DB(tx, "insert into html_filter (html, plus, plus_t, kind) values (?, 'inter_wiki_type', ?, 'inter_wiki_sub')", title, values.Get("inter_type"))
			}
		})
	} else if kind == "edit_filter" {
		content := values.Get("content")
		if _, err := regexp.Compile(content); err != nil {
			return tool.Api_error_general("")
		}
		filter_name := name
		if filter_name == "" {
			filter_name = title
		}
		end := "X"
		if days, err := strconv.Atoi(strings.TrimSpace(values.Get("day"))); err == nil && days > 0 {
			end = strconv.Itoa(days * 24 * 60 * 60)
		}
		run_write(func(tx tool.DB_runner) {
			tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = 'regex_filter'", filter_name)
			tool.Exec_DB(tx, "insert into html_filter (html, plus, plus_t, kind) values (?, ?, ?, 'regex_filter')", filter_name, content, end)
		})
	} else if kind == "replace_filter" {
		if title == "" {
			return tool.Api_error_general("")
		}
		r, err := regexp2.Compile(title, 0)
		if err != nil {
			return tool.Api_error_general("")
		}
		if _, err := r.Replace("", values.Get("replacement"), -1, -1); err != nil {
			return tool.Api_error_general("")
		}
		run_write(func(tx tool.DB_runner) {
			if name != "" && name != title {
				tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", name, spec.db_kind)
			}
			tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", title, spec.db_kind)
			tool.Exec_DB(tx, "insert into html_filter (html, kind, plus, plus_t) values (?, ?, ?, '')", title, spec.db_kind, values.Get("replacement"))
		})
	} else if kind == "document" {
		acl_data, acl_ok := Document_filter_acl_data(db, values.Get("acl"))
		if !acl_ok {
			return tool.Api_error_general("")
		}
		doc_name := values.Get("name")
		if doc_name == "" {
			return tool.New_api_error(tool.Api_status("redirect"), "")
		}
		if _, err := regexp2.Compile(values.Get("regex"), 0); err != nil {
			return tool.Api_error_general("")
		}
		run_write(func(tx tool.DB_runner) {
			if name != "" && name != doc_name {
				tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = 'document'", name)
			}
			tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = 'document'", doc_name)
			tool.Exec_DB(tx, "insert into html_filter (html, kind, plus, plus_t) values (?, 'document', ?, ?)", doc_name, values.Get("regex"), acl_data)
		})
	} else {
		plus := ""
		switch kind {
		case "name_filter", "file_filter":
			if _, err := regexp.Compile(title); err != nil {
				return tool.Api_error_general("")
			}
		case "extension_filter":
			plus = filter_non_digit_regex.ReplaceAllString(values.Get("max_file_size"), "")
		case "template":
			plus = values.Get("exp")
		case "edit_top":
			plus = values.Get("markup")
		}
		run_write(func(tx tool.DB_runner) {
			if name != "" && name != title {
				tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", name, spec.db_kind)
			}
			tool.Exec_DB(tx, "delete from html_filter where html = ? and kind = ?", title, spec.db_kind)
			tool.Exec_DB(tx, "insert into html_filter (html, kind, plus, plus_t) values (?, ?, ?, '')", title, spec.db_kind, plus)
		})
	}

	tool.Do_insert_auth_history(db, config.IP, "filter_save ("+kind+")")
	return nil
}
