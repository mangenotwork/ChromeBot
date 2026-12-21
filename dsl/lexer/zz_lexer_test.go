package lexer

// 本文件为 dsl/lexer 的补充白盒测试（符号前缀 lexX），只新增测试，不改产品代码。
// 所有断言均按 lexer.go 的“当前真实行为”书写；发现与合理预期不符处用 // BUG: 标注，
// 并记录到 _coverage/findings/dsl_syntax.md。

import (
	"strings"
	"testing"
	"time"
	"unicode"
)

type lexXWant struct {
	typ TokenType
	lit string
}

// lexXCheckAll 逐 token 断言 Type/Literal；want 的最后一项若为 EOF，则不再读取。
func lexXCheckAll(t *testing.T, input string, want []lexXWant) {
	t.Helper()
	l := New(input)
	for i, w := range want {
		got := l.NextToken()
		if got.Type != w.typ || got.Literal != w.lit {
			t.Fatalf("input=%q token[%d]: 期望 Type=%v Literal=%q，实际 Type=%v Literal=%q",
				input, i, w.typ, w.lit, got.Type, got.Literal)
		}
	}
	if len(want) == 0 || want[len(want)-1].typ != TokenEOF {
		extra := l.NextToken()
		if extra.Type != TokenEOF {
			t.Fatalf("input=%q: 期望在 %d 个 token 后结束，实际多出 Type=%v Literal=%q",
				input, len(want), extra.Type, extra.Literal)
		}
	}
}

// lexXCheckOne 断言“单个 token + EOF”。
func lexXCheckOne(t *testing.T, input string, typ TokenType, lit string) {
	t.Helper()
	lexXCheckAll(t, input, []lexXWant{{typ, lit}, {TokenEOF, ""}})
}

func lexXCheckPos(t *testing.T, input string, want []Token) {
	t.Helper()
	l := New(input)
	for i, w := range want {
		got := l.NextToken()
		if got.Type != w.Type || got.Literal != w.Literal || got.Line != w.Line || got.Column != w.Column {
			t.Fatalf("input=%q token[%d]: 期望 {Type:%v Literal:%q Line:%d Column:%d}，实际 {Type:%v Literal:%q Line:%d Column:%d}",
				input, i, w.Type, w.Literal, w.Line, w.Column,
				got.Type, got.Literal, got.Line, got.Column)
		}
	}
}

// lexXPanics 执行 f 并返回 recover 到的 panic 值（无 panic 返回 nil）。
func lexXPanics(f func()) (recovered interface{}) {
	defer func() { recovered = recover() }()
	f()
	return nil
}

// lexXWithTimeout 在独立 goroutine 中执行 f，超过 timeout 即判定“疑似死循环”并失败。
// 用于词法器对可疑输入（多字节字符、引号混排）的防挂起验证。
func lexXWithTimeout(t *testing.T, name string, timeout time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		f()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatalf("%s: 执行超过 %s，疑似死循环", name, timeout)
	}
}

// lexXTokensNoHang 在独立 goroutine 中把 input 全部扫描为 token，带超时与 token 上限，
// 用于确保可疑输入不会让词法器挂起（返回的最后一个 token 为 EOF）。
func lexXTokensNoHang(t *testing.T, input string, timeout time.Duration, limit int) []Token {
	t.Helper()
	type result struct {
		toks     []Token
		overflow bool
	}
	ch := make(chan result, 1)
	go func() {
		l := New(input)
		toks := make([]Token, 0, 16)
		overflow := false
		for {
			tok := l.NextToken()
			toks = append(toks, tok)
			if tok.Type == TokenEOF {
				break
			}
			if len(toks) >= limit {
				overflow = true
				break
			}
		}
		ch <- result{toks: toks, overflow: overflow}
	}()
	select {
	case r := <-ch:
		if r.overflow {
			t.Fatalf("input=%q: token 数超过上限 %d，疑似死循环", input, limit)
		}
		return r.toks
	case <-time.After(timeout):
		t.Fatalf("input=%q: 词法分析超过 %s，疑似死循环", input, timeout)
		return nil
	}
}

// TestLexXNoHangOnTrickyInputs 覆盖多字节字符与引号混排等可疑输入的防挂起验证。
func TestLexXNoHangOnTrickyInputs(t *testing.T) {
	inputs := []string{
		"\"it's here\"", "'a\"b'", "`a'b`", "`a\"b`",
		`"abc`, "`abc", "'abc", `"a\`, `"a\q`, `"a\"`,
		"\u4e2d", "\u4e2d\u6587", "\u4e2d \u6587",
		"\u4e2d'\"`", "\u4e2d\u6587 = 1",
		"\"\u4e2d\u6587 it's\"", "'\u4e2d\u6587 \"x\"'",
		"\"", "'", "`", "\"\"", "''", "``", "\"\"\"\"",
		"//\u4e2d\u6587", "#\u4e2d\u6587",
	}
	for _, input := range inputs {
		toks := lexXTokensNoHang(t, input, 5*time.Second, 500)
		if len(toks) == 0 || toks[len(toks)-1].Type != TokenEOF {
			t.Fatalf("input=%q: 扫描未以 EOF 结束，实际 %d 个 token", input, len(toks))
		}
	}
}

