package macro

import (
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	goldmark_ast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extension_ast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const markdown_footnote_metadata_key = "openNamuMarkdownFootnotes"

var markdown_ast_parser = goldmark.New(
	goldmark.WithExtensions(
		extension.Table,
		extension.Strikethrough,
		extension.Footnote,
		extension.DefinitionList,
		extension.Linkify,
		markdown_macro_extension{},
	),
)

type markdown_macro_extension struct{}

func (markdown_macro_extension) Extend(markdown_parser goldmark.Markdown) {
	markdown_parser.Parser().AddOptions(
		parser.WithBlockParsers(util.Prioritized(markdown_display_math_block_parser{}, 500)),
		parser.WithInlineParsers(
			util.Prioritized(markdown_inline_extension_parser{}, 499),
			util.Prioritized(markdown_task_checkbox_inline_parser{}, 103),
			util.Prioritized(markdown_macro_inline_parser{}, 102),
		),
		parser.WithASTTransformers(util.Prioritized(markdown_footnote_metadata_transformer{}, 1)),
	)
}

type markdown_display_math_block_parser struct{}

func (markdown_display_math_block_parser) Trigger() []byte {
	return []byte{'$'}
}

func (markdown_display_math_block_parser) Open(_ goldmark_ast.Node, reader text.Reader, context parser.Context) (goldmark_ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	block_offset := context.BlockOffset()
	if block_offset < 0 || block_offset >= len(line) || line[block_offset] != '$' {
		return nil, parser.NoChildren
	}

	trimmed_line := strings.TrimSpace(string(line))
	if trimmed_line == "$$" {
		node := &markdown_display_math_node{}
		line_content_length := len(line)
		if strings.HasSuffix(string(line), "\n") {
			line_content_length--
		}
		reader.Advance(line_content_length)
		return node, parser.NoChildren
	}
	if !strings.HasPrefix(trimmed_line, "$$") || !strings.HasSuffix(trimmed_line, "$$") || len(trimmed_line) <= 4 {
		return nil, parser.NoChildren
	}
	expression := strings.TrimSpace(trimmed_line[2 : len(trimmed_line)-2])
	if expression == "" {
		return nil, parser.NoChildren
	}
	node := &markdown_display_math_node{closed: true}
	node.expression.WriteString(expression)
	line_content_length := len(line)
	if strings.HasSuffix(string(line), "\n") {
		line_content_length--
	}
	reader.Advance(line_content_length)
	return node, parser.NoChildren
}

func (markdown_display_math_block_parser) Continue(node goldmark_ast.Node, reader text.Reader, _ parser.Context) parser.State {
	line, _ := reader.PeekLine()
	current_node := node.(*markdown_display_math_node)
	if strings.TrimSpace(string(line)) == "$$" {
		current_node.closed = true
		line_content_length := len(line)
		if strings.HasSuffix(string(line), "\n") {
			line_content_length--
		}
		reader.Advance(line_content_length)
		return parser.Close
	}

	line_text := strings.TrimSuffix(strings.TrimSuffix(string(line), "\n"), "\r")
	current_node.expression.WriteString(line_text)
	current_node.expression.WriteByte('\n')
	line_content_length := len(line)
	if strings.HasSuffix(string(line), "\n") {
		line_content_length--
	}
	reader.Advance(line_content_length)
	return parser.Continue | parser.NoChildren
}

func (markdown_display_math_block_parser) Close(goldmark_ast.Node, text.Reader, parser.Context) {}

func (markdown_display_math_block_parser) CanInterruptParagraph() bool {
	return true
}

func (markdown_display_math_block_parser) CanAcceptIndentedLine() bool {
	return false
}

type markdown_display_math_node struct {
	goldmark_ast.BaseBlock
	expression strings.Builder
	closed     bool
}

var markdown_display_math_node_kind = goldmark_ast.NewNodeKind("OpenNamuMarkdownDisplayMath")

func (*markdown_display_math_node) Kind() goldmark_ast.NodeKind {
	return markdown_display_math_node_kind
}

func (*markdown_display_math_node) IsRaw() bool {
	return true
}

func (node *markdown_display_math_node) Dump(source []byte, level int) {
	goldmark_ast.DumpHelper(node, source, level, map[string]string{"Math": node.expression.String(), "Closed": strconv.FormatBool(node.closed)}, nil)
}

type markdown_inline_extension_parser struct{}

type markdown_inline_delimiter_processor struct {
	character      byte
	macro_name     string
	minimum_length int
}

var markdown_superscript_delimiter_processor = &markdown_inline_delimiter_processor{
	character:      '^',
	macro_name:     "sup",
	minimum_length: 1,
}

var markdown_subscript_delimiter_processor = &markdown_inline_delimiter_processor{
	character:      '~',
	macro_name:     "sub",
	minimum_length: 1,
}

var markdown_highlight_delimiter_processor = &markdown_inline_delimiter_processor{
	character:      '=',
	macro_name:     "mark",
	minimum_length: 2,
}

func (processor *markdown_inline_delimiter_processor) IsDelimiter(character byte) bool {
	return character == processor.character
}

func (processor *markdown_inline_delimiter_processor) CanOpenCloser(opener, closer *parser.Delimiter) bool {
	return opener.Processor == processor && closer.Processor == processor
}

func (processor *markdown_inline_delimiter_processor) OnMatch(_ int) goldmark_ast.Node {
	return &markdown_delimited_node{macro_name: processor.macro_name}
}

func (markdown_inline_extension_parser) Trigger() []byte {
	return []byte{'$', '^', '~', '='}
}

func (markdown_inline_extension_parser) Parse(_ goldmark_ast.Node, reader text.Reader, context parser.Context) goldmark_ast.Node {
	line, segment := reader.PeekLine()
	if len(line) == 0 {
		return nil
	}
	_, position := reader.Position()
	if Macromark_is_escaped_source(reader.Source(), position.Start) {
		return nil
	}

	if line[0] == '$' {
		if len(line) < 3 || line[1] == '$' {
			return nil
		}
		for closing_index := 1; closing_index < len(line); closing_index++ {
			if line[closing_index] != '$' || Macromark_is_escaped_source(line, closing_index) {
				continue
			}
			if (closing_index > 1 && line[closing_index-1] == '$') || (closing_index+1 < len(line) && line[closing_index+1] == '$') {
				continue
			}
			expression := string(line[1:closing_index])
			if strings.TrimSpace(expression) != expression || expression == "" {
				continue
			}
			reader.Advance(closing_index + 1)
			return &markdown_math_node{expression: expression}
		}
		return nil
	}

	var delimiter_processor *markdown_inline_delimiter_processor
	minimum_length := 1
	switch line[0] {
	case '^':
		delimiter_processor = markdown_superscript_delimiter_processor
	case '~':
		if len(line) > 1 && line[1] == '~' {
			return nil
		}
		delimiter_processor = markdown_subscript_delimiter_processor
	case '=':
		if len(line) < 2 || line[1] != '=' {
			return nil
		}
		delimiter_processor = markdown_highlight_delimiter_processor
		minimum_length = delimiter_processor.minimum_length
	default:
		return nil
	}

	delimiter := parser.ScanDelimiter(line, reader.PrecendingCharacter(), minimum_length, delimiter_processor)
	if delimiter == nil {
		return nil
	}
	delimiter.Segment = segment.WithStop(segment.Start + delimiter.OriginalLength)
	reader.Advance(delimiter.OriginalLength)
	context.PushDelimiter(delimiter)
	return delimiter
}

type markdown_task_checkbox_inline_parser struct{}

func (markdown_task_checkbox_inline_parser) Trigger() []byte {
	return []byte{'['}
}

func (markdown_task_checkbox_inline_parser) Parse(parent goldmark_ast.Node, reader text.Reader, _ parser.Context) goldmark_ast.Node {
	_, position := reader.Position()
	if Macromark_is_escaped_source(reader.Source(), position.Start) {
		return nil
	}
	container := parent.Parent()
	if container == nil || container.FirstChild() != parent || parent.HasChildren() {
		return nil
	}
	if _, ok := container.(*goldmark_ast.ListItem); !ok {
		return nil
	}
	line, _ := reader.PeekLine()
	if len(line) < 3 || line[0] != '[' || line[2] != ']' {
		return nil
	}
	checked := line[1] == 'x' || line[1] == 'X'
	if line[1] != ' ' && !checked {
		return nil
	}
	if len(line) > 3 && line[3] != ' ' && line[3] != '\t' && line[3] != '\n' && line[3] != '\r' {
		return nil
	}
	marker_length := 3
	for marker_length < len(line) && (line[marker_length] == ' ' || line[marker_length] == '\t') {
		marker_length++
	}
	reader.Advance(marker_length)
	return extension_ast.NewTaskCheckBox(checked)
}

type markdown_delimited_node struct {
	goldmark_ast.BaseInline
	macro_name string
}

var markdown_delimited_node_kind = goldmark_ast.NewNodeKind("OpenNamuMarkdownDelimited")

func (*markdown_delimited_node) Inline() {}

func (node *markdown_delimited_node) Kind() goldmark_ast.NodeKind {
	return markdown_delimited_node_kind
}

func (node *markdown_delimited_node) Dump(source []byte, level int) {
	goldmark_ast.DumpHelper(node, source, level, map[string]string{"MacroMark": node.macro_name}, nil)
}

type markdown_math_node struct {
	goldmark_ast.BaseInline
	expression string
}

var markdown_math_node_kind = goldmark_ast.NewNodeKind("OpenNamuMarkdownMath")

func (*markdown_math_node) Inline() {}

func (node *markdown_math_node) Kind() goldmark_ast.NodeKind {
	return markdown_math_node_kind
}

func (node *markdown_math_node) Text([]byte) []byte {
	return []byte(node.expression)
}

func (node *markdown_math_node) Dump(source []byte, level int) {
	goldmark_ast.DumpHelper(node, source, level, map[string]string{"Math": node.expression}, nil)
}

type markdown_macro_inline_parser struct{}

func (markdown_macro_inline_parser) Trigger() []byte {
	return []byte{'['}
}

func (markdown_macro_inline_parser) Parse(parent goldmark_ast.Node, reader text.Reader, _ parser.Context) goldmark_ast.Node {
	line, _ := reader.PeekLine()
	if len(line) == 0 {
		return nil
	}
	_, position := reader.Position()
	if Macromark_is_escaped_source(reader.Source(), position.Start) {
		return nil
	}
	call_source := line
	if parent.Type() == goldmark_ast.TypeBlock {
		line_index, _ := reader.Position()
		if line_index >= 0 && parent.Lines().Len() > line_index+1 {
			call_source = append([]byte(nil), line...)
			for segment_index := line_index + 1; segment_index < parent.Lines().Len(); segment_index++ {
				segment := parent.Lines().At(segment_index)
				call_source = append(call_source, segment.Value(reader.Source())...)
			}
		}
	}
	call := Macromark_parse_call_at_source(call_source, 0)
	if call == nil {
		return nil
	}
	reader.Advance(call.end)
	return &markdown_macro_node{source: call.raw}
}

type markdown_macro_node struct {
	goldmark_ast.BaseInline
	source string
}

var markdown_macro_node_kind = goldmark_ast.NewNodeKind("OpenNamuMacroMark")

func (*markdown_macro_node) Inline() {}

func (node *markdown_macro_node) Kind() goldmark_ast.NodeKind {
	return markdown_macro_node_kind
}

func (node *markdown_macro_node) Text([]byte) []byte {
	return []byte(node.source)
}

func (node *markdown_macro_node) Dump(source []byte, level int) {
	goldmark_ast.DumpHelper(node, source, level, map[string]string{"MacroMark": node.source}, nil)
}

type markdown_footnote_metadata_transformer struct{}

func (markdown_footnote_metadata_transformer) Transform(document *goldmark_ast.Document, _ text.Reader, _ parser.Context) {
	footnotes := []*extension_ast.Footnote{}
	_ = goldmark_ast.Walk(document, func(node goldmark_ast.Node, entering bool) (goldmark_ast.WalkStatus, error) {
		if entering {
			if footnote, ok := node.(*extension_ast.Footnote); ok {
				footnotes = append(footnotes, footnote)
			}
		}
		return goldmark_ast.WalkContinue, nil
	})
	document.AddMeta(markdown_footnote_metadata_key, footnotes)
}

type markdown_ast_converter struct {
	source                    []byte
	footnote_definitions      map[string]*extension_ast.Footnote
	footnote_index_labels     map[int]string
	footnote_body_cache       map[string]string
	footnote_body_in_progress map[string]bool
}

func Markdown_strip_front_matter(source string) string {
	if source == "" {
		return source
	}

	lines := strings.SplitAfter(source, "\n")
	first_line := strings.TrimSuffix(strings.TrimSuffix(lines[0], "\n"), "\r")
	if strings.TrimPrefix(strings.TrimSpace(first_line), "\ufeff") != "---" {
		return source
	}

	closing_line_index := -1
	metadata_found := false
	for line_index := 1; line_index < len(lines); line_index++ {
		line := strings.TrimSuffix(strings.TrimSuffix(lines[line_index], "\n"), "\r")
		trimmed_line := strings.TrimSpace(line)
		if trimmed_line == "---" || trimmed_line == "..." {
			closing_line_index = line_index
			break
		}

		if strings.HasPrefix(trimmed_line, "- ") {
			metadata_found = true
			continue
		}
		colon_index := strings.IndexByte(trimmed_line, ':')
		if colon_index <= 0 {
			continue
		}
		key := strings.TrimSpace(trimmed_line[:colon_index])
		if key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") == "" {
			metadata_found = true
		}
	}

	if closing_line_index < 0 || !metadata_found {
		return source
	}
	return strings.Join(lines[closing_line_index+1:], "")
}

