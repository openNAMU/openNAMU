package shared

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// condition.go implements the expression language that the
// namuwiki grammar help documents for {{{#!if ...}}} and <rowif=...>.
//
// The legacy renderer only recognises "=="/"!=" conditions, which cannot
// express the truthiness, assignment, logical, arithmetic, and bitwise
// operators the grammar help describes. This evaluator follows the documented
// operators instead of executing JavaScript.

type namu_expr_token struct {
	kind   string // "num", "str", "ident", "op", "eof"
	text   string
	number float64
	str    string
}

// namu_ast_tokenize splits an expression into tokens. It reports false when the
// input contains something the expression language does not define.
func namu_ast_tokenize(source string) ([]namu_expr_token, bool) {
	tokens := []namu_expr_token{}
	index := 0
	operators := []string{
		"===", "!==", ">>>", "<<=", ">>=", "&&", "||", "==", "!=", "<=", ">=",
		"<<", ">>", "++", "--", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=",
		"?", ":", "=", "+", "-", "*", "/", "%", "&", "|", "^", "~", "!",
		"<", ">", "(", ")", "[", "]", ".", ",",
	}
	for index < len(source) {
		char := source[index]
		if char == ' ' || char == '\t' || char == '\r' || char == '\n' {
			index++
			continue
		}
		if char == ';' {
			// Statement separators are implicit in the token stream.
			index++
			continue
		}
		if char == '\'' || char == '"' {
			end := strings.IndexByte(source[index+1:], char)
			if end < 0 {
				return nil, false
			}
			tokens = append(tokens, namu_expr_token{kind: "str", str: source[index+1 : index+1+end]})
			index += end + 2
			continue
		}
		if char == '0' && index+2 < len(source) && (source[index+1] == 'x' || source[index+1] == 'X') {
			index += 2
			start := index
			for index < len(source) && is_namu_hex_digit(source[index]) {
				index++
			}
			if start == index {
				return nil, false
			}
			number, err := strconv.ParseUint(source[start:index], 16, 64)
			if err != nil {
				return nil, false
			}
			tokens = append(tokens, namu_expr_token{kind: "num", number: float64(number), text: source[start:index]})
			continue
		}
		if char >= '0' && char <= '9' || (char == '.' && index+1 < len(source) && source[index+1] >= '0' && source[index+1] <= '9') {
			start := index
			for index < len(source) && (source[index] >= '0' && source[index] <= '9' || source[index] == '.') {
				index++
			}
			number, err := strconv.ParseFloat(source[start:index], 64)
			if err != nil {
				return nil, false
			}
			tokens = append(tokens, namu_expr_token{kind: "num", number: number, text: source[start:index]})
			continue
		}
		first_rune, _ := utf8.DecodeRuneInString(source[index:])
		if char == '$' || char == '_' || unicode.IsLetter(first_rune) {
			start := index
			for index < len(source) {
				next, next_size := utf8.DecodeRuneInString(source[index:])
				if next == '$' || next == '_' || unicode.IsLetter(next) || unicode.IsDigit(next) {
					index += next_size
					continue
				}
				break
			}
			tokens = append(tokens, namu_expr_token{kind: "ident", text: source[start:index]})
			continue
		}
		matched := false
		for _, operator := range operators {
			if strings.HasPrefix(source[index:], operator) {
				tokens = append(tokens, namu_expr_token{kind: "op", text: operator})
				index += len(operator)
				matched = true
				break
			}
		}
		if !matched {
			return nil, false
		}
	}
	tokens = append(tokens, namu_expr_token{kind: "eof"})
	return tokens, true
}

// is_namu_hex_digit reports whether a byte is a hexadecimal digit.
func is_namu_hex_digit(char byte) bool {
	return char >= '0' && char <= '9' || char >= 'a' && char <= 'f' || char >= 'A' && char <= 'F'
}

type namu_expr_parser struct {
	tokens []namu_expr_token
	index  int
	scope  map[string]any
	param  map[string]any
}

func (parser *namu_expr_parser) peek() namu_expr_token {
	return parser.tokens[parser.index]
}

func (parser *namu_expr_parser) accept(text string) bool {
	if parser.index < len(parser.tokens) && parser.tokens[parser.index].kind == "op" && parser.tokens[parser.index].text == text {
		parser.index++
		return true
	}
	return false
}

func (parser *namu_expr_parser) expect(text string) bool {
	return parser.accept(text)
}