func TestLexXTokenTypeStringAll(t *testing.T) {
	want := map[TokenType]string{
		TokenIllegal:   "ILLEGAL",
		TokenEOF:       "EOF",
		TokenIdent:     "IDENT",
		TokenInt:       "INT",
		TokenFloat:     "FLOAT",
		TokenString:    "STRING",
		TokenBool:      "BOOL",
		TokenAssign:    "=",
		TokenPlus:      "+",
		TokenMinus:     "-",
		TokenAsterisk:  "*",
		TokenSlash:     "/",
		TokenMod:       "%",
		TokenEQ:        "==",
		TokenNE:        "!=",
		TokenLT:        "<",
		TokenLE:        "<=",
		TokenGT:        ">",
		TokenGE:        ">=",
		TokenAnd:       "&&",
		TokenOr:        "||",
		TokenNot:       "!",
		TokenInc:       "++",
		TokenDec:       "--",
		TokenComma:     ",",
		TokenSemicolon: ";",
		TokenColon:     ":",
		TokenLParen:    "(",
		TokenRParen:    ")",
		TokenLBrace:    "{",
		TokenRBrace:    "}",
		TokenLBracket:  "[",
		TokenRBracket:  "]",
		TokenDot:       ".",
		TokenVar:       "var",
		TokenIf:        "if",
		TokenElse:      "else",
		TokenElif:      "elif",
		TokenSwitch:    "switch",
		TokenCase:      "case",
		TokenDefault:   "default",
		TokenWhile:     "while",
		TokenReturn:    "return",
		TokenTrue:      "true",
		TokenFalse:     "false",
		TokenBreak:     "break",
		TokenContinue:  "continue",
		TokenFor:       "for",
		TokenIn:        "in",
		TokenChrome:    "chrome",
		TokenHttp:      "http",
		TokenHost:      "host",
	}
	if len(want) != 52 {
		t.Fatalf("TokenType 常量应为 52 个，表驱动覆盖了 %d 个", len(want))
	}
	if len(tokenTypeStrings) != 52 {
		t.Errorf("tokenTypeStrings 映射项应为 52，实际 %d", len(tokenTypeStrings))
	}
	for typ, str := range want {
		if got := typ.String(); got != str {
			t.Errorf("TokenType(%d).String(): 期望 %q，实际 %q", int(typ), str, got)
		}
	}
	// 越界值走 "UNKNOWN" 分支
	for _, typ := range []TokenType{-1, TokenHost + 1, 999} {
		if got := typ.String(); got != "UNKNOWN" {
			t.Errorf("TokenType(%d).String(): 期望 \"UNKNOWN\"，实际 %q", int(typ), got)
		}
	}
}

func TestLexXNextTokenKeywordsAll(t *testing.T) {
	cases := []struct {
		input string
		typ   TokenType
		lit   string
	}{
		{"var", TokenVar, "var"},
		{"if", TokenIf, "if"},
		{"else", TokenElse, "else"},
		{"elif", TokenElif, "elif"},
		{"switch", TokenSwitch, "switch"},
		{"case", TokenCase, "case"},
		{"default", TokenDefault, "default"},
		{"while", TokenWhile, "while"},
		{"return", TokenReturn, "return"},
		{"true", TokenTrue, "true"},
		{"false", TokenFalse, "false"},
		{"break", TokenBreak, "break"},
		{"continue", TokenContinue, "continue"},
		{"for", TokenFor, "for"},
		{"in", TokenIn, "in"},
		{"chrome", TokenChrome, "chrome"},
		{"http", TokenHttp, "http"},
		{"host", TokenHost, "host"},
		// 前缀/后缀不是关键字
		{"varx", TokenIdent, "varx"},
		{"xvar", TokenIdent, "xvar"},
		{"switcher", TokenIdent, "switcher"},
		{"In", TokenIdent, "In"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			lexXCheckOne(t, c.input, c.typ, c.lit)
		})
	}

	// 全部关键字连写，验证按空格分隔的连续识别
	input := "var if else elif switch case default while return true false break continue for in chrome http host"
	var want []lexXWant
	for _, c := range cases[:18] {
		want = append(want, lexXWant{c.typ, c.lit})
	}
	want = append(want, lexXWant{TokenEOF, ""})
	lexXCheckAll(t, input, want)
}