func Markdown_strip_html_comments(source string) string {
	var result strings.Builder
	remaining := source
	for {
		comment_start := strings.Index(remaining, "<!--")
		if comment_start < 0 {
			result.WriteString(remaining)
			return result.String()
		}
		comment_end_offset := strings.Index(remaining[comment_start+4:], "-->")
		if comment_end_offset < 0 {
			result.WriteString(remaining)
			return result.String()
		}
		comment_end := comment_start + 4 + comment_end_offset + 3
		result.WriteString(remaining[:comment_start])
		remaining = remaining[comment_end:]
	}
}

func Markdown_ast_to_macromark_source(source string) string {
	source = Markdown_strip_front_matter(source)
	source_bytes := []byte(source)
	document := markdown_ast_parser.Parser().Parse(text.NewReader(source_bytes)).(*goldmark_ast.Document)
	converter := &markdown_ast_converter{
		source:                    source_bytes,
		footnote_definitions:      map[string]*extension_ast.Footnote{},
		footnote_index_labels:     map[int]string{},
		footnote_body_cache:       map[string]string{},
		footnote_body_in_progress: map[string]bool{},
	}
	if footnotes, ok := document.Meta()[markdown_footnote_metadata_key].([]*extension_ast.Footnote); ok {
		for _, footnote := range footnotes {
			label := Markdown_normalize_footnote_label(string(footnote.Ref))
			if label == "" {
				continue
			}
			if _, exists := converter.footnote_definitions[label]; !exists {
				converter.footnote_definitions[label] = footnote
			}
			if footnote.Index >= 0 {
				converter.footnote_index_labels[footnote.Index] = label
			}
		}
	}
	return strings.Trim(converter.serialize_block_children(document, "\n"), "\n ")
}

