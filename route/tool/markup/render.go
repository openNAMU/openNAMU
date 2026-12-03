package markup

import (
	"database/sql"
	"strconv"
	"strings"
	"time"

	"opennamu/route/tool"
	backlink_parser "opennamu/route/tool/markup/backlink"
	"opennamu/route/tool/markup/macro"
	"opennamu/route/tool/markup/namumark"
	"opennamu/route/tool/markup/shared"
)

func List_markup() []string {
	return []string{
		"namumark",
		"namumark_beta",
		"macromark",
		"markdown",
		"raw",
		"plain",
	}
}

func Get_render(db *sql.DB, doc_name string, data string, render_type string, parameters ...map[string]any) map[string]string {
	parameter_data := map[string]any{}
	if len(parameters) > 0 && parameters[0] != nil {
		parameter_data = parameters[0]
	}
	return Get_render_with_requester(db, doc_name, data, render_type, parameter_data, "")
}

// Get_render_with_requester keeps the authorization identity separate from
// renderer parameters, which may include client-controlled values.
func Get_render_with_requester(db *sql.DB, doc_name string, data string, render_type string, parameter_data map[string]any, requester string) map[string]string {
	markup := tool.Get_document_markup(db, doc_name, "")
	if render_type == "normal" || render_type == "api_view" || render_type == "api_from" || render_type == "api_include" || render_type == "backlink" {
		markup = tool.Get_document_markup(db, doc_name, "document")
	}
	now_time := time.Now().UnixNano()
	render_name := strconv.Itoa(int(now_time))

	return Get_render_direct_with_requester(db, doc_name, data, markup, render_name, render_type, parameter_data, requester)
}

func Get_render_direct(db *sql.DB, doc_name string, data string, markup string, render_name string, render_type string, parameters ...map[string]any) map[string]string {
	parameter_data := map[string]any{}
	if len(parameters) > 0 && parameters[0] != nil {
		parameter_data = parameters[0]
	}
	return Get_render_direct_with_requester(db, doc_name, data, markup, render_name, render_type, parameter_data, "")
}

