package macro

import "strings"

// macromark_ast_node is one segment of MacroMark source: either literal text or
// a macro call together with the calls nested inside its arguments. The tree is
// built once per render so the renderer never has to rescan the document.
type macromark_ast_node struct {
	macro bool

	// text holds literal segments; name/raw/data hold macro calls.
	text  string
	name  string
	raw   string
	data  string
	start int
	end   int

	children []*macromark_ast_node
}

// Macromark_parse_ast splits MacroMark source into a tree of text and macro
// nodes. Every complete call becomes a node and the calls inside its arguments
// become its children, so rendering can resolve children before parents.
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
		// Nested calls keep their offsets inside this call's arguments so the
		// renderer can splice results without rescanning the document. Literal
		// text stays in data untouched.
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

// Render_text renders the parsed MacroMark source. Nested calls are resolved
// first and siblings run from last to first, which keeps the handler order of
// the previous innermost-first scan.
func (class *macromark) Render_text() {
	nodes := Macromark_parse_ast(class.render_data)
	outputs := make([]string, len(nodes))
	for index := len(nodes) - 1; index >= 0; index-- {
		outputs[index] = class.render_macromark_node(nodes[index])
	}
	class.render_data = strings.Join(outputs, "")
	class.Render_footnote_references()
	class.Resolve_pending_headings()
}

// render_macromark_node renders one node. A macro node first resolves its
// nested calls into its arguments and then hands the result to the registered
// handler, which replaces the node's own call.
func (class *macromark) render_macromark_node(node *macromark_ast_node) string {
	if !node.macro {
		return node.text
	}

	data := node.data
	for index := len(node.children) - 1; index >= 0; index-- {
		child := node.children[index]
		data = data[:child.start] + class.render_macromark_node(child) + data[child.end:]
	}

	reg, ok := macro_transform_map[class.result_markup]
	if !ok || reg.function == nil {
		return data
	}
	fn, ok := reg.function[node.name]
	if !ok || fn == nil {
		// Unknown macros stay literal, like the NamuMark renderer keeps text it
		// does not recognise. A registered name without a handler is an internal
		// placeholder and renders nothing.
		if ok {
			return ""
		}
		return "\\" + node.raw
	}

	class.render_data = node.raw
	fn(class, node.name, data, node.raw)
	return class.render_data
}