func (converter *markdown_ast_converter) serialize_block_children(parent goldmark_ast.Node, separator string) string {
	blocks := []string{}
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		block := converter.serialize_node(child)
		if block != "" {
			blocks = append(blocks, block)
		}
	}
	return strings.Join(blocks, separator)
}

func (converter *markdown_ast_converter) serialize_inline_children(parent goldmark_ast.Node) string {
	var result strings.Builder
	for child := parent.FirstChild(); child != nil; {
		if text_node, ok := child.(*goldmark_ast.Text); ok {
			text_run, last_text_node := converter.serialize_text_run(text_node)
			result.WriteString(text_run)
			child = last_text_node.NextSibling()
			continue
		}
		result.WriteString(converter.serialize_node(child))
		child = child.NextSibling()
	}
	return result.String()
}

func (converter *markdown_ast_converter) serialize_text_run(first_text_node *goldmark_ast.Text) (string, *goldmark_ast.Text) {
	var raw_text strings.Builder
	last_text_node := first_text_node
	for {
		raw_text.Write(first_text_node.Segment.Value(converter.source))
		if first_text_node.HardLineBreak() || first_text_node.SoftLineBreak() {
			break
		}
		next_text_node, ok := first_text_node.NextSibling().(*goldmark_ast.Text)
		if !ok || next_text_node.IsRaw() != first_text_node.IsRaw() {
			break
		}
		first_text_node = next_text_node
		last_text_node = next_text_node
	}
	text_value := raw_text.String()
	result := converter.serialize_text_with_footnotes(text_value, !last_text_node.IsRaw())
	if last_text_node.HardLineBreak() {
		result += "[br()]"
	} else if last_text_node.SoftLineBreak() {
		result += " "
	}
	return result, last_text_node
}