// Namumark_eval_expression evaluates a documented namumark condition. It
// returns ok=false for input the expression language cannot parse or evaluate.
func Namumark_eval_expression(source string, scope map[string]any, parameter map[string]any) (any, bool) {
	tokens, ok := namu_ast_tokenize(source)
	if !ok || len(tokens) == 1 {
		return nil, false
	}
	parser := &namu_expr_parser{tokens: tokens, scope: scope, param: parameter}
	value, ok := parser.parse_statements()
	if !ok || parser.peek().kind != "eof" {
		return nil, false
	}
	return value, true
}

// parse_statements evaluates a sequence of ";" separated statements and returns
// the value of the last one, like a JavaScript program does.
func (parser *namu_expr_parser) parse_statements() (any, bool) {
	var value any = false
	seen := false
	for {
		if parser.peek().kind == "eof" {
			break
		}
		next, ok := parser.parse_assignment()
		if !ok {
			return nil, false
		}
		value, seen = next, true
		if !parser.accept(",") && parser.peek().kind == "eof" {
			break
		}
	}
	if !seen {
		return nil, false
	}
	return value, true
}

func (parser *namu_expr_parser) parse_assignment() (any, bool) {
	left, ok := parser.parse_ternary()
	if !ok {
		return nil, false
	}
	if parser.peek().kind == "op" && is_namu_assignment(parser.peek().text) {
		operator := parser.peek().text
		parser.index++
		right, ok := parser.parse_assignment()
		if !ok {
			return nil, false
		}
		name := ""
		switch target := left.(type) {
		case *namu_expr_name:
			name = target.name
		case string:
			name = target
		default:
			return nil, false
		}
		result := right
		if operator != "=" {
			current, _ := parser.lookup(name)
			result, ok = namu_ast_binary(operator[:len(operator)-1], current, right)
			if !ok {
				return nil, false
			}
		}
		if parser.scope != nil {
			parser.scope[name] = result
		}
		return result, true
	}
	return left, true
}

func is_namu_assignment(text string) bool {
	switch text {
	case "=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=":
		return true
	}
	return false
}

func (parser *namu_expr_parser) parse_ternary() (any, bool) {
	condition, ok := parser.parse_binary(0)
	if !ok {
		return nil, false
	}
	if !parser.accept("?") {
		return condition, true
	}
	on_true, ok := parser.parse_assignment()
	if !ok || !parser.expect(":") {
		return nil, false
	}
	on_false, ok := parser.parse_assignment()
	if !ok {
		return nil, false
	}
	if Namumark_truthy(condition) {
		return on_true, true
	}
	return on_false, true
}

// namu_ast_precedence lists binary operators from lowest to highest binding.
var namu_ast_precedence = [][]string{
	{"||"},
	{"&&"},
	{"|"},
	{"^"},
	{"&"},
	{"==", "!=", "===", "!=="},
	{"<", ">", "<=", ">="},
	{"<<", ">>", ">>>"},
	{"+", "-"},
	{"*", "/", "%"},
}

func (parser *namu_expr_parser) parse_binary(level int) (any, bool) {
	if level >= len(namu_ast_precedence) {
		return parser.parse_unary()
	}
	left, ok := parser.parse_binary(level + 1)
	if !ok {
		return nil, false
	}
	for {
		if parser.peek().kind != "op" || !namu_ast_includes(namu_ast_precedence[level], parser.peek().text) {
			return left, true
		}
		operator := parser.peek().text
		parser.index++
		// Logical operators short-circuit so guarded member access stays safe.
		if operator == "&&" && !Namumark_truthy(left) {
			left = false
			for parser.peek().kind == "op" && namu_ast_includes(namu_ast_precedence[level], parser.peek().text) {
				if _, ok := parser.parse_binary(level + 1); !ok {
					return nil, false
				}
			}
			continue
		}
		if operator == "||" && Namumark_truthy(left) {
			left = true
			for parser.peek().kind == "op" && namu_ast_includes(namu_ast_precedence[level], parser.peek().text) {
				if _, ok := parser.parse_binary(level + 1); !ok {
					return nil, false
				}
			}
			continue
		}
		right, ok := parser.parse_binary(level + 1)
		if !ok {
			return nil, false
		}
		result, ok := namu_ast_binary(operator, left, right)
		if !ok {
			return nil, false
		}
		left = result
	}
}

func namu_ast_includes(operators []string, text string) bool {
	for _, operator := range operators {
		if operator == text {
			return true
		}
	}
	return false
}