// Get_render_direct_with_requester passes a server-derived requester to markup
// features that must authorize document reads. The value is never read from
// parameter_data.
func Get_render_direct_with_requester(db *sql.DB, doc_name string, data string, markup string, render_name string, render_type string, parameter_data map[string]any, requester string) map[string]string {
	markup = tool.Normalize_document_markup(markup)
	if markup == "monimark" {
		// MoniMark documents are converted to NamuMark and rendered by the NamuMark
		// renderer, so both markups share one (tested) implementation.
		data = Monimark(data)
		markup = "namumark"
	}
	if parameter_data == nil {
		parameter_data = map[string]any{}
	}

	from := ""
	include := ""
	backlink_mode := false

	switch render_type {
	case "api_include":
		include = "1"
	case "api_from":
		from = "1"
	case "backlink":
		backlink_mode = true
	}

	if render_type == "api_view" || render_type == "api_from" || render_type == "api_include" || render_type == "backlink" {
		render_type = "view"
	} else if render_type == "api_thread" {
		render_type = "thread"
	}

	doc_data_set := map[string]string{
		"doc_name":    doc_name,
		"data":        data,
		"render_name": render_name,
		"render_type": render_type,
		"from":        from,
		"include":     include,
	}

	// Include context: the MacroMark-based renderers keep the recursion budget
	// and the requester in their parameters so nested renders share them.
	if _, ok := parameter_data[macro.Macromark_include_state_key]; !ok {
		state_parameter := map[string]any{}
		for key, value := range parameter_data {
			state_parameter[key] = value
		}
		state_parameter[macro.Macromark_include_state_key] = &macro.Macromark_include_state{
			Requester: requester,
			Depth:     0,
			Counts:    map[string]int{},
		}
		parameter_data = state_parameter
	}

	if !backlink_mode && (markup == "namumark" || markup == "namumark_beta") {
		ast_render_type := render_type
		if include == "1" {
			ast_render_type = "include"
		}
		source := namumark.Namumark_ast_translate(db, doc_name, data, ast_render_type, parameter_data, requester)
		rendered := macro.Macromark_new_escaped(db, map[string]string{
			"data":          source,
			"doc_name":      doc_name,
			"footnote_seed": data,
			"render_name":   render_name,
			"render_type":   render_type,
			"from":          from,
			"include":       include,
		}, "html", parameter_data).Main()
		rendered_data := rendered["data"].(string)
		// Block elements keep no break before a closing folding tag.
		rendered_data = strings.ReplaceAll(rendered_data, "</div><br></div></details>", "</div></div></details>")

		if render_type == "setting" {
			return map[string]string{"data": rendered_data, "js_data": rendered["js_data"].(string)}
		}
		return map[string]string{
			"data":    `<div class="opennamu_render_complete">` + shared.Auto_link_html(db, requester, doc_name, rendered_data) + `</div>`,
			"js_data": rendered["js_data"].(string),
		}
	}

	render_data := make(map[string]any)
	backlink_list := map[string][]string{}
	backlink_entries := []backlink_parser.Namumark_entry{}
	backlink_count := 0
	backlink_supported := false
	backlink_redirect := false

	if backlink_mode && (markup == "namumark" || markup == "namumark_beta") {
		backlink_entries, backlink_count, backlink_redirect = backlink_parser.Collect_namumark(db, doc_name, data)
		backlink_supported = true
		render_data["data"] = ""
		render_data["js_data"] = ""
	} else if backlink_mode {
		backlink_list, backlink_count, backlink_supported = backlink_parser.Get_backlink(data, markup)
		render_data["data"] = ""
		render_data["js_data"] = ""
	} else {
		switch markup {
		case "markdown":
			render_data = macro.Markdown(db, doc_data_set, parameter_data)
		case "plain", "raw":
			render_data["data"] = strings.ReplaceAll(tool.HTML_escape(data), "\n", "<br>")
			render_data["js_data"] = ""
		case "macromark":
			render_data_class := macro.Macromark_new(db, doc_data_set, "html", parameter_data)
			render_data = render_data_class.Main()
		default:
			render_data["data"] = strings.ReplaceAll(tool.HTML_escape(data), "\n", "<br>")
			render_data["js_data"] = ""
		}
	}

	if backlink_mode && backlink_supported {
		if err := tool.DB_transaction(db, func(tx *sql.Tx) error {
			if _, err := tx.Exec(tool.DB_change("delete from back where link = ? and type != 'cat_manual'"), doc_name); err != nil {
				return err
			}
			if _, err := tx.Exec(tool.DB_change("delete from back where title = ? and type = 'no'"), doc_name); err != nil {
				return err
			}
			if _, err := tx.Exec(tool.DB_change("delete from data_set where doc_name = ? and set_name = 'link_count'"), doc_name); err != nil {
				return err
			}
			if markup == "namumark" || markup == "namumark_beta" {
				if _, err := tx.Exec(tool.DB_change("delete from data_set where doc_name = ? and set_name = 'doc_type'"), doc_name); err != nil {
					return err
				}
				for _, entry := range backlink_entries {
					if _, err := tx.Exec(
						tool.DB_change("insert into back (link, title, type, data) values (?, ?, ?, ?)"),
						doc_name, entry.Target, entry.Type, entry.Data,
					); err != nil {
						return err
					}
				}
			} else {
				for link, link_type_list := range backlink_list {
					for _, link_type := range link_type_list {
						if _, err := tx.Exec(tool.DB_change("insert into back (link, title, type, data) values (?, ?, ?, '')"), doc_name, link, link_type); err != nil {
							return err
						}
					}
				}
			}
			if _, err := tx.Exec(
				tool.DB_change("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', 'link_count', ?)"),
				doc_name, backlink_count,
			); err != nil {
				return err
			}
			if markup == "namumark" || markup == "namumark_beta" {
				doc_type := ""
				switch {
				case strings.HasPrefix(doc_name, "user:"):
					doc_type = "user"
				case strings.HasPrefix(doc_name, "file:"):
					doc_type = "file"
				case strings.HasPrefix(doc_name, "category:"):
					doc_type = "category"
				case backlink_redirect:
					doc_type = "redirect"
				}
				if _, err := tx.Exec(
					tool.DB_change("insert into data_set (doc_name, doc_rev, set_name, set_data) values (?, '', 'doc_type', ?)"),
					doc_name, doc_type,
				); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			panic(err)
		}
	}

	if render_type == "setting" {
		return map[string]string{
			"data":    render_data["data"].(string),
			"js_data": render_data["js_data"].(string),
		}
	}

	rendered_html := render_data["data"].(string)
	// Included fragments are linked by the enclosing page pass, so one page
	// keeps one link budget and one link per target.
	if !backlink_mode && render_type != "include" {
		rendered_html = shared.Auto_link_html(db, requester, doc_name, rendered_html)
	}

	return map[string]string{
		"data":    "<div id=\"opennamu_render_complete\" class=\"opennamu_render_complete\">" + rendered_html + "</div>",
		"js_data": render_data["js_data"].(string),
	}
}

// Render_namumark_backlink persists NamuMark backlinks through the generic
// backlink path. Collection rules live in the backlink package so the renderer
// and the collector stay independent.
func Render_namumark_backlink(db *sql.DB, doc_name string, data string) map[string]string {
	return Get_render_direct(db, doc_name, data, "namumark", "", "backlink")
}

// Init: the MacroMark engine asks this package to render included documents, so
// the macro package never imports the dispatcher.
func init() {
	macro.Macromark_include_resolver = resolve_macromark_include
	namumark.Namumark_include_render_hook = render_include_other_markup
}

// resolve_macromark_include renders [include(...)] for the MacroMark and
// Markdown documents: it normalizes the target, enforces the include budget,
// checks read permission, and renders the child document as a fragment.
func resolve_macromark_include(db *sql.DB, doc_name string, requester string, target string, parameters map[string]any, depth int, counts map[string]int) (string, bool) {
	if db == nil || target == "" {
		return "", false
	}
	if depth >= 8 {
		return "", true
	}
	if counts == nil {
		counts = map[string]int{}
	}
	include_name := shared.Namumark_normalize_target(doc_name, target)
	if strings.EqualFold(include_name, doc_name) {
		if _, exists := shared.Find_namumark_document_db(db, include_name); exists {
			return "", true
		}
		return shared.Macromark_simple_link_html("/w/"+shared.Namumark_url_parser(include_name), "("+target+")", "opennamu_not_exist_link"), true
	}
	if counts[strings.ToLower(include_name)] >= 5 {
		return "", true
	}
	counts[strings.ToLower(include_name)]++

	actual, exists := shared.Find_namumark_document_db(db, include_name)
	if !exists {
		return shared.Macromark_simple_link_html("/w/"+shared.Namumark_url_parser(include_name), "("+target+")", "opennamu_not_exist_link"), true
	}
	if requester == "" || requester == tool.Invalid_remote_address || !tool.Check_acl(db, actual, "", "render", requester) {
		return "", true
	}
	include_data := ""
	tool.QueryRow_DB(db, "select data from data where title = ?", []any{&include_data}, actual)

	child_parameter := map[string]any{}
	for key, value := range parameters {
		child_parameter[key] = value
	}
	child_parameter[macro.Macromark_include_state_key] = &macro.Macromark_include_state{
		Requester: requester,
		Depth:     depth + 1,
		Counts:    counts,
	}
	child_markup := tool.Normalize_document_markup(tool.Get_document_markup(db, actual, "document"))
	if child_markup != "namumark" && child_markup != "namumark_beta" {
		// Only the NamuMark renderer expands @parameter@ itself; other markups
		// receive the substituted text here.
		include_data = shared.Namumark_render_parameter_data(include_data, child_parameter)
	}
	rendered := Get_render_direct_with_requester(db, actual, include_data, child_markup, "", "include", child_parameter, requester)
	rendered_data := rendered["data"]
	if rendered_data == "" {
		return "", true
	}
	return rendered_data, true
}

// render_include_other_markup renders an included document that uses another
// markup (MacroMark, Markdown, ...). The NamuMark renderer calls it through a
// hook to avoid importing the dispatcher.
func render_include_other_markup(db *sql.DB, doc_name string, requester string, actual string, parameter map[string]any, depth int, counts map[string]int) (string, bool) {
	if db == nil || depth >= 8 {
		return "", false
	}
	if counts == nil {
		counts = map[string]int{}
	}
	if counts[strings.ToLower(actual)] >= 5 {
		return "", true
	}
	counts[strings.ToLower(actual)]++
	include_data := ""
	tool.QueryRow_DB(db, "select data from data where title = ?", []any{&include_data}, actual)

	child_parameter := map[string]any{}
	for key, value := range parameter {
		child_parameter[key] = value
	}
	child_parameter[macro.Macromark_include_state_key] = &macro.Macromark_include_state{
		Requester: requester,
		Depth:     depth,
		Counts:    counts,
	}
	child_markup := tool.Normalize_document_markup(tool.Get_document_markup(db, actual, "document"))
	include_data = shared.Namumark_render_parameter_data(include_data, child_parameter)
	rendered := Get_render_direct_with_requester(db, actual, include_data, child_markup, "", "include", child_parameter, requester)
	return rendered["data"], true
}