func (converter *markdown_ast_converter) serialize_node(node goldmark_ast.Node) string {
	switch current := node.(type) {
	case *markdown_macro_node:
		return current.source
	case *markdown_delimited_node:
		return "[" + current.macro_name + "(" + converter.serialize_inline_children(current) + ")]"
	case *markdown_math_node:
		return "[math(" + Macromark_escape_argument(current.expression) + ")]"
	case *markdown_display_math_node:
		if !current.closed {
			return Macromark_escape_argument("$$\n" + current.expression.String())
		}
		expression := strings.TrimSpace(current.expression.String())
		if expression == "" {
			return ""
		}
		return "[math(" + Macromark_escape_argument(expression) + ",display=true)]"
	case *goldmark_ast.Document:
		return converter.serialize_block_children(current, "\n")
	case *goldmark_ast.Paragraph:
		body := converter.serialize_inline_children(current)
		if body == "" {
			return ""
		}
		if item, ok := current.Parent().(*goldmark_ast.ListItem); ok {
			if list, ok := item.Parent().(*goldmark_ast.List); ok && list.IsTight {
				return body
			}
		}
		return "[p(" + body + ")]"
	case *goldmark_ast.Heading:
		return "[h" + strconv.Itoa(current.Level) + "(" + converter.serialize_inline_children(current) + ")]"
	case *goldmark_ast.ThematicBreak:
		return "[hr()]"
	case *goldmark_ast.Blockquote:
		return converter.Serialize_blockquote(current)
	case *goldmark_ast.List:
		return converter.serialize_list(current)
	case *extension_ast.DefinitionList:
		return "[dl(" + converter.serialize_block_children(current, "") + ")]"
	case *extension_ast.DefinitionTerm:
		return "[dt(" + converter.Serialize_definition_term(current) + ")]"
	case *extension_ast.DefinitionDescription:
		return "[dd(" + converter.serialize_block_children(current, "") + ")]"
	case *goldmark_ast.ListItem:
		return "[li(" + converter.serialize_block_children(current, "") + ")]"
	case *goldmark_ast.FencedCodeBlock:
		return converter.serialize_code_block(current, string(current.Language(converter.source)))
	case *goldmark_ast.CodeBlock:
		return converter.serialize_code_block(current, "")
	case *goldmark_ast.HTMLBlock:
		return converter.serialize_html_block(current)
	case *goldmark_ast.TextBlock:
		return converter.serialize_inline_children(current)
	case *goldmark_ast.Text:
		return converter.serialize_text_node(current)
	case *goldmark_ast.String:
		return Macromark_escape_argument(string(current.Value))
	case *goldmark_ast.Emphasis:
		if current.Level == 1 && current.ChildCount() == 1 {
			if strong, ok := current.FirstChild().(*goldmark_ast.Emphasis); ok && strong.Level == 2 {
				return "[b([i(" + converter.serialize_inline_children(strong) + ")])]"
			}
		}
		body := converter.serialize_inline_children(current)
		switch current.Level {
		case 2:
			return "[b(" + body + ")]"
		default:
			return "[i(" + body + ")]"
		}
	case *goldmark_ast.CodeSpan:
		return "[code(" + Macromark_escape_argument(converter.code_span_text(current)) + ")]"
	case *goldmark_ast.Link:
		return converter.serialize_link(current)
	case *goldmark_ast.Image:
		return converter.serialize_image(current)
	case *goldmark_ast.AutoLink:
		return converter.serialize_autolink(current)
	case *goldmark_ast.RawHTML:
		return converter.serialize_raw_html(current)
	case *extension_ast.Strikethrough:
		return "[s(" + converter.serialize_inline_children(current) + ")]"
	case *extension_ast.TaskCheckBox:
		return "[checkbox(" + strconv.FormatBool(current.IsChecked) + ")]"
	case *extension_ast.Table:
		return converter.serialize_table(current)
	case *extension_ast.TableHeader:
		return converter.serialize_table_row(current, "th")
	case *extension_ast.TableRow:
		return converter.serialize_table_row(current, "td")
	case *extension_ast.TableCell:
		return converter.serialize_inline_children(current)
	case *extension_ast.FootnoteLink:
		return converter.serialize_footnote_reference(current.Index)
	case *extension_ast.FootnoteBacklink, *extension_ast.Footnote, *extension_ast.FootnoteList:
		return ""
	default:
		if node.Type() == goldmark_ast.TypeInline {
			return converter.serialize_inline_children(node)
		}
		return converter.serialize_block_children(node, "\n")
	}
}