func TestLexXNextTokenOperatorsAll(t *testing.T) {
	cases := []struct {
		input string
		typ   TokenType
		lit   string
	}{
		{"=", TokenAssign, "="},
		{"==", TokenEQ, "=="},
		{"+", TokenPlus, "+"},
		{"++", TokenInc, "++"},
		{"-", TokenMinus, "-"},
		{"--", TokenDec, "--"},
		{"*", TokenAsterisk, "*"},
		{"/", TokenSlash, "/"},
		{"%", TokenMod, "%"},
		{"!", TokenNot, "!"},
		{"!=", TokenNE, "!="},
		{"<", TokenLT, "<"},
		{"<=", TokenLE, "<="},
		{">", TokenGT, ">"},
		{">=", TokenGE, ">="},
		{"&&", TokenAnd, "&&"},
		{"||", TokenOr, "||"},
		{",", TokenComma, ","},
		{";", TokenSemicolon, ";"},
		{":", TokenColon, ":"},
		{"(", TokenLParen, "("},
		{")", TokenRParen, ")"},
		{"{", TokenLBrace, "{"},
		{"}", TokenRBrace, "}"},
		{"[", TokenLBracket, "["},
		{"]", TokenRBracket, "]"},
		{".", TokenDot, "."},
		// 单个 & / | 不是合法运算符
		{"&", TokenIllegal, "&"},
		{"|", TokenIllegal, "|"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			lexXCheckOne(t, c.input, c.typ, c.lit)
		})
	}

	// 组合：`&&` 后紧跟单个 &，`||` 后紧跟单个 |
	lexXCheckAll(t, "&&&", []lexXWant{{TokenAnd, "&&"}, {TokenIllegal, "&"}, {TokenEOF, ""}})
	lexXCheckAll(t, "|||", []lexXWant{{TokenOr, "||"}, {TokenIllegal, "|"}, {TokenEOF, ""}})
	// 全运算符连续串（空格分隔）一次性覆盖所有分支
	input := "= == + ++ - -- * / % ! != < <= > >= && || , ; : ( ) { } [ ] ."
	want := []lexXWant{
		{TokenAssign, "="}, {TokenEQ, "=="}, {TokenPlus, "+"}, {TokenInc, "++"},
		{TokenMinus, "-"}, {TokenDec, "--"}, {TokenAsterisk, "*"}, {TokenSlash, "/"},
		{TokenMod, "%"}, {TokenNot, "!"}, {TokenNE, "!="}, {TokenLT, "<"}, {TokenLE, "<="},
		{TokenGT, ">"}, {TokenGE, ">="}, {TokenAnd, "&&"}, {TokenOr, "||"},
		{TokenComma, ","}, {TokenSemicolon, ";"}, {TokenColon, ":"},
		{TokenLParen, "("}, {TokenRParen, ")"}, {TokenLBrace, "{"}, {TokenRBrace, "}"},
		{TokenLBracket, "["}, {TokenRBracket, "]"}, {TokenDot, "."},
		{TokenEOF, ""},
	}
	lexXCheckAll(t, input, want)
}

func TestLexXNextTokenNumbers(t *testing.T) {
	cases := []struct {
		input string
		want  []lexXWant
	}{
		{"0", []lexXWant{{TokenInt, "0"}, {TokenEOF, ""}}},
		{"00", []lexXWant{{TokenInt, "00"}, {TokenEOF, ""}}},   // 前导零原样保留
		{"007", []lexXWant{{TokenInt, "007"}, {TokenEOF, ""}}}, // 前导零原样保留
		{"1234567890", []lexXWant{{TokenInt, "1234567890"}, {TokenEOF, ""}}},
		// BUG: 以数字开头的浮点字面量一律被标成 TokenInt（Literal 仍含小数点），
		// TokenFloat 只出现在以 '.' 开头的字面量（见下方 .5 / .3）。
		{"3.14", []lexXWant{{TokenInt, "3.14"}, {TokenEOF, ""}}},
		{"0.0", []lexXWant{{TokenInt, "0.0"}, {TokenEOF, ""}}},
		{"00.5", []lexXWant{{TokenInt, "00.5"}, {TokenEOF, ""}}},
		{"1.", []lexXWant{{TokenInt, "1."}, {TokenEOF, ""}}},   // 尾随小数点也是 INT
		{".5", []lexXWant{{TokenFloat, ".5"}, {TokenEOF, ""}}}, // 无前导零才算 FLOAT
		{"-5", []lexXWant{{TokenMinus, "-"}, {TokenInt, "5"}, {TokenEOF, ""}}},
		{"-3.5", []lexXWant{{TokenMinus, "-"}, {TokenInt, "3.5"}, {TokenEOF, ""}}},
		{"1.2abc", []lexXWant{{TokenInt, "1.2"}, {TokenIdent, "abc"}, {TokenEOF, ""}}},
		{"1.2.3", []lexXWant{{TokenInt, "1.2"}, {TokenFloat, ".3"}, {TokenEOF, ""}}},
		{".abc", []lexXWant{{TokenDot, "."}, {TokenIdent, "abc"}, {TokenEOF, ""}}},
		{"..", []lexXWant{{TokenDot, "."}, {TokenDot, "."}, {TokenEOF, ""}}},
		{"1_000", []lexXWant{{TokenInt, "1"}, {TokenIdent, "_000"}, {TokenEOF, ""}}},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			lexXCheckAll(t, c.input, c.want)
		})
	}
}

