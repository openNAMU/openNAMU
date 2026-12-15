package macro

import "strings"

type macromark_ast_node struct {
	macro bool

	text  string
	name  string
	raw   string
	data  string
	start int
	end   int

	children []*macromark_ast_node
}

func Macromark_parse_ast(source string) []*macromark_ast_node {
	nodes := []*macromark_ast_node{}
	index := 0
	text_start := 0
	for index < len(source) {
		if source[index] != '[' {
			index++
			continue
		}
		call := Macromark_parse_call_at(source, index)
		if call == nil {
			index++
			continue
		}
		if call.start > text_start {
			nodes = append(nodes, &macromark_ast_node{text: source[text_start:call.start]})
		}
		node := &macromark_ast_node{
			macro: true,
			name:  call.name,
			raw:   call.raw,
			data:  call.data,
			start: call.start,
			end:   call.end,
		}

		for _, child := range Macromark_parse_ast(call.data) {
			if child.macro {
				node.children = append(node.children, child)
			}
		}
		nodes = append(nodes, node)
		index = call.end
		text_start = index
	}
	if text_start < len(source) {
		nodes = append(nodes, &macromark_ast_node{text: source[text_start:]})
	}
	return nodes
}

func (class *macromark) Render_text() {
	nodes := Macromark_parse_ast(class.render_data)
	outputs := make([]string, len(nodes))
	for index := len(nodes) - 1; index >= 0; index-- {
		outputs[index] = class.Render_macromark_node(nodes[index])
	}
	class.render_data = strings.Join(outputs, "")
	class.Render_footnote_references()
	class.Resolve_pending_headings()
}

func (class *macromark) Render_macromark_node(node *macromark_ast_node) string {
	if !node.macro {
		return node.text
	}

	data := node.data
	for index := len(node.children) - 1; index >= 0; index-- {
		child := node.children[index]
		data = data[:child.start] + class.Render_macromark_node(child) + data[child.end:]
	}

	reg, ok := macro_transform_map[class.result_markup]
	if !ok || reg.function == nil {
		return data
	}
	fn, ok := reg.function[node.name]
	if !ok || fn == nil {

		if ok {
			return ""
		}
		return "\\" + node.raw
	}

	class.render_data = node.raw
	fn(class, node.name, data, node.raw)
	return class.render_data
}
