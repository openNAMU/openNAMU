package tool

import (
	"regexp"
	"strconv"
	"strings"
)

// This file keeps the SQL differences between the supported databases in one
// place. Every statement passes through DB_change -> DB_change_for, so adding a
// database only needs rules here plus its connection setup.

var db_pg_numeric_zero_re = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_.]*)\s*\+\s*0\b`)
var db_pg_param_zero_re = regexp.MustCompile(`\?\s*\+\s*0\b`)
var db_pg_increment_re = regexp.MustCompile(`(?i)\bset\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*([A-Za-z_][A-Za-z0-9_]*)\s*\+\s*([0-9]+)`)

// DB_change_postgres rewrites SQLite/MySQL statements for PostgreSQL.
func DB_change_postgres(data string) string {
	// TEXT + 0 은 SQLite/MySQL에서 숫자로 해석되지만 PostgreSQL은 거부한다.
	// 빈 문자열은 0으로 취급해 정렬/비교 의미를 유지한다.
	data = db_pg_param_zero_re.ReplaceAllString(data, "cast(? as bigint)")
	data = db_pg_numeric_zero_re.ReplaceAllString(data, "coalesce(cast(nullif($1, '') as bigint), 0)")
	// set <col> = <col> + N (조회수 증가 등)은 TEXT 컬럼에 숫자를 더하므로
	// 계산 결과를 다시 TEXT로 캐스팅한다.
	data = db_pg_increment_re.ReplaceAllString(data, "set $1 = ((coalesce(cast(nullif($2, '') as bigint), 0) + $3)::text)")

	// PostgreSQL에는 collate nocase가 없다. LIKE는 ilike로, 비교는 ICU
	// 비결정적 콜레이션(DB_make에서 생성)으로 바꾼다.
	data = strings.ReplaceAll(data, "collate nocase like", "ilike")
	data = strings.ReplaceAll(data, "collate nocase LIKE", "ILIKE")
	data = strings.ReplaceAll(data, "collate nocase", "collate opennamu_ci")

	// SQLite의 collate binary는 PostgreSQL의 C 콜레이션과 같은 바이트 순서다.
	// 파라미터 쪽 콜레이션은 타입 추론 문제가 있어 제거한다(컬럼 쪽이 결정).
	data = strings.ReplaceAll(data, "? collate binary", "?")
	data = strings.ReplaceAll(data, "collate binary", "collate __pg_c_collation__")

	// char(1)은 MySQL/SQLite 함수지만 PostgreSQL에서는 타입 표기로 해석돼
	// 문법 오류가 난다. chr()가 같은 역할을 한다.
	data = strings.ReplaceAll(data, "char(1)", "chr(1)")

	// MySQL 전용 어드바이저리 락
	data = strings.ReplaceAll(data,
		"select get_lock(?, ?)",
		"select (case when pg_try_advisory_lock(hashtext(?), ?) then 1 else 0 end)::bigint")
	data = strings.ReplaceAll(data,
		"select release_lock(?)",
		"select (case when pg_advisory_unlock(hashtext(?)) then 1 else 0 end)::bigint")

	return DB_rebind_postgres(data)
}

// DB_rebind_postgres converts "?" placeholders to "$n" and rewrites the
// MySQL/SQLite "limit <offset>, <count>" forms to "limit <count> offset <offset>"
// while keeping the original argument order. String literals and comments are
// copied unchanged.
func DB_rebind_postgres(data string) string {
	var out strings.Builder
	out.Grow(len(data) + 16)

	index := 0
	count := 0
	case_depth := 0
	for index < len(data) {
		ch := data[index]

		// MySQL/SQLite는 "..."를 문자열 리터럴로도 허용하지만 PostgreSQL은
		// 식별자로 해석한다. 입력에 있는 "..."는 리터럴 의도이므로 '...'로 바꾼다.
		if ch == '"' {
			cursor := index + 1
			value := ""
			closed := false
			for cursor < len(data) {
				if data[cursor] == '"' {
					if cursor+1 < len(data) && data[cursor+1] == '"' {
						value += `"`
						cursor += 2
						continue
					}
					closed = true
					cursor++
					break
				}
				value += string(data[cursor])
				cursor++
			}
			if !closed {
				out.WriteString(string(data[index:]))
				return out.String()
			}
			out.WriteString("'" + strings.ReplaceAll(value, "'", "''") + "'")
			index = cursor
			continue
		}

		// 문자열 리터럴은 그대로 복사한다.
		if ch == '\'' || ch == '`' {
			quote := ch
			out.WriteByte(ch)
			index++
			for index < len(data) {
				current := data[index]
				out.WriteByte(current)
				index++
				if current == quote {
					if index < len(data) && data[index] == quote {
						out.WriteByte(data[index])
						index++
						continue
					}
					break
				}
			}
			continue
		}

		// 주석도 그대로 복사한다.
		if ch == '-' && index+1 < len(data) && data[index+1] == '-' {
			for index < len(data) && data[index] != '\n' {
				out.WriteByte(data[index])
				index++
			}
			continue
		}
		if ch == '/' && index+1 < len(data) && data[index+1] == '*' {
			for index < len(data) {
				if data[index] == '*' && index+1 < len(data) && data[index+1] == '/' {
					out.WriteString("*/")
					index += 2
					break
				}
				out.WriteByte(data[index])
				index++
			}
			continue
		}

		// limit <offset>, <count> 처리
		if (ch == 'l' || ch == 'L') && DB_pg_limit_keyword(data, index) {
			next, rewritten, ok := DB_pg_limit_rewrite(data, index, count)
			if ok {
				out.WriteString(rewritten)
				if strings.Contains(rewritten, "$"+strconv.Itoa(count+2)) && strings.Contains(rewritten, "$"+strconv.Itoa(count+1)) {
					count += 2
				} else {
					count++
				}
				index = next
				continue
			}
		}

		if ch == '?' {
			count++
			out.WriteString("$")
			out.WriteString(strconv.Itoa(count))
			index++
			continue
		}

		// 예약어를 식별자로 쓰는 컬럼(end, user)은 인용부호가 필요하다.
		if DB_pg_word_start(ch) {
			end_index := index
			for end_index < len(data) && DB_pg_word_char(data[end_index]) {
				end_index++
			}
			word := data[index:end_index]
			switch strings.ToLower(word) {
			case "case":
				case_depth++
				out.WriteString(word)
			case "end":
				if case_depth > 0 {
					case_depth--
					out.WriteString(word)
				} else {
					out.WriteString(`"end"`)
				}
			case "user":
				out.WriteString(`"user"`)
			case "__pg_c_collation__":
				out.WriteString(`"C"`)
			default:
				out.WriteString(word)
			}
			index = end_index
			continue
		}

		out.WriteByte(ch)
		index++
	}

	return out.String()
}