func TestLexXNextTokenStrings(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []lexXWant
	}{
		{"empty double", `""`, []lexXWant{{TokenString, ""}, {TokenEOF, ""}}},
		{"double", `"abc"`, []lexXWant{{TokenString, "abc"}, {TokenEOF, ""}}},
		{"single", `'abc'`, []lexXWant{{TokenString, "abc"}, {TokenEOF, ""}}},
		{"backtick", "`abc`", []lexXWant{{TokenString, "abc"}, {TokenEOF, ""}}},
		{"escape quote", `"a\"b"`, []lexXWant{{TokenString, `a"b`}, {TokenEOF, ""}}},
		{"escape tab", `'a\tb'`, []lexXWant{{TokenString, "a\tb"}, {TokenEOF, ""}}},
		{"escape newline", `"a\nb"`, []lexXWant{{TokenString, "a\nb"}, {TokenEOF, ""}}},
		{"escape backslash", `"a\\b"`, []lexXWant{{TokenString, `a\b`}, {TokenEOF, ""}}},
		{"escape nul", `"a\0b"`, []lexXWant{{TokenString, "a\x00b"}, {TokenEOF, ""}}},
		{"unknown escape", `"a\qb"`, []lexXWant{{TokenString, `a\qb`}, {TokenEOF, ""}}},
		{"real newline in string", "\"a\nb\"", []lexXWant{{TokenString, "a\nb"}, {TokenEOF, ""}}},
		{"unterminated", `"abc`, []lexXWant{{TokenString, "abc"}, {TokenEOF, ""}}},
		// 未闭合字符串仍不做转义还原（见 findings 的 P2 条目，未在本次 P0/P1 修复范围内）
		{"unterminated with escape", `"a\nb`, []lexXWant{{TokenString, `a\nb`}, {TokenEOF, ""}}},
		// 修复后：只有与起始引号同类型的引号才结束字符串，单引号不再截断双引号串
		{"apostrophe inside double quotes", `"it's here"`, []lexXWant{{TokenString, "it's here"}, {TokenEOF, ""}}},
		{"apostrophe inside double quotes short", `"don't"`, []lexXWant{{TokenString, "don't"}, {TokenEOF, ""}}},
		{"double quote inside single quotes", `'a "b" c'`, []lexXWant{{TokenString, `a "b" c`}, {TokenEOF, ""}}},
		{"apostrophes inside backticks", "`//*[@id='a'] and \"b\"`", []lexXWant{{TokenString, `//*[@id='a'] and "b"`}, {TokenEOF, ""}}},
		// 修复后：\'、\"、\` 分别还原为对应的引号字符
		{"escaped single quote", `'a\'b'`, []lexXWant{{TokenString, `a'b`}, {TokenEOF, ""}}},
		{"escaped single quote in double quotes", `"it\'s"`, []lexXWant{{TokenString, `it's`}, {TokenEOF, ""}}},
		{"escaped double quote in single quotes", `'a\"b'`, []lexXWant{{TokenString, `a"b`}, {TokenEOF, ""}}},
		{"string with slashes", `"http://x/y"`, []lexXWant{{TokenString, "http://x/y"}, {TokenEOF, ""}}},
		{"adjacent strings", `"a" "b"`, []lexXWant{{TokenString, "a"}, {TokenString, "b"}, {TokenEOF, ""}}},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			lexXCheckAll(t, c.input, c.want)
		})
	}
}

func TestLexXNextTokenComments(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []lexXWant
	}{
		{"line comment", "// c\nx", []lexXWant{{TokenIdent, "x"}, {TokenEOF, ""}}},
		{"hash comment", "# c\nx", []lexXWant{{TokenIdent, "x"}, {TokenEOF, ""}}},
		{"comment at eof", "//c", []lexXWant{{TokenEOF, ""}}},
		{"hash comment at eof", "#c", []lexXWant{{TokenEOF, ""}}},
		{"comment between tokens", "a//c\nb", []lexXWant{{TokenIdent, "a"}, {TokenIdent, "b"}, {TokenEOF, ""}}},
		{"comment with chinese", "// \u4e2d\u6587\nx", []lexXWant{{TokenIdent, "x"}, {TokenEOF, ""}}},
		// BUG: 实现只支持 // 与 #，不支持 /* ... */ 块注释
		{"block comment is not comment", "/* c */", []lexXWant{
			{TokenSlash, "/"}, {TokenAsterisk, "*"}, {TokenIdent, "c"}, {TokenAsterisk, "*"}, {TokenSlash, "/"}, {TokenEOF, ""},
		}},
		{"multiline block comment still not comment", "/* a\nb */", []lexXWant{
			{TokenSlash, "/"}, {TokenAsterisk, "*"}, {TokenIdent, "a"}, {TokenIdent, "b"},
			{TokenAsterisk, "*"}, {TokenSlash, "/"}, {TokenEOF, ""},
		}},
		{"unterminated block comment", "/* a", []lexXWant{
			{TokenSlash, "/"}, {TokenAsterisk, "*"}, {TokenIdent, "a"}, {TokenEOF, ""},
		}},
		{"slash as operator", "a / b", []lexXWant{{TokenIdent, "a"}, {TokenSlash, "/"}, {TokenIdent, "b"}, {TokenEOF, ""}}},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			lexXCheckAll(t, c.input, c.want)
		})
	}
}

func TestLexXNextTokenIllegalChars(t *testing.T) {
	cases := []struct {
		input string
		typ   TokenType
		lit   string
	}{
		{"@", TokenIllegal, "@"},
		{"$", TokenIllegal, "$"},
		{"^", TokenIllegal, "^"},
		{"~", TokenIllegal, "~"},
		{"?", TokenIllegal, "?"},
		{"\\", TokenIllegal, "\\"},
		{"'", TokenString, ""}, // 单引号会被当作字符串开始，而不是非法字符
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			lexXCheckOne(t, c.input, c.typ, c.lit)
		})
	}

	lexXCheckAll(t, "@ $ ^ ~ ?", []lexXWant{
		{TokenIllegal, "@"}, {TokenIllegal, "$"}, {TokenIllegal, "^"}, {TokenIllegal, "~"}, {TokenIllegal, "?"}, {TokenEOF, ""},
	})
}