func (converter *markdown_ast_converter) serialize_list(list *goldmark_ast.List) string {
	list_name := "ul"
	if list.IsOrdered() {
		list_name = "ol"
	}
	body := ""
	for child := list.FirstChild(); child != nil; child = child.NextSibling() {
		body += converter.serialize_node(child)
	}
	if list_name == "ol" && list.Start != 1 {
		return "[ol(" + body + ",start=" + strconv.Itoa(list.Start) + ")]"
	}
	return "[" + list_name + "(" + body + ")]"
}

func (converter *markdown_ast_converter) Serialize_blockquote(blockquote *goldmark_ast.Blockquote) string {
	children := []string{}
	for child := blockquote.FirstChild(); child != nil; child = child.NextSibling() {
		if child == blockquote.FirstChild() {
			if paragraph, ok := child.(*goldmark_ast.Paragraph); ok {
				if alert_body, is_alert := converter.Serialize_github_alert_paragraph(paragraph); is_alert {
					children = append(children, "[p("+alert_body+")]")
					continue
				}
			}
		}
		children = append(children, converter.serialize_node(child))
	}
	return "[q(" + strings.Join(children, "\n") + ")]"
}

func (converter *markdown_ast_converter) Serialize_github_alert_paragraph(paragraph *goldmark_ast.Paragraph) (string, bool) {
	if paragraph.Lines().Len() == 0 {
		return "", false
	}
	first_line_segment := paragraph.Lines().At(0)
	first_line := string(first_line_segment.Value(converter.source))
	first_line = strings.TrimLeft(strings.TrimRight(first_line, "\r\n"), " \t")
	if !strings.HasPrefix(first_line, "[!") {
		return "", false
	}
	marker_end := strings.IndexByte(first_line, ']')
	if marker_end < 3 || (marker_end+1 < len(first_line) && first_line[marker_end+1] != ' ' && first_line[marker_end+1] != '\t') {
		return "", false
	}
	alert_name := strings.ToUpper(first_line[2:marker_end])
	switch alert_name {
	case "NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION":
	default:
		return "", false
	}

	paragraph_body := converter.serialize_inline_children(paragraph)
	marker_source := Macromark_escape_argument(first_line[:marker_end+1])
	if !strings.HasPrefix(paragraph_body, marker_source) {
		return "", false
	}
	paragraph_body = strings.TrimLeft(paragraph_body[len(marker_source):], " \t")
	alert_label := "[b(" + alert_name + ":)]"
	if paragraph_body != "" {
		alert_label += " " + paragraph_body
	}
	return alert_label, true
}

