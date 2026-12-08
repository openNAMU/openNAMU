package test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Db_call_pattern finds database call sites so the guard can check that every
// SQL statement passes through the dialect layer.
var db_call_pattern = regexp.MustCompile(`\.(Query|QueryRow|Exec|Prepare)\(`)

// DB_change_guard_allow는 방언 계층을 거치지 않아도 되는 호출만 허용한다.
// (준비된 문장 실행, DB 계층 자체, SQL이 아닌 호출)
var db_change_guard_allow = map[string]string{
	"route/tool/db_connect.go":       "DB_change/DB_change_for 정의와 내부 실행기",
	"route/tool/search_index_bbs.go": "bleve 쿼리 생성",
	"route/tool/youtube.go":          "url.Values.Query",
}

// Test_db_calls_use_db_change는 프로덕션 코드의 모든 SQL 호출이 방언 계층을
// 거치는지 검사한다. PostgreSQL 같은 새 DB를 추가할 때 원시 SQL이 남아 있으면
// 여기서 먼저 실패한다.
func Test_db_calls_use_db_change(t *testing.T) {
	root := filepath.Join("..", "route")
	offenders := []string{}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walk_err error) error {
		if walk_err != nil {
			return walk_err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, "../"))
		if _, allowed := db_change_guard_allow[rel]; allowed {
			return nil
		}

		source, read_err := os.ReadFile(path)
		if read_err != nil {
			return read_err
		}
		text := string(source)
		for _, match := range db_call_pattern.FindAllStringIndex(text, -1) {
			start := match[1]
			depth := 1
			index := start
			in_string := byte(0)
			for index < len(text) && depth > 0 {
				ch := text[index]
				if in_string != 0 {
					if ch == in_string {
						in_string = 0
					}
				} else if ch == '"' || ch == '\'' || ch == '`' {
					in_string = ch
				} else if ch == '(' {
					depth++
				} else if ch == ')' {
					depth--
				}
				index++
			}
			args := text[start : index-1]
			if strings.TrimSpace(args) == "" || strings.Contains(args, "DB_change") {
				continue
			}
			// 준비된 문장(Prepare) 실행은 이미 SQL 문자열 단계에서 검사했다.
			if db_call_prepared_receiver(text, match[0]) {
				continue
			}
			// DB_change_skip 표시가 있는 호출은 의도적으로 방언 변환을 건너뛴다.
			line_start := strings.LastIndexByte(text[:match[0]], '\n') + 1
			marker_start := 0
			if line_start > 1 {
				if found := strings.LastIndexByte(text[:line_start-1], '\n'); found >= 0 {
					marker_start = found + 1
				}
			}
			line_end := strings.IndexByte(text[match[0]:], '\n')
			if line_end < 0 {
				line_end = len(text)
			} else {
				line_end += match[0]
			}
			if strings.Contains(text[marker_start:line_end], "DB_change_skip") {
				continue
			}
			line := strings.Count(text[:match[0]], "\n") + 1
			offenders = append(offenders, rel+":"+itoa(line))
		}

		return nil
	})
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	if len(offenders) > 0 {
		t.Fatalf("SQL must go through DB_change: %v", offenders)
	}
}

// db_call_prepared_receiver reports whether the receiver is a prepared
// statement variable (stmt/statement/prepared...), which carries no SQL text.
func db_call_prepared_receiver(text string, dot int) bool {
	start := dot
	for start > 0 {
		ch := text[start-1]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' {
			start--
			continue
		}
		break
	}
	receiver := strings.ToLower(text[start:dot])

	return strings.Contains(receiver, "stmt") || strings.Contains(receiver, "statement") || strings.Contains(receiver, "prepared")
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}

	return digits
}