func TestLexXNextTokenPositions(t *testing.T) {
	input := "var x = 10\nif x {\n  y = 2\n}"
	lexXCheckPos(t, input, []Token{
		{Type: TokenVar, Literal: "var", Line: 1, Column: 1},
		{Type: TokenIdent, Literal: "x", Line: 1, Column: 5},
		{Type: TokenAssign, Literal: "=", Line: 1, Column: 7},
		{Type: TokenInt, Literal: "10", Line: 1, Column: 9},
		{Type: TokenIf, Literal: "if", Line: 2, Column: 1},
		{Type: TokenIdent, Literal: "x", Line: 2, Column: 4},
		{Type: TokenLBrace, Literal: "{", Line: 2, Column: 6},
		{Type: TokenIdent, Literal: "y", Line: 3, Column: 3},
		{Type: TokenAssign, Literal: "=", Line: 3, Column: 5},
		{Type: TokenInt, Literal: "2", Line: 3, Column: 7},
		{Type: TokenRBrace, Literal: "}", Line: 4, Column: 1},
		{Type: TokenEOF, Literal: "", Line: 4, Column: 2},
	})

	// 浮点与连续行的精确位置
	input2 := "var y = 2.5\nvar z=0"
	lexXCheckPos(t, input2, []Token{
		{Type: TokenVar, Literal: "var", Line: 1, Column: 1},
		{Type: TokenIdent, Literal: "y", Line: 1, Column: 5},
		{Type: TokenAssign, Literal: "=", Line: 1, Column: 7},
		{Type: TokenInt, Literal: "2.5", Line: 1, Column: 9}, // BUG: 数字开头的浮点字面量被标为 INT
		{Type: TokenVar, Literal: "var", Line: 2, Column: 1},
		{Type: TokenIdent, Literal: "z", Line: 2, Column: 5},
		{Type: TokenAssign, Literal: "=", Line: 2, Column: 6},
		{Type: TokenInt, Literal: "0", Line: 2, Column: 7},
		{Type: TokenEOF, Literal: "", Line: 2, Column: 8},
	})
}

func TestLexXNextTokenWhitespaceAndCRLF(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []lexXWant
	}{
		{"spaces and tabs", "  \t x\t y", []lexXWant{{TokenIdent, "x"}, {TokenIdent, "y"}, {TokenEOF, ""}}},
		{"newlines", "\n\n x", []lexXWant{{TokenIdent, "x"}, {TokenEOF, ""}}},
		{"crlf", "\r\nx", []lexXWant{{TokenIdent, "x"}, {TokenEOF, ""}}},
		{"cr only", "\rx", []lexXWant{{TokenIdent, "x"}, {TokenEOF, ""}}},
		{"only spaces", "   ", []lexXWant{{TokenEOF, ""}}},
		{"empty input", "", []lexXWant{{TokenEOF, ""}}},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			lexXCheckAll(t, c.input, c.want)
		})
	}

	// CRLF 之后 token 行号为 2、列号为 1
	lexXCheckPos(t, "\r\nx", []Token{{Type: TokenIdent, Literal: "x", Line: 2, Column: 1}})
	lexXCheckPos(t, "  \t\r\n  x", []Token{{Type: TokenIdent, Literal: "x", Line: 2, Column: 3}})
}

func TestLexXRepeatedEOF(t *testing.T) {
	l := New("")
	// BUG(轻微): 每次 NextToken 在 EOF 处仍会 readChar，导致列号持续增长
	wantCols := []int{1, 2, 3}
	for i, col := range wantCols {
		tok := l.NextToken()
		if tok.Type != TokenEOF {
			t.Fatalf("第 %d 次 EOF: 期望 TokenEOF，实际 %v", i+1, tok.Type)
		}
		if tok.Literal != "" {
			t.Fatalf("第 %d 次 EOF: 期望空 Literal，实际 %q", i+1, tok.Literal)
		}
		if tok.Line != 1 || tok.Column != col {
			t.Fatalf("第 %d 次 EOF: 期望 Line=1 Column=%d，实际 Line=%d Column=%d", i+1, col, tok.Line, tok.Column)
		}
	}
	// 有内容输入，EOF 只应出现一次后继续返回 EOF
	l2 := New("a")
	tok := l2.NextToken()
	if tok.Type != TokenIdent || tok.Literal != "a" {
		t.Fatalf("期望 IDENT a，实际 %v %q", tok.Type, tok.Literal)
	}
	for i := 0; i < 2; i++ {
		if eof := l2.NextToken(); eof.Type != TokenEOF || eof.Literal != "" {
			t.Fatalf("连续 EOF 第 %d 次: 实际 %v %q", i+1, eof.Type, eof.Literal)
		}
	}
}