func (converter *markdown_ast_converter) Serialize_definition_term(term *extension_ast.DefinitionTerm) string {
	term_lines := []string{}
	for line_index := 0; line_index < term.Lines().Len(); line_index++ {
		segment := term.Lines().At(line_index)
		term_lines = append(term_lines, string(Markdown_ast_decode_text(string(segment.Value(converter.source)), true)))
	}
	return Macromark_escape_argument(strings.Join(term_lines, " "))
}

func (converter *markdown_ast_converter) serialize_code_block(node goldmark_ast.Node, language string) string {
	var code strings.Builder
	for segment_index := 0; segment_index < node.Lines().Len(); segment_index++ {
		segment := node.Lines().At(segment_index)
		code.Write(segment.Value(converter.source))
	}
	code_text := code.String()
	if code_text != "" && !strings.HasSuffix(code_text, "\n") {
		code_text += "\n"
	}
	macro_data := Macromark_escape_argument(code_text)
	if language == "" {
		// A fence without a language must not fall back to the #!syntax default.
		language = "text"
	}
	macro_data += ",lang=" + Macromark_escape_argument(language)
	macro_data += ",block=true"
	return "[code(" + macro_data + ")]"
}

func (converter *markdown_ast_converter) serialize_html_block(node *goldmark_ast.HTMLBlock) string {
	var html_source strings.Builder
	for segment_index := 0; segment_index < node.Lines().Len(); segment_index++ {
		segment := node.Lines().At(segment_index)
		html_source.Write(segment.Value(converter.source))
	}
	if node.HasClosure() {
		closure_line := node.ClosureLine
		html_source.Write(closure_line.Value(converter.source))
	}
	source := Markdown_strip_html_comments(html_source.String())
	if strings.TrimSpace(source) == "" {
		return ""
	}
	return Macromark_escape_argument(source)
}

