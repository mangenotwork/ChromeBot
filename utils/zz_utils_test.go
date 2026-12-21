package utils

// 测试文件前缀：utX（保留所有包级符号唯一前缀，避免与已有/其他人测试冲突）
// 只新增测试，不修改生产代码。

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// utXCaptureOutput 捕获 f 执行期间写到 os.Stdout 的内容。
func utXCaptureOutput(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建管道失败: %v", err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	f()
	if err := w.Close(); err != nil {
		os.Stdout = old
		t.Fatalf("关闭管道失败: %v", err)
	}
	os.Stdout = old
	return <-done
}

// ---------------------------------------------------------------------------
// EscapeQuotesInBackticks
// ---------------------------------------------------------------------------

func TestUtXEscapeQuotesInBackticks(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "backtick_double_quote",
			input: "chrome `say \"hi\"`",
			want:  "chrome `say \\\"hi\\\"`",
		},
		{
			name:  "backtick_single_quote_becomes_backslash_double_quote",
			input: "`it's`",
			want:  "`it\\\"s`",
		},
		{
			name:  "double_quote_single_quote",
			input: "\"it's\"",
			want:  "\"it\\'s\"",
		},
		{
			// 记录缺陷：反引号段插入的 \" 会被第二轮双引号正则误当作引号起点，
			// 导致后面的 'c'd' 未被转义（更严重的输入还会吞掉中间内容）。
			name:  "backtick_and_double_quote_mixed",
			input: "`a\"b` and \"c'd\"",
			want:  "`a\\\"b` and \"c'd\"",
		},
		{
			name:  "nested_backticks_left_untouched",
			input: "`a `b` c`",
			want:  "`a `b` c`",
		},
		{
			name:  "empty",
			input: "",
			want:  "",
		},
		{
			name:  "empty_backticks",
			input: "``",
			want:  "``",
		},
		{
			name:  "multiline",
			input: "line1\n`x'y`\nline3",
			want:  "line1\n`x\\\"y`\nline3",
		},
		{
			name:  "trailing_newline",
			input: "a\n",
			want:  "a\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := EscapeQuotesInBackticks(c.input)
			if got != c.want {
				t.Fatalf("EscapeQuotesInBackticks(%q) = %q, want %q", c.input, got, c.want)
			}
		})
	}
}

// 记录缺陷：反引号内单引号被替换成 \" 而不是 \'（与双引号段的处理不一致）。
func TestUtXEscapeQuotesInBackticksSingleQuoteSemantics(t *testing.T) {
	got := EscapeQuotesInBackticks("`don't`")
	if strings.Contains(got, `\'`) {
		t.Fatalf("反引号内单引号应保留 \\' 语义，实际 = %q（缺陷）", got)
	}
	if got != "`don\\\"t`" {
		t.Fatalf("当前实现实际行为 = %q, 期望文档语义为 \\'（缺陷记录用）", got)
	}
}

// ---------------------------------------------------------------------------
// ProcessCommandLine
// ---------------------------------------------------------------------------