func TestLexXChineseIdentifier(t *testing.T) {
	// 修复后：readChar 按 UTF-8 解码，中文/Unicode 字母是完整标识符，不再按字节拆碎。
	// 说明：DSL 文档把变量名写成 ASCII 字母数字下划线，此修复按“Unicode 字母也合法”扩展，
	// 是文档的超集（ASCII 标识符行为不变）。
	lexXWithTimeout(t, "中文标识符", 5*time.Second, func() {
		// 单个汉字：中 = E4 B8 AD，修复前会被拆成 IDENT \xe4 + ILLEGAL + ILLEGAL
		l := New("\u4e2d")
		tok0 := l.NextToken()
		if tok0.Type != TokenIdent || tok0.Literal != "\u4e2d" {
			t.Fatalf("中文标识符: 期望 IDENT %q，实际 %v %q", "\u4e2d", tok0.Type, tok0.Literal)
		}
		if tok0.Line != 1 || tok0.Column != 1 {
			t.Fatalf("中文标识符位置: 期望 Line=1 Column=1，实际 Line=%d Column=%d", tok0.Line, tok0.Column)
		}
		if eof := l.NextToken(); eof.Type != TokenEOF {
			t.Fatalf("中文标识符后期望 EOF，实际 %v %q", eof.Type, eof.Literal)
		}

		// 两个汉字必须是一个 IDENT，而不是被拆成两个“字节标识符”
		l2 := New("\u4e2d\u6587")
		tok := l2.NextToken()
		if tok.Type != TokenIdent || tok.Literal != "\u4e2d\u6587" {
			t.Fatalf("两个汉字: 期望 IDENT %q，实际 %v %q", "\u4e2d\u6587", tok.Type, tok.Literal)
		}
		if eof := l2.NextToken(); eof.Type != TokenEOF {
			t.Fatalf("两个汉字后期望 EOF，实际 %v %q", eof.Type, eof.Literal)
		}

		// 中英混排、数字、下划线都属同一标识符
		lexXCheckAll(t, "\u53d8\u91cf1_\u4e2dabc", []lexXWant{
			{TokenIdent, "\u53d8\u91cf1_\u4e2dabc"}, {TokenEOF, ""},
		})

		// 关键字与中文标识符混用
		lexXCheckAll(t, "var \u53d8\u91cf = 1", []lexXWant{
			{TokenVar, "var"}, {TokenIdent, "\u53d8\u91cf"}, {TokenAssign, "="}, {TokenInt, "1"}, {TokenEOF, ""},
		})
	})

	// 位置按字符（rune）计数：中(col1) 空格(col2) 文(col3)
	lexXCheckPos(t, "\u4e2d \u6587", []Token{
		{Type: TokenIdent, Literal: "\u4e2d", Line: 1, Column: 1},
		{Type: TokenIdent, Literal: "\u6587", Line: 1, Column: 3},
	})

	// 德语变音字母 ä 也是 Unicode 字母
	lexXCheckOne(t, "\u00e4", TokenIdent, "\u00e4")

	// isLetter 本身按 rune 判定 Unicode 字母
	if !isLetter('\u4e2d') || !isLetter('\u00e4') {
		t.Errorf("isLetter 应接受 Unicode 字母（'中'/'ä'）")
	}
	// 非字母的多字节字符（中文句号 U+3002 是标点）不应进入标识符
	if isLetter('\u3002') {
		t.Errorf("isLetter('。') 期望 false")
	}
	if got := New("\u3002").NextToken(); got.Type != TokenIllegal {
		t.Errorf("多字节标点期望 ILLEGAL，实际 %v %q", got.Type, got.Literal)
	}
}

func TestLexXPeekChar(t *testing.T) {
	if got := New("").peekChar(); got != 0 {
		t.Errorf("空输入 peekChar: 期望 0，实际 %q", got)
	}
	if got := New("a").peekChar(); got != 0 {
		t.Errorf("单字符输入 peekChar: 期望 0，实际 %q", got)
	}
	if got := New("ab").peekChar(); got != 'b' {
		t.Errorf("ab peekChar: 期望 'b'，实际 %q", got)
	}
	if got := New("a\nb").peekChar(); got != '\n' {
		t.Errorf("a\\nb peekChar: 期望 '\\n'，实际 %q", got)
	}
	// peekChar 不改变位置：连续两次结果相同
	l := New("xy")
	if l.peekChar() != 'y' || l.peekChar() != 'y' {
		t.Errorf("peekChar 不应改变位置: %q %q", l.peekChar(), l.peekChar())
	}
	// peekChar 也按 UTF-8 解码：多字节字符后面才是被前瞻的 rune
	if got := New("\u4e2dX").peekChar(); got != 'X' {
		t.Errorf("中X peekChar: 期望 'X'，实际 %q", got)
	}
	if got := New("\u4e2d").peekChar(); got != 0 {
		t.Errorf("单汉字输入 peekChar: 期望 0，实际 %q", got)
	}
}

func TestLexXReadNumberDirect(t *testing.T) {
	cases := []struct {
		input   string
		want    string
		wantCh  rune
		wantPos int
	}{
		{"123", "123", 0, 3},
		{"12abc", "12", 'a', 2},
		{"12.34", "12.34", 0, 5},
		{"12.", "12.", 0, 3},
		{"12.34.56", "12.34", '.', 5},
		{"", "", 0, 0},
		{".5", ".5", 0, 2},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			l := New(c.input)
			got := l.readNumber()
			if got != c.want {
				t.Fatalf("readNumber(%q): 期望 %q，实际 %q", c.input, c.want, got)
			}
			if l.ch != c.wantCh {
				t.Fatalf("readNumber(%q) 后 ch: 期望 %q，实际 %q", c.input, c.wantCh, l.ch)
			}
			if l.position != c.wantPos {
				t.Fatalf("readNumber(%q) 后 position: 期望 %d，实际 %d", c.input, c.wantPos, l.position)
			}
		})
	}
}