func (converter *markdown_ast_converter) serialize_text_node(node *goldmark_ast.Text) string {
	raw_text := string(node.Text(converter.source))
	body := converter.serialize_text_with_footnotes(raw_text, !node.IsRaw())
	if node.HardLineBreak() {
		return body + "[br()]"
	}
	if node.SoftLineBreak() {
		return body + " "
	}
	return body
}

func (converter *markdown_ast_converter) serialize_text_with_footnotes(raw_text string, decode bool) string {
	var result strings.Builder
	segment_start := 0
	for index := 0; index < len(raw_text); {
		label, reference_end, matched := Markdown_parse_footnote_reference(raw_text, index)
		if !matched {
			index++
			continue
		}
		if _, exists := converter.footnote_definitions[label]; !exists {
			index = reference_end
			continue
		}
		result.WriteString(converter.serialize_text_literal(raw_text[segment_start:index], decode))
		result.WriteString(converter.footnote_call(label))
		index = reference_end
		segment_start = reference_end
	}
	result.WriteString(converter.serialize_text_literal(raw_text[segment_start:], decode))
	return result.String()
}

func (converter *markdown_ast_converter) serialize_text_literal(value string, decode bool) string {
	return Macromark_escape_argument(string(Markdown_ast_decode_text(value, decode)))
}

func Markdown_ast_decode_text(value string, decode bool) []byte {
	text_value := []byte(value)
	if !decode {
		return text_value
	}
	text_value = util.UnescapePunctuations(text_value)
	text_value = util.ResolveNumericReferences(text_value)
	return util.ResolveEntityNames(text_value)
}

func (converter *markdown_ast_converter) code_span_text(node *goldmark_ast.CodeSpan) string {
	var code strings.Builder
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		switch current := child.(type) {
		case *goldmark_ast.Text:
			code.Write(current.Segment.Value(converter.source))
		case *goldmark_ast.String:
			code.Write(current.Value)
		}
	}
	code_text := strings.ReplaceAll(code.String(), "\r\n", " ")
	code_text = strings.ReplaceAll(code_text, "\n", " ")
	code_text = strings.ReplaceAll(code_text, "\r", " ")
	if len(code_text) >= 2 && code_text[0] == ' ' && code_text[len(code_text)-1] == ' ' && strings.Trim(code_text, " ") != "" {
		code_text = code_text[1 : len(code_text)-1]
	}
	return code_text
}

func (converter *markdown_ast_converter) serialize_link(node *goldmark_ast.Link) string {
	label := converter.serialize_inline_children(node)
	target := string(Markdown_ast_decode_text(string(node.Destination), true))
	if target == "" {
		return label
	}
	if label == "" {
		label = Macromark_escape_argument(target)
	}
	if strings.HasPrefix(strings.ToLower(target), "mailto:") {
		return label
	}
	title_attribute := ""
	if len(node.Title) > 0 {
		title_attribute = ",title=" + Macromark_escape_argument(string(Markdown_ast_decode_text(string(node.Title), true)))
	}
	macro_label := label
	if strings.HasPrefix(target, "#") {
		return "[an(" + macro_label + ",target=" + Macromark_escape_argument(target) + title_attribute + ")]"
	}
	if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
		return "[in(" + macro_label + ",target=" + Macromark_escape_argument(target) + title_attribute + ")]"
	}
	if Markdown_is_external_link(target) {
		return "[ex(" + macro_label + ",target=" + Macromark_escape_argument(target) + title_attribute + ")]"
	}

	link_target := target
	hash := ""
	if hash_index := strings.IndexByte(link_target, '#'); hash_index >= 0 {
		hash = link_target[hash_index:]
		link_target = link_target[:hash_index]
	}
	call := "[a(" + macro_label + ",target=" + Macromark_escape_argument(link_target)
	if hash != "" {
		call += ",hash=" + Macromark_escape_argument(hash)
	}
	return call + title_attribute + ")]"
}