func TestUtXProcessCommandLine(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "plain_no_backslash",
			input: "echo hello",
			want:  "echo hello",
		},
		{
			name:  "odd_backslash_joins_lines",
			input: "a \\\nb",
			want:  "a  b",
		},
		{
			name:  "even_backslash_keeps_newline",
			input: "a \\\\\nb",
			want:  "a \\\\\nb",
		},
		{
			name:  "three_backslashes_keeps_two_and_space",
			input: "a \\\\\\\nb",
			want:  "a \\\\ b",
		},
		{
			name:  "crlf_line_continuation",
			input: "a \\\r\nb",
			want:  "a  b",
		},
		{
			name:  "plain_crlf_newline",
			input: "a\r\nb",
			want:  "a\r\nb",
		},
		{
			name:  "empty",
			input: "",
			want:  "",
		},
		{
			name:  "single_trailing_backslash",
			input: "a \\",
			want:  "a  ",
		},
		{
			name:  "trailing_spaces_trimmed_when_continuation",
			input: "a \\   \nb",
			want:  "a  b",
		},
		{
			name:  "no_continuation_keeps_trailing_spaces",
			input: "a   ",
			want:  "a   ",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ProcessCommandLine(c.input)
			if got != c.want {
				t.Fatalf("ProcessCommandLine(%q) = %q, want %q", c.input, got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// ProcessArgs
// ---------------------------------------------------------------------------

func TestUtXProcessArgs(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "click_example",
			in:   []string{"click=MatchDemoContentOP", "(", "a", "b", ")"},
			want: []string{"click=MatchDemoContentOP(a,b)"},
		},
		{
			name: "two_groups",
			in:   []string{"x", "(", "a", ")", "y", "(", "b", ")"},
			want: []string{"x(a)", "y(b)"},
		},
		{
			name: "missing_right_bracket_unchanged",
			in:   []string{"test", "(", "x", "y"},
			want: []string{"test", "(", "x", "y"},
		},
		{
			name: "leading_bracket_unchanged",
			in:   []string{"(", "a", ")"},
			want: []string{"(", "a", ")"},
		},
		{
			name: "empty_slice",
			in:   []string{},
			want: []string{},
		},
		{
			name: "nil_slice",
			in:   nil,
			want: nil,
		},
		{
			name: "nested_brackets_first_close_wins",
			in:   []string{"f", "(", "a", "(", "b", ")", ")"},
			want: []string{"f(a,(,b)", ")"},
		},
		{
			name: "empty_between_brackets",
			in:   []string{"f", "(", ")"},
			want: []string{"f()"},
		},
		{
			name: "single_element",
			in:   []string{"init"},
			want: []string{"init"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ProcessArgs(c.in)
			if len(got) != len(c.want) {
				t.Fatalf("ProcessArgs(%v) len = %d, want %d (got=%v)", c.in, len(got), len(c.want), got)
			}
			for i := range c.want {
				if got[i] != c.want[i] {
					t.Fatalf("ProcessArgs(%v)[%d] = %q, want %q", c.in, i, got[i], c.want[i])
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// FixURLProtocol
// ---------------------------------------------------------------------------

func TestUtXFixURLProtocol(t *testing.T) {
	cases := []struct {
		name string
		url  string
		dp   []string
		want string
	}{
		{name: "empty", url: "", want: ""},
		{name: "spaces_only", url: "   ", want: "   "},
		{name: "www_default_https", url: "www.baidu.com", want: "https://www.baidu.com"},
		{name: "already_http", url: "http://a.com", want: "http://a.com"},
		{name: "already_https", url: "https://a.com", want: "https://a.com"},
		{name: "already_ftp", url: "ftp://a.com", want: "ftp://a.com"},
		{name: "uppercase_scheme", url: "HTTPS://A.com", want: "HTTPS://A.com"},
		{name: "with_port", url: "a.com:8080", want: "https://a.com:8080"},
		{name: "custom_http", url: "a.com", dp: []string{"http://"}, want: "http://a.com"},
		{name: "custom_without_suffix", url: "a.com", dp: []string{"http"}, want: "http://a.com"},
		{name: "custom_empty_uses_https", url: "a.com", dp: []string{""}, want: "https://a.com"},
		{name: "custom_extra_args_ignored", url: "a.com", dp: []string{"ftp", "http"}, want: "ftp://a.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := FixURLProtocol(c.url, c.dp...)
			if got != c.want {
				t.Fatalf("FixURLProtocol(%q, %v) = %q, want %q", c.url, c.dp, got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// SaveDataToFile
// ---------------------------------------------------------------------------

func TestUtXSaveDataToFile(t *testing.T) {
	dir := t.TempDir()

	// 空路径
	if err := SaveDataToFile("", "x"); err == nil {
		t.Fatalf("SaveDataToFile 空路径应返回错误")
	}

	// string
	p1 := filepath.Join(dir, "a", "b", "str.txt")
	if err := SaveDataToFile(p1, "hello-\u4e2d\u6587"); err != nil {
		t.Fatalf("string 写入失败: %v", err)
	}
	got, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("读取 string 文件失败: %v", err)
	}
	if string(got) != "hello-\u4e2d\u6587" {
		t.Fatalf("string 内容 = %q", string(got))
	}

	// []byte
	p2 := filepath.Join(dir, "raw.bin")
	content := []byte{0x01, 0x02, 0x03, 'A'}
	if err := SaveDataToFile(p2, content); err != nil {
		t.Fatalf("[]byte 写入失败: %v", err)
	}
	got, err = os.ReadFile(p2)
	if err != nil {
		t.Fatalf("读取 []byte 文件失败: %v", err)
	}
	if len(got) != len(content) || got[0] != 0x01 || got[3] != 'A' {
		t.Fatalf("[]byte 内容 = %v", got)
	}

	// map → JSON
	p3 := filepath.Join(dir, "map.json")
	in := map[string]interface{}{"b": 2, "a": "x", "n": map[string]interface{}{"k": true}}
	if err := SaveDataToFile(p3, in); err != nil {
		t.Fatalf("map 写入失败: %v", err)
	}
	raw, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("读取 map 文件失败: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("map 输出不是合法 JSON: %v, content=%s", err, raw)
	}
	if decoded["a"] != "x" {
		t.Fatalf("map JSON a = %v", decoded["a"])
	}
	if !strings.Contains(string(raw), "\n  ") {
		t.Fatalf("map 输出应为缩进 JSON, content=%s", raw)
	}

	// struct → JSON
	type utXStruct struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	p4 := filepath.Join(dir, "struct.json")
	if err := SaveDataToFile(p4, utXStruct{Name: "n", Age: 7}); err != nil {
		t.Fatalf("struct 写入失败: %v", err)
	}
	raw, err = os.ReadFile(p4)
	if err != nil {
		t.Fatalf("读取 struct 文件失败: %v", err)
	}
	var st utXStruct
	if err := json.Unmarshal(raw, &st); err != nil || st.Name != "n" || st.Age != 7 {
		t.Fatalf("struct JSON 往返失败: err=%v st=%+v content=%s", err, st, raw)
	}

	// 非法目录（路径含 NUL → MkdirAll 失败）
	bad := filepath.Join(dir, "bad\x00dir", "f.txt")
	if err := SaveDataToFile(bad, "x"); err == nil {
		t.Fatalf("非法路径应返回错误")
	}

	// 序列化失败
	if err := SaveDataToFile(filepath.Join(dir, "chan.json"), map[string]interface{}{"c": make(chan int)}); err == nil {
		t.Fatalf("chan 类型序列化应失败")
	}
}

// ---------------------------------------------------------------------------
// UnescapeUnicode
// ---------------------------------------------------------------------------

func TestUtXUnescapeUnicode(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "chinese", in: `\u4e2d\u6587`, want: "\u4e2d\u6587"},
		{name: "ascii_escape", in: `\u0041`, want: "A"},
		{name: "double_backslash_kept", in: `\\u4e2d`, want: `\u4e2d`},
		{name: "plain_text", in: "hello world", want: "hello world"},
		{name: "newline_escape", in: `a\nb`, want: "a\nb"},
		{name: "tab_escape", in: `a\tb`, want: "a\tb"},
		{name: "invalid_hex_returns_input", in: `\uZZZZ`, want: `\uZZZZ`},
		{name: "invalid_escape_returns_input", in: `\xZZ`, want: `\xZZ`},
		{name: "contains_quote_returns_input", in: `a"b`, want: `a"b`},
		{name: "empty", in: "", want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := UnescapeUnicode(c.in)
			if got != c.want {
				t.Fatalf("UnescapeUnicode(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// SanitizeFileName
// ---------------------------------------------------------------------------

func TestUtXSanitizeFileName(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "time_colon",
			in:   filepath.Join("dir", "12:30:45.log"),
			want: filepath.Join("dir", "12-30-45.log"),
		},
		{
			name: "windows_illegal_star_question",
			in:   "ab*cd?.txt",
			// 记录缺陷：当前实现不清理 * ? 等 Windows 非法字符（保持原样）
			want: "ab*cd?.txt",
		},
		{
			name: "windows_illegal_pipe_quote",
			in:   `a|b<c>"d.txt`,
			want: `a|b<c>"d.txt`,
		},
		{
			name: "single_digit_colon_not_replaced",
			in:   "1:30:45.txt",
			// 记录缺陷：只有两位 HH:MM:SS 才会被替换
			want: "1:30:45.txt",
		},
		{
			name: "millis_remain",
			in:   "12:30:45:678.txt",
			// 记录缺陷：相对路径会带 "./" 前缀，且毫秒部分的冒号未清理
			want: filepath.Join(".", "12-30-45:678.txt"),
		},
		{
			name: "directory_only",
			in:   filepath.Join("d1", "d2", "12:00:00"),
			want: filepath.Join("d1", "d2", "12-00-00"),
		},
		{
			name: "directory_trailing_sep",
			in:   filepath.Join("d1", "d2", "12:00:00") + string(os.PathSeparator),
			// 记录缺陷：末尾分隔符导致 Dir 仍包含原文件名，Join 后文件名重复
			want: filepath.Join("d1", "d2", "12:00:00", "12-00-00"),
		},
		{
			name: "empty",
			in:   "",
			want: ".",
		},
		{
			name: "plain_name",
			in:   "normal.txt",
			want: "normal.txt",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := SanitizeFileName(c.in)
			if got != c.want {
				t.Fatalf("SanitizeFileName(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// GetAbsolutePath / cleanPath
// ---------------------------------------------------------------------------

func TestUtXCleanPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: `"C:\tmp\x.txt"`, want: `C:\tmp\x.txt`},
		{in: `'C:\tmp\x.txt'`, want: `C:\tmp\x.txt`},
		{in: `a\\b`, want: `a\b`},
		// 记录缺陷：先 Trim 引号再反转义，导致 \"...\" 形式末尾引号被删除、留下孤立反斜杠
		{in: `\"quoted\"`, want: `"quoted\`},
		{in: "", want: ""},
	}
	for _, c := range cases {
		got := cleanPath(c.in)
		if got != c.want {
			t.Fatalf("cleanPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestUtXGetAbsolutePath(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "relative", in: filepath.Join("a", "b.txt"), want: filepath.Join(wd, "a", "b.txt")},
		{name: "relative_with_dotdot", in: filepath.Join("a", "..", "b.txt"), want: filepath.Join(wd, "b.txt")},
		{name: "absolute", in: filepath.Join(wd, "x", "y.txt"), want: filepath.Join(wd, "x", "y.txt")},
		{name: "quoted_absolute", in: `"` + filepath.Join(wd, "q.txt") + `"`, want: filepath.Join(wd, "q.txt")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := GetAbsolutePath(c.in)
			if err != nil {
				t.Fatalf("GetAbsolutePath(%q) err: %v", c.in, err)
			}
			if got != c.want {
				t.Fatalf("GetAbsolutePath(%q) = %q, want %q", c.in, got, c.want)
			}
			if !filepath.IsAbs(got) {
				t.Fatalf("GetAbsolutePath(%q) 不是绝对路径: %q", c.in, got)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// RemoveNewlinesInBackticks
// ---------------------------------------------------------------------------

func TestUtXRemoveNewlinesInBackticks(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "lf", in: "`a\nb`", want: "`ab`"},
		{name: "crlf", in: "`a\r\nb`", want: "`ab`"},
		{name: "cr", in: "`a\rb`", want: "`ab`"},
		{name: "multiple_spaces", in: "`a   b`", want: "`a b`"},
		{name: "tab", in: "`a\tb`", want: "`a b`"},
		{name: "trim", in: "`  a  `", want: "`a`"},
		{name: "outside_untouched", in: "a\nb", want: "a\nb"},
		{name: "multi_segments", in: "`a\nb` x \n `c\nd`", want: "`ab` x \n `cd`"},
		{name: "empty_backticks", in: "``", want: "``"},
		{name: "empty", in: "", want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RemoveNewlinesInBackticks(c.in)
			if got != c.want {
				t.Fatalf("RemoveNewlinesInBackticks(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// ShowJson
// ---------------------------------------------------------------------------

func TestUtXShowJson(t *testing.T) {
	out := utXCaptureOutput(t, func() {
		ShowJson(map[string]interface{}{"b": 1, "a": "x"})
	})
	if !strings.Contains(out, "\"a\": \"x\"") || !strings.Contains(out, "\"b\": 1") {
		t.Fatalf("ShowJson 输出异常: %q", out)
	}
	if !strings.Contains(out, "\n  ") {
		t.Fatalf("ShowJson 应缩进输出: %q", out)
	}

	out = utXCaptureOutput(t, func() { ShowJson(nil) })
	if out != "{}\n" {
		t.Fatalf("ShowJson(nil) = %q, want {}\n", out)
	}

	out = utXCaptureOutput(t, func() { ShowJson(func() {}) })
	if !strings.Contains(out, "JSON 格式化失败") {
		t.Fatalf("ShowJson 非法类型应打印错误: %q", out)
	}
}

// ---------------------------------------------------------------------------
// JsonPrettyFormat
// ---------------------------------------------------------------------------

func TestUtXJsonPrettyFormat(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "spaces_only", in: "   ", want: "   "},
		{
			name: "object_keys_sorted",
			in:   `{"b":1,"a":2}`,
			want: "{\n  \"a\": 2,\n  \"b\": 1\n}",
		},
		{
			name: "array",
			in:   `[1,2]`,
			want: "[\n  1,\n  2\n]",
		},
		{
			name: "chinese_not_escaped",
			in:   `{"name":"\u4e2d\u6587"}`,
			want: "{\n  \"name\": \"\u4e2d\u6587\"\n}",
		},
		{
			name: "number_precision_kept",
			in:   `{"n":1.230}`,
			want: "{\n  \"n\": 1.230\n}",
		},
		{
			name: "nested",
			in:   `{"a":{"b":[1,{"c":true}]}}`,
			want: "{\n  \"a\": {\n    \"b\": [\n      1,\n      {\n        \"c\": true\n      }\n    ]\n  }\n}",
		},
		{
			name: "invalid_returns_input",
			in:   `{bad`,
			want: `{bad`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := JsonPrettyFormat(c.in)
			if got != c.want {
				t.Fatalf("JsonPrettyFormat(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// IsValidOrigin
// ---------------------------------------------------------------------------

func TestUtXIsValidOrigin(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"https://example.com", true},
		{"http://127.0.0.1:8080", true},
		{"http://[::1]:8080", true},
		{"https://\u4f8b\u5b50.com", true},
		{"chrome-extension://abc", true},
		{"ftp://example.com", true}, // 记录：ftp 也被接受
		{"example.com", false},
		{"", false},
		{"http://", false},
		{"://host", false},
		{"http://host:bad", false},
		{"https://a b", false},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%q", c.in), func(t *testing.T) {
			got := IsValidOrigin(c.in)
			if got != c.want {
				t.Fatalf("IsValidOrigin(%q) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// MapToJson / MapToJsonPretty
// ---------------------------------------------------------------------------

func TestUtXMapToJson(t *testing.T) {
	if got := MapToJson(nil); got != "{}" {
		t.Fatalf("MapToJson(nil) = %q", got)
	}
	if got := MapToJson(map[string]interface{}{}); got != "{}" {
		t.Fatalf("MapToJson(empty) = %q", got)
	}

	got := MapToJson(map[string]interface{}{"b": 2, "a": 1, "n": map[string]interface{}{"x": "y"}})
	var decoded map[string]interface{}
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("MapToJson 非法 JSON: %v, %q", err, got)
	}
	if decoded["a"] != float64(1) || decoded["b"] != float64(2) {
		t.Fatalf("MapToJson 值错误: %v", decoded)
	}
	if !strings.HasPrefix(got, "{\"a\":1") {
		t.Fatalf("MapToJson 未按 key 排序: %q", got)
	}

	if got := MapToJson(map[string]interface{}{"c": make(chan int)}); got != "{}" {
		t.Fatalf("MapToJson 序列化失败应返回 {}，实际 %q", got)
	}

	if got := MapToJsonPretty(nil); got != "{}" {
		t.Fatalf("MapToJsonPretty(nil) = %q", got)
	}
	got = MapToJsonPretty(map[string]interface{}{"b": 2, "a": 1})
	if !strings.Contains(got, "\n  \"a\": 1") {
		t.Fatalf("MapToJsonPretty 应缩进: %q", got)
	}
	if got := MapToJsonPretty(map[string]interface{}{"c": make(chan int)}); got != "{}" {
		t.Fatalf("MapToJsonPretty 序列化失败应返回 {}，实际 %q", got)
	}
}

// ---------------------------------------------------------------------------
// PathExists
// ---------------------------------------------------------------------------

func TestUtXPathExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, []byte("x"), 0644); err != nil {
		t.Fatalf("准备文件失败: %v", err)
	}
	if !PathExists(file) {
		t.Fatalf("PathExists(文件) = false")
	}
	if !PathExists(dir) {
		t.Fatalf("PathExists(目录) = false")
	}
	if PathExists(filepath.Join(dir, "none.txt")) {
		t.Fatalf("PathExists(不存在) = true")
	}
	if PathExists("") {
		t.Fatalf("PathExists(空) = true")
	}
}

// ---------------------------------------------------------------------------
// debug_logger
// ---------------------------------------------------------------------------

func utXSaveLogger(t *testing.T) (restore func()) {
	t.Helper()
	oldDebug := IsDebug
	saved := *std
	restore = func() {
		if std.outFileWriter != nil && std.outFileWriter != saved.outFileWriter {
			_ = std.outFileWriter.Close()
			std.outFileWriter = nil
		}
		*std = saved
		IsDebug = oldDebug
	}
	t.Cleanup(restore)
	return restore
}

func TestUtXSetLogFileAndDebugf(t *testing.T) {
	restore := utXSaveLogger(t)
	dir := t.TempDir() + string(os.PathSeparator)
	IsDebug = true
	SetLogFile(dir, "utxlog", 3)

	Debugf("utx-marker-%d", 42)
	Debug("utx-plain-debug")

	logPath := dir + "utxlog_" + time.Now().Format("20060102") + ".log"
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("日志文件未生成 %q: %v", logPath, err)
	}
	content := string(raw)
	if !strings.Contains(content, "utx-marker-42") || !strings.Contains(content, "utx-plain-debug") {
		t.Fatalf("日志内容缺少标记: %q", content)
	}
	if !strings.Contains(content, "[DEBUG]") {
		t.Fatalf("日志缺少 [DEBUG] 级别: %q", content)
	}

	// IsDebug=false 时不应写日志
	IsDebug = false
	Debugf("utx-should-not-appear")
	raw, err = os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("再次读取日志失败: %v", err)
	}
	if strings.Contains(string(raw), "utx-should-not-appear") {
		t.Fatalf("IsDebug=false 仍写入了日志")
	}
	// 先关闭日志文件句柄，否则 Windows 上 t.TempDir 清理会失败
	restore()
}

func TestUtXSetLogFileDefaults(t *testing.T) {
	restore := utXSaveLogger(t)
	dir := t.TempDir() + string(os.PathSeparator)

	// 空 name → 默认 app；maxDay<1 → 7
	SetLogFile(dir, "", 0)
	if std.appName != "app" {
		t.Fatalf("空 name 默认 appName = %q", std.appName)
	}
	if std.storageMaxDay != 7 {
		t.Fatalf("maxDay<1 默认 = %d, want 7", std.storageMaxDay)
	}
	if std.clearLogSecond != 2*time.Hour {
		t.Fatalf("clearLogSecond = %v, want 2h", std.clearLogSecond)
	}

	logPath := dir + time.Now().Format("20060102") + ".log"
	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("默认日志文件未生成: %v", err)
	}
	restore()
}

func TestUtXSetLogFileDirWithoutSeparator(t *testing.T) {
	restore := utXSaveLogger(t)
	// 目录结尾没有分隔符：当前实现直接 std.dir + name，
	// 日志会写到目录的父目录（文件名前带临时目录末级名）。
	dir := t.TempDir()
	IsDebug = true
	SetLogFile(dir, "nolsep", 1)
	Debugf("utx-dir-marker")

	expected := dir + "nolsep_" + time.Now().Format("20060102") + ".log"
	if _, err := os.Stat(expected); err != nil {
		t.Fatalf("当前实现应在目录外生成 %q（缺陷记录）: %v", expected, err)
	}
	if strings.HasPrefix(expected, dir+string(os.PathSeparator)) {
		t.Fatalf("测试路径构造错误: %q 不应位于 %q 目录内", expected, dir)
	}
	// 目录内不应存在日志文件
	if _, err := os.Stat(filepath.Join(dir, "nolsep_"+time.Now().Format("20060102")+".log")); err == nil {
		t.Fatalf("日志不应出现在目录内")
	}
	restore()
}

func TestUtXClearLogFile(t *testing.T) {
	utXSaveLogger(t)
	dir := t.TempDir() + string(os.PathSeparator)
	std.dir = dir
	std.storageMaxDay = 2

	oldPath := dir + "old.log"
	freshPath := dir + "fresh.log"
	futurePath := dir + "future.log"
	for _, p := range []string{oldPath, freshPath, futurePath} {
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatalf("准备日志 %q 失败: %v", p, err)
		}
	}
	now := time.Now()
	// old: 72 小时前，按设计应清理
	if err := os.Chtimes(oldPath, now.Add(-72*time.Hour), now.Add(-72*time.Hour)); err != nil {
		t.Fatalf("设置 old 时间失败: %v", err)
	}
	// fresh: 仅 200 毫秒前，按设计应保留（maxDay=2 保留 1 天）
	if err := os.Chtimes(freshPath, now.Add(-200*time.Millisecond), now.Add(-200*time.Millisecond)); err != nil {
		t.Fatalf("设置 fresh 时间失败: %v", err)
	}
	// future: 未来时间，任何实现都应保留
	if err := os.Chtimes(futurePath, now.Add(time.Hour), now.Add(time.Hour)); err != nil {
		t.Fatalf("设置 future 时间失败: %v", err)
	}

	clearLogFile()

	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("72 小时前的日志未被清理: err=%v", err)
	}
	// P1 修复：保留时长按天正确换算（maxDay=2 → 2 天），200ms 前的新日志必须保留。
	if _, err := os.Stat(freshPath); err != nil {
		t.Fatalf("200ms 前的新日志被误清理（保留时长单位错误）: %v", err)
	}
	if _, err := os.Stat(futurePath); err != nil {
		t.Fatalf("未来时间戳的日志被误清理: %v", err)
	}

	// maxDay<=0：保持原语义（清理所有历史日志，未来时间戳仍保留）。
	std.storageMaxDay = 0
	if err := os.Chtimes(freshPath, now.Add(-time.Minute), now.Add(-time.Minute)); err != nil {
		t.Fatalf("重置 fresh 时间失败: %v", err)
	}
	clearLogFile()
	if _, err := os.Stat(freshPath); !os.IsNotExist(err) {
		t.Fatalf("maxDay<=0 时历史日志未被清理: err=%v", err)
	}
	if _, err := os.Stat(futurePath); err != nil {
		t.Fatalf("maxDay<=0 时未来时间戳日志被误清理: %v", err)
	}

	// 目录不存在时 clearLogFile 不应 panic
	std.dir = filepath.Join(t.TempDir(), "not-exist") + string(os.PathSeparator)
	clearLogFile()
}

func TestUtXLoggerCloseAndDisable(t *testing.T) {
	utXSaveLogger(t)
	if std.terminal != true {
		t.Fatalf("默认 terminal 应为 true")
	}
	DisableTerminal()
	if std.terminal {
		t.Fatalf("DisableTerminal 后 terminal 仍为 true")
	}
	Close()
	if std.terminal || std.outFile || std.outService {
		t.Fatalf("Close 后状态未清理: %+v", *std)
	}

	// Log 的 times=-1 分支 + outService 级别不匹配分支
	std.terminal = false
	std.outFile = false
	std.outService = true
	std.outServiceLevel = []int{3, 4, 5}
	std.Log(2, "utx-nomatch", -1)

	// Log 正常 times 分支（不输出终端/文件）
	std.outService = false
	std.Log(1, "utx-info", 1)
}

func TestUtXLoggerCloseDoesNotReleaseFile(t *testing.T) {
	restore := utXSaveLogger(t)
	dir := t.TempDir() + string(os.PathSeparator)
	SetLogFile(dir, "leak", 3)
	logPath := dir + "leak_" + time.Now().Format("20060102") + ".log"
	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("日志文件未生成: %v", err)
	}

	Close()
	// 缺陷：Close 只改状态，不关闭 outFileWriter，Windows 上文件仍被占用
	if err := os.Remove(logPath); err == nil {
		t.Fatalf("Close 后文件句柄应仍占用（缺陷记录），但删除成功了")
	}

	restore()
	if err := os.Remove(logPath); err != nil {
		t.Fatalf("恢复/关闭句柄后应能删除日志: %v", err)
	}
}

func TestUtXLoggerServiceOutput(t *testing.T) {
	utXSaveLogger(t)
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("启动本地 UDP 失败: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	std.terminal = false
	std.outFile = false
	std.outService = true
	std.outServiceConn = conn
	std.outServiceLevel = []int{3, 4, 5}
	std.appName = "utx-app"
	std.Log(4, "utx-service-msg", -1)
}

// 保证 logger 状态快照恢复逻辑用到的辅助函数不因未使用而编译失败。
var _ = utXSaveLogger

// ---------------------------------------------------------------------------
// TimeoutLock
// ---------------------------------------------------------------------------

func TestUtXTimeoutLockBasic(t *testing.T) {
	tl := NewTimeoutLock(5 * time.Second)
	if err := tl.Lock(); err != nil {
		t.Fatalf("首次 Lock 失败: %v", err)
	}
	if err := tl.Lock(); err == nil {
		t.Fatalf("重复 Lock 应返回错误")
	}
	if tl.TryLock() {
		t.Fatalf("已持有时 TryLock 应返回 false")
	}
	if err := tl.Unlock(); err != nil {
		t.Fatalf("Unlock 失败: %v", err)
	}
	if err := tl.Unlock(); err == nil {
		t.Fatalf("未持锁 Unlock 应返回错误")
	}
	if !tl.TryLock() {
		t.Fatalf("未持锁时 TryLock 应为 true")
	}
	if err := tl.Unlock(); err != nil {
		t.Fatalf("TryLock 后 Unlock 失败: %v", err)
	}
}

func TestUtXTimeoutLockExpired(t *testing.T) {
	tl := NewTimeoutLock(20 * time.Millisecond)
	if err := tl.Lock(); err != nil {
		t.Fatalf("Lock 失败: %v", err)
	}
	time.Sleep(80 * time.Millisecond)

	if err := tl.Lock(); err == nil {
		t.Fatalf("超时后 Lock 应失败")
	}
	if tl.TryLock() {
		t.Fatalf("超时后 TryLock 应为 false")
	}
	if err := tl.Unlock(); err == nil {
		t.Fatalf("超时后 Unlock 应失败")
	}
}

func TestUtXTimeoutLockConcurrent(t *testing.T) {
	tl := NewTimeoutLock(5 * time.Second)
	if err := tl.Lock(); err != nil {
		t.Fatalf("主线程 Lock 失败: %v", err)
	}

	var conflicts int32
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := tl.Lock(); err != nil {
				atomic.AddInt32(&conflicts, 1)
			} else {
				_ = tl.Unlock()
			}
		}()
	}
	wg.Wait()

	if conflicts != 6 {
		t.Fatalf("并发抢占时应全部失败，实际失败数 = %d", conflicts)
	}
	if err := tl.Unlock(); err != nil {
		t.Fatalf("并发后 Unlock 失败: %v", err)
	}
}

// ---------------------------------------------------------------------------
// ValidateXPathPureNative + 内部辅助函数
// ---------------------------------------------------------------------------

func TestUtXValidateXPathPureNative(t *testing.T) {
	validCases := []string{
		"//div[@class='content']",
		"//a[@href='/test' and @name='btn']",
		"//div[@_id='x']",
		"//div[contains(@class, 'x')]",
		"//div[@class='(']",
		"//div[contains('text(')]",
		"   //div[@class=\"a\"]   ",
		"//div[" + strings.Repeat("a", 5000) + "]",
		"//bookstore/book[price>35.00]",
		"//div['@']",
		"//div[@\u4e2d\u6587='x']",
	}
	for _, expr := range validCases {
		t.Run(fmt.Sprintf("valid_%d", len(expr)), func(t *testing.T) {
			ok, err := ValidateXPathPureNative(expr)
			if !ok || err != nil {
				t.Fatalf("ValidateXPathPureNative(%q) = (%v,%v), want (true,nil)", expr, ok, err)
			}
		})
	}

	invalidCases := []struct {
		name string
		expr string
	}{
		{"empty", ""},
		{"spaces", "   "},
		{"unclosed_bracket", "//div["},
		{"extra_closing", "//div]"},
		{"bracket_mismatch", "//div[)"},
		{"bracket_mismatch2", "//div[(])]"},
		{"unclosed_single_quote", "//div[@class='test]"},
		{"unclosed_double_quote", "//div[@class=\"test]"},
		{"at_without_name", "//div[@]"},
		{"attr_numeric_first", "//div[@123='x']"},
		{"empty_brackets", "//div[]"},
		{"empty_parens", "//div()"},
		{"empty_braces", "//div{}"},
		{"spaced_empty_square", "//div[ ]"},
		{"spaced_empty_parens", "//div[contains( )]"},
		{"keyword_no_args", "ancestor::"},
		{"keyword_text_parens", "//div[text()]"},
		// 缺陷：转义引号未被正确跳过（注释声称支持 'it\'s'）
		{"escaped_quote", `//div[@class='it\'s']`},
	}
	for _, c := range invalidCases {
		t.Run(c.name, func(t *testing.T) {
			ok, err := ValidateXPathPureNative(c.expr)
			if ok || err == nil {
				t.Fatalf("ValidateXPathPureNative(%q) = (%v,%v), want invalid+error", c.expr, ok, err)
			}
			// 空表达式分支的错误信息不带 [xpath检查] 前缀（其余分支都有）
			if strings.TrimSpace(c.expr) != "" && !strings.Contains(err.Error(), "xpath检查") {
				t.Fatalf("错误信息缺少前缀: %v", err)
			}
		})
	}
}

func TestUtXInQuote(t *testing.T) {
	if inQuote("abc", -1) {
		t.Fatalf("inQuote(-1) 应为 false")
	}
	if inQuote("abc", 99) {
		t.Fatalf("inQuote(越界) 应为 false")
	}
	if inQuote("abc", 0) {
		t.Fatalf("inQuote 普通字符应为 false")
	}
	if !inQuote("'abc'", 2) {
		t.Fatalf("inQuote 引号内应为 true")
	}
	if inQuote("'abc'", 0) {
		t.Fatalf("inQuote 起始引号位置应为 false")
	}
	if !inQuote(`'a\'b'`, 3) {
		t.Fatalf("inQuote 转义引号位置应仍在引号内（该函数用普通 for 循环可正确跳过）")
	}
}