func TestLexXReadFloatDirect(t *testing.T) {
	// readFloat 是未被 NextToken 调用的死代码，但按要求直接单测。
	cases := []struct {
		input string
		want  string
	}{
		{".75", "0.75"}, // 仅前导小数点分支工作正常
		{"42", "42"},    // 纯整数
		{"3.14", "3"},   // BUG: 丢掉小数部分，只返回整数段（且未消费 '.'）
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			l := New(c.input)
			got := l.readFloat()
			if got != c.want {
				t.Fatalf("readFloat(%q): 期望 %q，实际 %q", c.input, c.want, got)
			}
		})
	}

	// BUG: 输入无任何数字时 readFloat 对 number[0] 越界 panic（死代码，无调用方）
	for _, input := range []string{"", "abc", " ."} {
		input := input
		t.Run("panic_"+input, func(t *testing.T) {
			l := New(input)
			if rec := lexXPanics(func() { l.readFloat() }); rec == nil {
				t.Fatalf("readFloat(%q) 期望 panic（number[0] 越界），实际未 panic", input)
			} else {
				t.Logf("readFloat(%q) panic: %v", input, rec)
			}
		})
	}
}

func TestLexXReadStringDirect(t *testing.T) {
	cases := []struct {
		input      string
		want       string
		wantCh     rune
		wantEndPos int
	}{
		{`"abc"`, "abc", '"', 4},
		{"`abc`", "abc", '`', 4},
		{`'abc'`, "abc", '\'', 4},
		{`"a\"b"`, `a"b`, '"', 5},
		{`"abc`, "abc", 0, 4},
		{`""`, "", '"', 1},
		// 起始引号类型决定结束符：双引号串内的单引号不截断
		{`"it's"`, "it's", '"', 5},
		// 反引号串内可含单/双引号（文档中的 xpath 写法）
		{"`//*[@id='a']`", `//*[@id='a']`, '`', 13},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			l := New(c.input)
			got := l.readString()
			if got != c.want {
				t.Fatalf("readString(%q): 期望 %q，实际 %q", c.input, c.want, got)
			}
			if l.ch != c.wantCh {
				t.Fatalf("readString(%q) 后 ch: 期望 %q，实际 %q", c.input, c.wantCh, l.ch)
			}
			if l.position != c.wantEndPos {
				t.Fatalf("readString(%q) 后 position: 期望 %d，实际 %d", c.input, c.wantEndPos, l.position)
			}
		})
	}
}