// DB_pg_limit_keyword reports whether data[index:] starts a limit keyword.
func DB_pg_limit_keyword(data string, index int) bool {
	if index+5 > len(data) || !strings.EqualFold(data[index:index+5], "limit") {
		return false
	}
	if index > 0 {
		previous := data[index-1]
		if (previous >= 'a' && previous <= 'z') || (previous >= 'A' && previous <= 'Z') || (previous >= '0' && previous <= '9') || previous == '_' {
			return false
		}
	}
	if index+5 < len(data) {
		next := data[index+5]
		if (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') || (next >= '0' && next <= '9') || next == '_' {
			return false
		}
	}

	return true
}

// DB_pg_limit_rewrite rewrites "limit ?, ?" / "limit ?, 50" for PostgreSQL.
func DB_pg_limit_rewrite(data string, index int, count int) (int, string, bool) {
	cursor := index + 5
	cursor = DB_pg_skip_space(data, cursor)
	if cursor >= len(data) || data[cursor] != '?' {
		return index, "", false
	}
	cursor++
	cursor = DB_pg_skip_space(data, cursor)
	if cursor >= len(data) || data[cursor] != ',' {
		return index, "", false
	}
	cursor++
	cursor = DB_pg_skip_space(data, cursor)
	if cursor >= len(data) {
		return index, "", false
	}

	if data[cursor] == '?' {
		rewritten := "limit $" + strconv.Itoa(count+2) + " offset $" + strconv.Itoa(count+1)
		return cursor + 1, rewritten, true
	}

	start := cursor
	for cursor < len(data) && data[cursor] >= '0' && data[cursor] <= '9' {
		cursor++
	}
	if cursor == start {
		return index, "", false
	}

	rewritten := "limit " + data[start:cursor] + " offset $" + strconv.Itoa(count+1)

	return cursor, rewritten, true
}

// DB_pg_word_start reports whether ch can start an SQL word.
func DB_pg_word_start(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

// DB_pg_word_char reports whether ch continues an SQL word.
func DB_pg_word_char(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '$'
}

// DB_pg_skip_space skips ASCII whitespace.
func DB_pg_skip_space(data string, index int) int {
	for index < len(data) {
		switch data[index] {
		case ' ', '\t', '\n', '\r':
			index++
		default:
			return index
		}
	}

	return index
}