func (parser *namu_expr_parser) parse_unary() (any, bool) {
	if parser.peek().kind == "op" {
		switch parser.peek().text {
		case "!", "~", "-", "+", "++", "--":
			operator := parser.peek().text
			parser.index++
			operand, ok := parser.parse_unary()
			if !ok {
				return nil, false
			}
			return namu_ast_unary(operator, operand, parser)
		}
	}
	return parser.parse_postfix()
}

func (parser *namu_expr_parser) parse_postfix() (any, bool) {
	value, ok := parser.parse_primary()
	if !ok {
		return nil, false
	}
	for {
		if parser.peek().kind == "op" && (parser.peek().text == "++" || parser.peek().text == "--") {
			operator := parser.peek().text
			parser.index++
			name, ok := value.(string)
			if !ok {
				return nil, false
			}
			current, _ := parser.lookup(name)
			number, ok := namu_ast_to_number(current)
			if !ok {
				return nil, false
			}
			delta := 1.0
			if operator == "--" {
				delta = -1
			}
			result := number + delta
			if parser.scope != nil {
				parser.scope[name] = result
			}
			value = number // postfix yields the value before the change
			continue
		}
		if parser.accept(".") {
			if parser.peek().kind != "ident" {
				return nil, false
			}
			name := parser.peek().text
			parser.index++
			member, ok := namu_ast_member(value, name)
			if !ok {
				return nil, false
			}
			value = member
			continue
		}
		if parser.accept("[") {
			index_value, ok := parser.parse_assignment()
			if !ok || !parser.expect("]") {
				return nil, false
			}
			member, ok := namu_ast_index(value, index_value)
			if !ok {
				return nil, false
			}
			value = member
			continue
		}
		return value, true
	}
}

func (parser *namu_expr_parser) parse_primary() (any, bool) {
	token := parser.peek()
	switch token.kind {
	case "num":
		parser.index++
		return token.number, true
	case "str":
		parser.index++
		return token.str, true
	case "ident":
		parser.index++
		switch token.text {
		case "true":
			return true, true
		case "false":
			return false, true
		case "null", "undefined":
			return nil, true
		case "NaN":
			return math.NaN(), true
		case "Infinity":
			return math.Inf(1), true
		}
		// The name is kept even when unset so it can be an assignment target;
		// reading an unset variable behaves like null.
		value, _ := parser.lookup(token.text)
		return &namu_expr_name{name: token.text, value: value}, true
	case "op":
		if token.text == "(" {
			parser.index++
			inner, ok := parser.parse_assignment()
			if !ok || !parser.expect(")") {
				return nil, false
			}
			return inner, true
		}
	}
	return nil, false
}

// namu_expr_name keeps both the identifier and its current value so an
// assignment target can be written back into the scope.
type namu_expr_name struct {
	name  string
	value any
}

func (parser *namu_expr_parser) lookup(name string) (any, bool) {
	if parser.scope != nil {
		if value, ok := parser.scope[name]; ok {
			return value, true
		}
	}
	if parser.param != nil {
		if value, ok := parser.param[name]; ok {
			return value, true
		}
	}
	return nil, false
}

func Namumark_truthy(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		return typed != ""
	case float64:
		return typed != 0 && typed == typed
	case int:
		return typed != 0
	case *namu_expr_name:
		return Namumark_truthy(typed.value)
	}
	return true
}

func namu_ast_to_number(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case bool:
		if typed {
			return 1, true
		}
		return 0, true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	case nil:
		return 0, true
	case *namu_expr_name:
		return namu_ast_to_number(typed.value)
	}
	return 0, false
}

func namu_ast_unary(operator string, operand any, parser *namu_expr_parser) (any, bool) {
	name, is_name := operand.(*namu_expr_name)
	switch operator {
	case "!":
		return !Namumark_truthy(operand), true
	case "~":
		number, ok := namu_ast_to_number(operand)
		if !ok {
			return nil, false
		}
		return float64(^int32(number)), true
	case "-":
		number, ok := namu_ast_to_number(operand)
		if !ok {
			return nil, false
		}
		return -number, true
	case "+":
		number, ok := namu_ast_to_number(operand)
		if !ok {
			return nil, false
		}
		return number, true
	case "++", "--":
		if !is_name {
			return nil, false
		}
		number, ok := namu_ast_to_number(name.value)
		if !ok {
			return nil, false
		}
		delta := 1.0
		if operator == "--" {
			delta = -1.0
		}
		result := number + delta
		if parser.scope != nil {
			parser.scope[name.name] = result
		}
		return result, true
	}
	return nil, false
}