func TestLexXUnescapeString(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"plain", "abc", "abc"},
		{"empty", "", ""},
		{"backslash", `a\\b`, `a\b`},
		{"double quote", `a\"b`, `a"b`},
		// 修复后：每种转义还原成对应的引号字符，不再统一变成双引号
		{"single quote", `a\'b`, `a'b`},
		{"backtick", "a\\`b", "a`b"},
		{"double quote then single quote", `a\"b\'c`, `a"b'c`},
		{"newline", `a\nb`, "a\nb"},
		{"tab", `a\tb`, "a\tb"},
		{"carriage return", `a\rb`, "a\rb"},
		{"nul", `a\0b`, "a\x00b"},
		{"unknown escape", `a\qb`, `a\qb`},
		{"unknown digit escape", `a\1b`, `a\1b`},
		{"double backslash then n", `a\\nb`, `a\nb`},
		{"trailing backslash", `ab\`, `ab\`},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if got := unescapeString(c.input); got != c.want {
				t.Fatalf("unescapeString(%q): 期望 %q，实际 %q", c.input, c.want, got)
			}
		})
	}
}

func TestLexXLookupIdent(t *testing.T) {
	cases := []struct {
		ident string
		want  TokenType
	}{
		{"var", TokenVar}, {"if", TokenIf}, {"else", TokenElse}, {"elif", TokenElif},
		{"switch", TokenSwitch}, {"case", TokenCase}, {"default", TokenDefault},
		{"while", TokenWhile}, {"return", TokenReturn}, {"true", TokenTrue},
		{"false", TokenFalse}, {"break", TokenBreak}, {"continue", TokenContinue},
		{"for", TokenFor}, {"in", TokenIn}, {"chrome", TokenChrome},
		{"http", TokenHttp}, {"host", TokenHost},
		{"", TokenIdent}, {"foo", TokenIdent}, {"VAR", TokenIdent},
		{"var1", TokenIdent}, {"_in", TokenIdent}, {"true1", TokenIdent},
	}
	for _, c := range cases {
		c := c
		t.Run(c.ident, func(t *testing.T) {
			l := New("")
			if got := l.lookupIdent(c.ident); got != c.want {
				t.Fatalf("lookupIdent(%q): 期望 %v，实际 %v", c.ident, c.want, got)
			}
			// 静态查表与实例无关，直接用零值 Lexer 也可
			var zero Lexer
			if got := zero.lookupIdent(c.ident); got != c.want {
				t.Fatalf("zero lookupIdent(%q): 期望 %v，实际 %v", c.ident, c.want, got)
			}
		})
	}
}

func TestLexXReadIdentifierDirect(t *testing.T) {
	cases := []struct {
		input   string
		want    string
		wantCh  rune
		wantPos int
	}{
		{"abc123_x", "abc123_x", 0, 8},
		{"abc def", "abc", ' ', 3},
		{"_var", "_var", 0, 4},
		// 修复后：标识符只由字母/数字/下划线组成，引号直接终止
		{"abc\"x y\"def", "abc", '"', 3},
		{"abc\"x\\\"y\"def", "abc", '"', 3},
		{"abc'x'y", "abc", '\'', 3},
		{"\u4e2d\u6587abc", "\u4e2d\u6587abc", 0, 9},
		{"", "", 0, 0},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			l := New(c.input)
			got := l.readIdentifier()
			if got != c.want {
				t.Fatalf("readIdentifier(%q): 期望 %q，实际 %q", c.input, c.want, got)
			}
			if l.ch != c.wantCh {
				t.Fatalf("readIdentifier(%q) 后 ch: 期望 %q，实际 %q", c.input, c.wantCh, l.ch)
			}
			if l.position != c.wantPos {
				t.Fatalf("readIdentifier(%q) 后 position: 期望 %d，实际 %d", c.input, c.wantPos, l.position)
			}
		})
	}
}

func TestLexXSkipWhitespaceAndCommentDirect(t *testing.T) {
	l := New(" \t\r\n  x")
	l.skipWhitespace()
	if l.ch != 'x' {
		t.Fatalf("skipWhitespace 后 ch: 期望 'x'，实际 %q", l.ch)
	}
	if l.line != 2 || l.column != 3 {
		t.Fatalf("skipWhitespace 后位置: 期望 Line=2 Column=3，实际 Line=%d Column=%d", l.line, l.column)
	}

	l2 := New("")
	l2.skipWhitespace()
	if l2.ch != 0 {
		t.Fatalf("空输入 skipWhitespace 后 ch: 期望 0，实际 %q", l2.ch)
	}

	l3 := New("//x\ny")
	l3.skipComment()
	if l3.ch != 'y' {
		t.Fatalf("skipComment 后 ch: 期望 'y'，实际 %q", l3.ch)
	}
	if l3.line != 2 || l3.column != 1 {
		t.Fatalf("skipComment 后位置: 期望 Line=2 Column=1，实际 Line=%d Column=%d", l3.line, l3.column)
	}

	l4 := New("#x")
	l4.skipComment()
	if l4.ch != 0 {
		t.Fatalf("EOF 注释 skipComment 后 ch: 期望 0，实际 %q", l4.ch)
	}

	l5 := New("//x")
	l5.skipComment()
	if l5.ch != 0 {
		t.Fatalf("无换行注释 skipComment 后 ch: 期望 0，实际 %q", l5.ch)
	}
}

func TestLexXIsLetterIsDigit(t *testing.T) {
	letters := []rune{'a', 'Z', '_', '\u4e2d', 'ä'}
	for _, r := range letters {
		if !isLetter(r) {
			t.Errorf("isLetter(%q) 期望 true", r)
		}
	}
	notLetters := []rune{'0', '9', ' ', '\t', '!', '@', '\n', 0}
	for _, r := range notLetters {
		if isLetter(r) {
			t.Errorf("isLetter(%q) 期望 false", r)
		}
	}
	digits := []rune{'0', '1', '9'}
	for _, r := range digits {
		if !isDigit(r) {
			t.Errorf("isDigit(%q) 期望 true", r)
		}
	}
	notDigits := []rune{'a', '_', ' ', '-', '.', 0}
	for _, r := range notDigits {
		if isDigit(r) {
			t.Errorf("isDigit(%q) 期望 false", r)
		}
	}
	// 说明：unicode.IsDigit 对全角数字也为 true，但 lexer 的字节读取无法正确支撑
	if !unicode.IsDigit('９') {
		t.Log("unicode.IsDigit('９') = false（仅记录）")
	}
}

func TestLexXTokenLiteralNotEmptyForOperators(t *testing.T) {
	// 所有非 EOF/ILLEGAL 的运算符/分隔符 literal 应与 String() 一致（防回归）
	input := "= == + ++ - -- * / % ! != < <= > >= && || , ; : ( ) { } [ ] ."
	l := New(input)
	seen := map[TokenType]bool{}
	for {
		tok := l.NextToken()
		if tok.Type == TokenEOF {
			break
		}
		seen[tok.Type] = true
		if tok.Literal == "" {
			t.Fatalf("运算符 %v 的 Literal 不应为空", tok.Type)
		}
		if tok.Literal != tok.Type.String() {
			t.Fatalf("运算符 %v 的 Literal=%q 与 String()=%q 不一致", tok.Type, tok.Literal, tok.Type.String())
		}
	}
	// 再补一个输入覆盖 ++/-- 以外的关键类型
	for _, typ := range []TokenType{TokenPlus, TokenMinus, TokenInc, TokenDec, TokenAssign} {
		if !seen[typ] {
			t.Errorf("输入未覆盖 %v", typ)
		}
	}
	if strings.Count(input, "=") < 3 {
		t.Fatal("测试输入常量异常")
	}
}
