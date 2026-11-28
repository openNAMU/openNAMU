package macro

import (
	"database/sql"
	"strings"

	backlink_parser "opennamu/route/tool/markup/backlink"
)

type markdown struct {
	db          *sql.DB
	data        map[string]string
	parameter   map[string]any
	render_data string
}

func Markdown_new(db *sql.DB, data map[string]string) *markdown {
	return &markdown{
		db:        db,
		data:      data,
		parameter: map[string]any{},
	}
}

func Markdown_is_external_link(data string) bool {
	data = strings.ToLower(strings.TrimSpace(data))
	return strings.HasPrefix(data, "http://") || strings.HasPrefix(data, "https://")
}

func Markdown_normalize_footnote_label(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(label), " "))
}

func Markdown_parse_footnote_reference(data string, start int) (string, int, bool) {
	if start < 0 || start+2 >= len(data) || data[start] != '[' || data[start+1] != '^' || Macromark_is_escaped(data, start) {
		return "", start, false
	}

	for index := start + 2; index < len(data); index++ {
		if data[index] == '\n' || data[index] == '\r' || data[index] == '[' {
			return "", start, false
		}
		if data[index] == ']' && !Macromark_is_escaped(data, index) {
			label := Markdown_normalize_footnote_label(data[start+2 : index])
			if label == "" {
				return "", start, false
			}
			return label, index + 1, true
		}
	}
	return "", start, false
}

func (class *markdown) Convert_to_macromark_source() string {
	return Markdown_ast_to_macromark_source(class.data["data"])
}

func Markdown_to_macromark_source(data string) string {
	return Markdown_new(nil, map[string]string{"data": data}).Convert_to_macromark_source()
}

func (class *markdown) Render_last() {
	macro_source := class.Convert_to_macromark_source()

	renderer := Macromark_new(class.db, map[string]string{
		"data":        macro_source,
		"doc_name":    class.data["doc_name"],
		"render_name": class.data["render_name"],
		"render_type": class.data["render_type"],
		"from":        class.data["from"],
		"include":     class.data["include"],
	}, "html", class.parameter)
	result := renderer.Main()
	class.render_data, _ = result["data"].(string)
}

func (class *markdown) Main() map[string]any {
	class.Render_last()

	backlink_list, link_count, _ := backlink_parser.Get_backlink(class.data["data"], "markdown")
	backlinks := [][]string{}
	for link, link_type_list := range backlink_list {
		for _, link_type := range link_type_list {
			backlinks = append(backlinks, []string{class.data["doc_name"], link, link_type, ""})
		}
	}

	return map[string]any{
		"data":       class.render_data,
		"js_data":    "",
		"backlink":   backlinks,
		"link_count": link_count,
	}
}

func Markdown(db *sql.DB, data map[string]string, parameters ...map[string]any) map[string]any {
	class := Markdown_new(db, data)
	if len(parameters) > 0 && parameters[0] != nil {
		class.parameter = parameters[0]
	}
	return class.Main()
}