func namu_ast_binary(operator string, left any, right any) (any, bool) {
	// Identifier values carry their name for assignment targets.
	if name, ok := left.(*namu_expr_name); ok && operator != "+" {
		left = name.value
	}
	if name, ok := right.(*namu_expr_name); ok && operator != "+" {
		right = name.value
	}
	switch operator {
	case "+":
		if left_string, ok := left.(string); ok {
			return left_string + namu_ast_to_string(right), true
		}
		if right_string, ok := right.(string); ok {
			return namu_ast_to_string(left) + right_string, true
		}
	case "*", "/", "%", "-", "<", ">", "<=", ">=", "<<", ">>", ">>>", "&", "|", "^":
		left_number, ok := namu_ast_to_number(left)
		if !ok {
			return nil, false
		}
		right_number, ok := namu_ast_to_number(right)
		if !ok {
			return nil, false
		}
		switch operator {
		case "*":
			return left_number * right_number, true
		case "/":
			if right_number == 0 {
				return nil, false
			}
			return left_number / right_number, true
		case "%":
			if right_number == 0 {
				return nil, false
			}
			return float64(int64(left_number) % int64(right_number)), true
		case "-":
			return left_number - right_number, true
		case "<":
			return left_number < right_number, true
		case ">":
			return left_number > right_number, true
		case "<=":
			return left_number <= right_number, true
		case ">=":
			return left_number >= right_number, true
		case "<<":
			return float64(int32(left_number) << uint32(int32(right_number)&31)), true
		case ">>":
			return float64(int32(left_number) >> uint32(int32(right_number)&31)), true
		case ">>>":
			return float64(uint32(left_number) >> uint32(int32(right_number)&31)), true
		case "&":
			return float64(int32(left_number) & int32(right_number)), true
		case "|":
			return float64(int32(left_number) | int32(right_number)), true
		case "^":
			return float64(int32(left_number) ^ int32(right_number)), true
		}
	}
	switch operator {
	case "==", "===":
		return namu_ast_loose_equals(left, right), true
	case "!=", "!==":
		return !namu_ast_loose_equals(left, right), true
	case "&&":
		if Namumark_truthy(left) {
			return right, true
		}
		return left, true
	case "||":
		if Namumark_truthy(left) {
			return left, true
		}
		return right, true
	}
	return nil, false
}

func namu_ast_loose_equals(left any, right any) bool {
	left_number, left_is_number := namu_ast_to_number(left)
	right_number, right_is_number := namu_ast_to_number(right)
	if left_is_number && right_is_number {
		return left_number == right_number
	}
	if left == nil || right == nil {
		return (left == nil || is_namu_undefined(left)) && (right == nil || is_namu_undefined(right))
	}
	return namu_ast_to_string(left) == namu_ast_to_string(right)
}

func is_namu_undefined(value any) bool {
	if name, ok := value.(*namu_expr_name); ok {
		return name.value == nil
	}
	return false
}

func namu_ast_to_string(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'g', -1, 64)
	case string:
		return typed
	case *namu_expr_name:
		return namu_ast_to_string(typed.value)
	}
	return ""
}

// namu_ast_member reads a property such as .length from a value.
func namu_ast_member(value any, name string) (any, bool) {
	switch typed := value.(type) {
	case *namu_expr_name:
		return namu_ast_member(typed.value, name)
	case string:
		if name == "length" {
			// The grammar help defines .length in UTF-16 code units, not bytes
			// or code points, so astral characters count as two.
			units := 0
			for _, char := range typed {
				units += utf16.RuneLen(char)
			}
			return float64(units), true
		}
	case nil:
		return nil, false
	}
	return nil, false
}

// namu_ast_index reads an array or string index from a value. String indexing
// follows the documented UTF-16 code unit semantics used by .length.
func namu_ast_index(value any, index any) (any, bool) {
	switch typed := value.(type) {
	case *namu_expr_name:
		return namu_ast_index(typed.value, index)
	case string:
		position, ok := namu_ast_to_number(index)
		if !ok {
			return nil, false
		}
		units := []rune{}
		for _, char := range typed {
			units = append(units, char)
		}
		if position < 0 || position >= float64(len(units)) {
			// Out of range indexing behaves like an unset value.
			return nil, true
		}
		return string(units[int(position)]), true
	case nil:
		return nil, false
	}
	return nil, false
}