func (converter *markdown_ast_converter) serialize_image(node *goldmark_ast.Image) string {
	alt := converter.plain_text(node)
	source := string(Markdown_ast_decode_text(string(node.Destination), true))
	if source == "" {
		return Macromark_escape_argument(alt)
	}
	call := "[img(" + Macromark_escape_argument(alt) + ",src=" + Macromark_escape_argument(source)
	if len(node.Title) > 0 {
		call += ",title=" + Macromark_escape_argument(string(Markdown_ast_decode_text(string(node.Title), true)))
	}
	return call + ")]"
}

func (converter *markdown_ast_converter) serialize_autolink(node *goldmark_ast.AutoLink) string {
	label := string(node.Label(converter.source))
	if node.AutoLinkType == goldmark_ast.AutoLinkEmail {
		return Macromark_escape_argument(label)
	}
	target := string(Markdown_ast_decode_text(string(node.URL(converter.source)), true))
	return "[ex(" + Macromark_escape_argument(label) + ",target=" + Macromark_escape_argument(target) + ")]"
}

func (converter *markdown_ast_converter) serialize_raw_html(node *goldmark_ast.RawHTML) string {
	var raw_html strings.Builder
	for segment_index := 0; segment_index < node.Segments.Len(); segment_index++ {
		segment := node.Segments.At(segment_index)
		raw_html.Write(segment.Value(converter.source))
	}
	source := Markdown_strip_html_comments(raw_html.String())
	return Macromark_escape_argument(source)
}

func (converter *markdown_ast_converter) serialize_table(table *extension_ast.Table) string {
	rows := ""
	for child := table.FirstChild(); child != nil; child = child.NextSibling() {
		rows += converter.serialize_node(child)
	}
	return "[table(" + rows + ")]"
}

func (converter *markdown_ast_converter) serialize_table_row(row goldmark_ast.Node, cell_name string) string {
	cells := ""
	for child := row.FirstChild(); child != nil; child = child.NextSibling() {
		cell, ok := child.(*extension_ast.TableCell)
		if !ok {
			continue
		}
		cell_data := converter.serialize_inline_children(cell)
		if cell.Alignment != extension_ast.AlignNone {
			cell_data += ",align=" + cell.Alignment.String()
		}
		cells += "[" + cell_name + "(" + cell_data + ")]"
	}
	return "[tr(" + cells + ")]"
}

func (converter *markdown_ast_converter) serialize_footnote_reference(index int) string {
	label, exists := converter.footnote_index_labels[index]
	if !exists {
		return ""
	}
	return converter.footnote_call(label)
}

func (converter *markdown_ast_converter) footnote_call(label string) string {
	body, exists := converter.footnote_body_cache[label]
	if !exists {
		footnote := converter.footnote_definitions[label]
		if footnote == nil || converter.footnote_body_in_progress[label] {
			return Macromark_escape_argument("[^" + label + "]")
		}
		converter.footnote_body_in_progress[label] = true
		body = converter.serialize_block_children(footnote, "\n")
		delete(converter.footnote_body_in_progress, label)
		converter.footnote_body_cache[label] = body
	}
	if body == "" {
		return Macromark_escape_argument("[^" + label + "]")
	}
	return "[ref(" + body + ")]"
}

func (converter *markdown_ast_converter) plain_text(node goldmark_ast.Node) string {
	var result strings.Builder
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		switch current := child.(type) {
		case *goldmark_ast.Text:
			result.Write(Markdown_ast_decode_text(string(current.Text(converter.source)), !current.IsRaw()))
		case *goldmark_ast.String:
			result.Write(current.Value)
		case *goldmark_ast.CodeSpan:
			result.WriteString(converter.code_span_text(current))
		case *goldmark_ast.AutoLink:
			result.Write(current.Label(converter.source))
		case *markdown_macro_node:
			result.WriteString(current.source)
		case *extension_ast.TaskCheckBox:
		default:
			result.WriteString(converter.plain_text(current))
		}
	}
	return result.String()
}
