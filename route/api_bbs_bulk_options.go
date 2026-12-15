package route

import (
	"net/url"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

const (
	bbs_bulk_max_post      = 100
	bbs_bulk_closed_prefix = "닫힘"
)

type Bbs_bulk_options struct {
	Set_id    string
	Codes     []string
	SelectAll bool
	Action    string
	Prefix    string
	Suffix    string
	From      string
	To        string
	Confirm   string
	Move_to   string
	Ack       bool
}

func Bbs_bulk_options_parse(set_id string, values url.Values) Bbs_bulk_options {
	options := Bbs_bulk_options{
		Set_id:    set_id,
		SelectAll: values.Get("all") != "",
		Action:    strings.TrimSpace(values.Get("action")),
		Prefix:    values.Get("title_prefix"),
		Suffix:    values.Get("title_suffix"),
		From:      values.Get("replace_from"),
		To:        values.Get("replace_to"),
		Confirm:   strings.TrimSpace(values.Get("confirm")),
		Move_to:   strings.TrimSpace(values.Get("move_to")),
		Ack:       values.Get("ack") != "",
	}

	seen := map[string]bool{}
	for _, code := range values["code"] {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] || !Bbs_bulk_code_valid(code) {
			continue
		}
		seen[code] = true
		options.Codes = append(options.Codes, code)
	}

	return options
}

func Bbs_bulk_code_valid(code string) bool {
	if code == "" || len(code) > 18 {
		return false
	}
	for _, ch := range code {
		if ch < '0' || ch > '9' {
			return false
		}
	}

	return code[0] != '0'
}

func Bbs_bulk_options_validate(db tool.DB_runner, options Bbs_bulk_options) *tool.Api_error {
	switch options.Action {
	case "close", "open", "pin", "unpin", "blind", "unblind", "delete", "move":
		if options.Action == "move" {
			if !Bbs_bulk_code_valid(options.Move_to) || options.Move_to == options.Set_id {
				return tool.Api_error_general("bbs bulk target")
			}
			name := ""
			if !tool.Query_row_DB(
				db,
				"select set_data from bbs_set where set_id = ? and set_name = 'bbs_name'",
				[]any{&name},
				options.Move_to,
			) {
				return tool.Api_error_general("bbs bulk target")
			}
		}
	case "rename":
		if options.Prefix == "" && options.Suffix == "" && (options.From == "" && options.To == "") {
			return tool.Api_error_general("bbs bulk rename empty")
		}
	default:
		return tool.Api_error_general("bbs bulk action")
	}

	if !options.SelectAll && len(options.Codes) == 0 {
		return tool.Api_error_general("bbs bulk empty")
	}
	if len(options.Codes) > bbs_bulk_max_post {
		return tool.Api_error_general("bbs bulk too many")
	}

	return nil
}

func Bbs_bulk_selected_codes(db tool.DB_runner, options Bbs_bulk_options) []string {
	if !options.SelectAll {
		return options.Codes
	}

	codes := []string{}
	rows := tool.Query_DB(
		db,
		"select set_code from bbs_data where set_id = ? and set_name = 'title' order by set_code + 0 asc limit ?",
		options.Set_id,
		bbs_bulk_max_post,
	)
	defer rows.Close()
	for rows.Next() {
		code := ""
		if err := rows.Scan(&code); err != nil {
			continue
		}
		if Bbs_bulk_code_valid(code) {
			codes = append(codes, code)
		}
	}

	return codes
}

func Bbs_bulk_replace_title(title string, options Bbs_bulk_options) string {
	if options.From != "" || options.To != "" {
		if options.From == "" {
			return title
		}
		return strings.ReplaceAll(title, options.From, options.To)
	}

	return options.Prefix + title + options.Suffix
}

func Bbs_bulk_confirm_text(count int) string {
	return strconv.Itoa(count)
}
