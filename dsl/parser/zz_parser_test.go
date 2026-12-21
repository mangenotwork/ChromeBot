package parser

// 本文件为 dsl/parser 的补充白盒测试（符号前缀 prsX），只新增测试，不改产品代码。
// 断言以 parser.go / parser_interactive.go 的当前真实行为为准；与合理预期不符处
// 用 // BUG: 标注，并写入 _coverage/findings/dsl_syntax.md。
// 注意：不要构造深递归输入（maxParseDepth=1000，测试只做小规模输入）。

import (
	"ChromeBot/dsl/ast"
	"ChromeBot/dsl/lexer"
	"reflect"
	"strings"
	"testing"
	"time"
)

// prsXParseNoHang 在独立 goroutine 中解析 input，超过 timeout 即判定“疑似死循环”。
// 所有防挂起用例（字面量后接调用括号、块后分号等）都必须走这里。
func prsXParseNoHang(t *testing.T, input string, timeout time.Duration) (*ast.Program, *Parser) {
	t.Helper()
	type result struct {
		prog *ast.Program
		p    *Parser
	}
	ch := make(chan result, 1)
	go func() {
		p := New(lexer.New(input))
		prog := p.ParseProgram()
		ch <- result{prog: prog, p: p}
	}()
	select {
	case r := <-ch:
		if r.prog == nil {
			t.Fatalf("input=%q: ParseProgram 返回 nil", input)
		}
		return r.prog, r.p
	case <-time.After(timeout):
		t.Fatalf("input=%q: 解析超过 %s，疑似死循环", input, timeout)
		return nil, nil
	}
}

func prsXParse(t *testing.T, input string) (*ast.Program, *Parser) {
	t.Helper()
	p := New(lexer.New(input))
	prog := p.ParseProgram()
	if prog == nil {
		t.Fatalf("input=%q: ParseProgram 返回 nil", input)
	}
	return prog, p
}

func prsXNoErrs(t *testing.T, p *Parser) {
	t.Helper()
	errs := p.Errors()
	if len(errs) == 0 {
		return
	}
	var b strings.Builder
	for _, e := range errs {
		b.WriteString("\n  ")
		b.WriteString(e)
	}
	t.Fatalf("期望无解析错误，实际 %d 个:%s", len(errs), b.String())
}

func prsXErrs(t *testing.T, p *Parser, contains ...string) []string {
	t.Helper()
	errs := p.Errors()
	if len(errs) == 0 {
		t.Fatalf("期望有解析错误，实际 0 个")
	}
	for _, c := range contains {
		found := false
		for _, e := range errs {
			if strings.Contains(e, c) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("错误列表不含 %q，实际错误: %v", c, errs)
		}
	}
	return errs
}

func prsXOne(t *testing.T, prog *ast.Program) ast.Statement {
	t.Helper()
	if len(prog.Statements) != 1 {
		t.Fatalf("期望 1 条语句，实际 %d", len(prog.Statements))
	}
	s := prog.Statements[0]
	if s == nil {
		t.Fatal("语句为 nil")
	}
	return s
}

// prsXTypedNil 断言接口里装的是 typed-nil 指针（Go 中 typed-nil 装进接口后 != nil）。
func prsXTypedNil(t *testing.T, s ast.Statement) {
	t.Helper()
	rv := reflect.ValueOf(s)
	if rv.Kind() != reflect.Ptr || !rv.IsNil() {
		t.Fatalf("期望 typed-nil 语句，实际 %T", s)
	}
}

func prsXStmtStr(t *testing.T, input, want string) {
	t.Helper()
	prog, p := prsXParse(t, input)
	prsXNoErrs(t, p)
	if got := prog.String(); got != want {
		t.Fatalf("input=%q String: 期望 %q，实际 %q", input, want, got)
	}
}

func prsXVarDecl(t *testing.T, s ast.Statement) *ast.VarDecl {
	t.Helper()
	vd, ok := s.(*ast.VarDecl)
	if !ok || vd == nil {
		t.Fatalf("期望 *ast.VarDecl，实际 %T", s)
	}
	return vd
}

func prsXIfStmt(t *testing.T, s ast.Statement) *ast.IfStmt {
	t.Helper()
	is, ok := s.(*ast.IfStmt)
	if !ok || is == nil {
		t.Fatalf("期望 *ast.IfStmt，实际 %T", s)
	}
	return is
}

func prsXSwitch(t *testing.T, s ast.Statement) *ast.SwitchStmt {
	t.Helper()
	sw, ok := s.(*ast.SwitchStmt)
	if !ok || sw == nil {
		t.Fatalf("期望 *ast.SwitchStmt，实际 %T", s)
	}
	return sw
}

func prsXWhile(t *testing.T, s ast.Statement) *ast.WhileStmt {
	t.Helper()
	w, ok := s.(*ast.WhileStmt)
	if !ok || w == nil {
		t.Fatalf("期望 *ast.WhileStmt，实际 %T", s)
	}
	return w
}

func prsXFor(t *testing.T, s ast.Statement) *ast.ForStmt {
	t.Helper()
	f, ok := s.(*ast.ForStmt)
	if !ok || f == nil {
		t.Fatalf("期望 *ast.ForStmt，实际 %T", s)
	}
	return f
}

func prsXForIn(t *testing.T, s ast.Statement) *ast.ForInStmt {
	t.Helper()
	f, ok := s.(*ast.ForInStmt)
	if !ok || f == nil {
		t.Fatalf("期望 *ast.ForInStmt，实际 %T", s)
	}
	return f
}

func prsXWhileIn(t *testing.T, s ast.Statement) *ast.WhileInStmt {
	t.Helper()
	w, ok := s.(*ast.WhileInStmt)
	if !ok || w == nil {
		t.Fatalf("期望 *ast.WhileInStmt，实际 %T", s)
	}
	return w
}

func prsXCall(t *testing.T, e ast.Expression) *ast.CallExpr {
	t.Helper()
	c, ok := e.(*ast.CallExpr)
	if !ok || c == nil {
		t.Fatalf("期望 *ast.CallExpr，实际 %T", e)
	}
	return c
}

func prsXList(t *testing.T, e ast.Expression) *ast.List {
	t.Helper()
	l, ok := e.(*ast.List)
	if !ok || l == nil {
		t.Fatalf("期望 *ast.List，实际 %T", e)
	}
	return l
}

func prsXDict(t *testing.T, e ast.Expression) *ast.Dict {
	t.Helper()
	d, ok := e.(*ast.Dict)
	if !ok || d == nil {
		t.Fatalf("期望 *ast.Dict，实际 %T", e)
	}
	return d
}

func prsXBinary(t *testing.T, e ast.Expression, op string) *ast.BinaryExpr {
	t.Helper()
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b == nil {
		t.Fatalf("期望 *ast.BinaryExpr，实际 %T", e)
	}
	if b.Op != op {
		t.Fatalf("BinaryExpr.Op: 期望 %q，实际 %q", op, b.Op)
	}
	return b
}

func prsXIdent(t *testing.T, e ast.Expression, name string) *ast.Identifier {
	t.Helper()
	id, ok := e.(*ast.Identifier)
	if !ok || id == nil {
		t.Fatalf("期望 *ast.Identifier，实际 %T", e)
	}
	if id.Name != name {
		t.Fatalf("Identifier.Name: 期望 %q，实际 %q", name, id.Name)
	}
	return id
}

func TestPrsXVarDeclarations(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"var x = 5", "var x auto = 5"},
		{"var x = 5;", "var x auto = 5"},
		{"var x: int", "var x int"},
		{"var x: int = 5", "var x int = 5"},
		{"var x:int=5", "var x int = 5"},
		{"var x = \"s\"", `var x auto = "s"`},
		{"var x = true", "var x auto = true"},
		{"var x = -1", "var x auto = (-1)"},
		{"var x = [1, 2]", "var x auto = [1, 2]"},
		{"var x = {\"a\": 1}", `var x auto = {"a": 1}`},
		{"var x = 1 + 2 * 3", "var x auto = (1 + (2 * 3))"},
		{"var x = f(1)", "var x auto = f(1)"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 多变量声明与多条语句
	prog, p := prsXParse(t, "var x = 1; var y: int = 2")
	prsXNoErrs(t, p)
	if len(prog.Statements) != 2 {
		t.Fatalf("期望 2 条语句，实际 %d", len(prog.Statements))
	}
	vd0 := prsXVarDecl(t, prog.Statements[0])
	vd1 := prsXVarDecl(t, prog.Statements[1])
	if vd0.Name.Name != "x" || vd0.Type != "auto" {
		t.Fatalf("第一个声明: 期望 x/auto，实际 %s/%s", vd0.Name.Name, vd0.Type)
	}
	if vd1.Name.Name != "y" || vd1.Type != "int" {
		t.Fatalf("第二个声明: 期望 y/int，实际 %s/%s", vd1.Name.Name, vd1.Type)
	}
	if vd1.Expr == nil {
		t.Fatal("第二个声明 Expr 不应为 nil")
	}
	if _, ok := vd1.Expr.(*ast.Integer); !ok {
		t.Fatalf("第二个声明 Expr 期望 Integer，实际 %T", vd1.Expr)
	}

	// 无初始化
	prog2, p2 := prsXParse(t, "var x: int; var z")
	prsXNoErrs(t, p2)
	if len(prog2.Statements) != 2 {
		t.Fatalf("期望 2 条语句，实际 %d", len(prog2.Statements))
	}
	if z := prsXVarDecl(t, prog2.Statements[1]); z.Type != "auto" || z.Expr != nil {
		t.Fatalf("var z 期望 auto/nil，实际 %s/%v", z.Type, z.Expr)
	}

	// 错误：缺少标识符
	_, pe := prsXParse(t, "var = 1")
	prsXErrs(t, pe, "期望标识符")
	// 错误：类型注解后不是标识符
	prog3, pe3 := prsXParse(t, "var x: = 1")
	prsXErrs(t, pe3, "期望类型标识符")
	vd3 := prsXVarDecl(t, prsXOne(t, prog3))
	if vd3.Type != "" || vd3.Expr == nil {
		t.Fatalf("var x: = 1 期望 Type=\"\" 且 Expr 非 nil，实际 %q/%v", vd3.Type, vd3.Expr)
	}
	// 错误：初始化表达式缺失
	prog4, pe4 := prsXParse(t, "var x =")
	prsXErrs(t, pe4, "表达式不完整")
	vd4 := prsXVarDecl(t, prsXOne(t, prog4))
	if vd4.Expr != nil {
		t.Fatalf("var x = 后缺失表达式时 Expr 期望 nil，实际 %T", vd4.Expr)
	}

	// BUG: 不支持逗号分隔的多变量声明（var x = 1, y = 2）
	prog5, pe5 := prsXParse(t, "var x = 1, y = 2")
	prsXErrs(t, pe5)
	if len(prog5.Statements) != 1 {
		t.Fatalf("多变量声明只应解析出 1 条语句，实际 %d", len(prog5.Statements))
	}
	if got := prog5.String(); got != "var x auto = 1" {
		t.Fatalf("多变量声明 Program.String(): 期望 %q，实际 %q", "var x auto = 1", got)
	}
}

func TestPrsXAssignments(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"x = 1", "x = 1"},
		{"x = 1;", "x = 1"},
		{"x = y + 1", "x = (y + 1)"},
		{"x = \"a\"", `x = "a"`},
		{"x = false", "x = false"},
		{"x = [1, 2]", "x = [1, 2]"},
		{"x = f(1)", "x = f(1)"},
		{"x = a[0]", "x = a[0]"},
		{"(x) = 1", "x = 1"}, // 分组表达式退化为标识符后仍可作为赋值目标
		{"a[0] = 1", "a[0] = 1"},
		{"d[\"k\"] = 2", `d["k"] = 2`},
		{"a[0][1] = 3", "a[0][1] = 3"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	prog, p := prsXParse(t, "x = 1; y = 2")
	prsXNoErrs(t, p)
	if len(prog.Statements) != 2 {
		t.Fatalf("期望 2 条语句，实际 %d", len(prog.Statements))
	}
	for i, want := range []string{"x = 1", "y = 2"} {
		if got := prog.Statements[i].String(); got != want {
			t.Fatalf("语句[%d]: 期望 %q，实际 %q", i, want, got)
		}
	}

	// 错误：赋值目标是整数字面量
	_, pe := prsXParse(t, "1 = 2")
	prsXErrs(t, pe, "赋值目标必须是标识符或下标表达式")
	// 错误：赋值目标是二元表达式
	_, pe2 := prsXParse(t, "(x + 1) = 2")
	prsXErrs(t, pe2, "赋值目标必须是标识符或下标表达式")

	// BUG: 不支持复合赋值 += -= *= /=，表达式解析吞掉运算符后把 "=" 当作普通赋值：
	// x += 1 被降级成 x = 1（运算符语义丢失），同时留下一条解析错误。
	compoundCases := []struct {
		input string
		want  string
	}{
		{"x += 1", "x = 1"},
		{"x -= 1", "x = 1"},
		{"x *= 2", "x = 2"},
		{"x /= 2", "x = 2"},
		{"x %= 2", "x = 2"},
	}
	for _, c := range compoundCases {
		c := c
		t.Run("compound_"+c.input, func(t *testing.T) {
			prog, p := prsXParse(t, c.input)
			prsXErrs(t, p)
			if len(prog.Statements) != 1 {
				t.Fatalf("复合赋值应只留下 1 条残缺语句，实际 %d", len(prog.Statements))
			}
			as, ok := prog.Statements[0].(*ast.AssignStmt)
			if !ok || as == nil {
				t.Fatalf("复合赋值的残缺语句期望 *ast.AssignStmt，实际 %T", prog.Statements[0])
			}
			if got := as.String(); got != c.want {
				t.Fatalf("复合赋值降级结果: 期望 %q，实际 %q", c.want, got)
			}
		})
	}

	// BUG: 链式赋值 x = y = 1 只解析出第一条赋值，剩余的 '=' 触发错误
	prog3, pe3 := prsXParse(t, "x = y = 1")
	prsXErrs(t, pe3)
	if len(prog3.Statements) != 1 {
		t.Fatalf("链式赋值应只解析出 1 条语句，实际 %d", len(prog3.Statements))
	}
}

func TestPrsXIfStatements(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"if x { y = 1 }", "if x {\n  y = 1\n}"},
		{"if (x < y) { x }", "if (x < y) {\n  x\n}"},
		{"if x { 1 } else { 2 }", "if x {\n  1\n} else {\n  2\n}"},
		{"if x { 1 } elif y { 2 } else { 3 }", "if x {\n  1\n} else if y {\n  2\n} else {\n  3\n}"},
		{"if x { 1 } else if y { 2 }", "if x {\n  1\n} else if y {\n  2\n}"},
		{"if a { if b { 1 } }", "if a {\n  if b {\n  1\n}\n}"},
		{"if true { break } else { continue }", "if true {\n  break\n} else {\n  continue\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言：elif 链
	prog, p := prsXParse(t, "if x { 1 } elif y { 2 } else { 3 }")
	prsXNoErrs(t, p)
	outer := prsXIfStmt(t, prsXOne(t, prog))
	if len(outer.Then.Stmts) != 1 {
		t.Fatalf("if Then 语句数: 期望 1，实际 %d", len(outer.Then.Stmts))
	}
	inner, ok := outer.Else.(*ast.IfStmt)
	if !ok || inner == nil {
		t.Fatalf("else 分支（elif）期望 *ast.IfStmt，实际 %T", outer.Else)
	}
	if len(inner.Then.Stmts) != 1 {
		t.Fatalf("elif Then 语句数: 期望 1，实际 %d", len(inner.Then.Stmts))
	}
	if _, ok := inner.Else.(*ast.BlockStmt); !ok {
		t.Fatalf("elif 的 else 期望 *ast.BlockStmt，实际 %T", inner.Else)
	}

	// 错误：缺少条件（直接遇到 {）
	prog2, pe2 := prsXParse(t, "if { 1 }")
	prsXErrs(t, pe2, "if语句缺少条件表达式")
	if len(prog2.Statements) != 2 {
		t.Fatalf("if { 1 } 期望 2 条语句（typed-nil IfStmt + BlockStmt），实际 %d", len(prog2.Statements))
	}
	prsXTypedNil(t, prog2.Statements[0])
	// BUG: 解析失败的 if 以 typed-nil 形式进入 AST，Program.String() 会 panic
	if s, ok := prog2.Statements[0].(*ast.IfStmt); !ok || s != nil {
		t.Fatalf("期望 typed-nil *ast.IfStmt，实际 %T", prog2.Statements[0])
	}

	// 错误：条件表达式缺失（文件直接结束）
	prog3, pe3 := prsXParse(t, "if")
	prsXErrs(t, pe3, "if语句条件表达式解析失败", "表达式不完整")
	if len(prog3.Statements) != 1 {
		t.Fatalf("if 期望 1 条 typed-nil 语句，实际 %d", len(prog3.Statements))
	}
	prsXTypedNil(t, prog3.Statements[0])

	// 错误：elif 后直接遇到 {
	prog4, pe4 := prsXParse(t, "if x { 1 } elif { 2 }")
	prsXErrs(t, pe4, "if语句缺少条件表达式")
	if len(prog4.Statements) != 2 {
		t.Fatalf("elif 缺条件时期望 2 条语句（IfStmt + 后续 BlockStmt），实际 %d", len(prog4.Statements))
	}
	outer4 := prsXIfStmt(t, prog4.Statements[0])
	prsXNilIf(t, outer4.Else)
	if _, ok := prog4.Statements[1].(*ast.BlockStmt); !ok {
		t.Fatalf("第二条期望 BlockStmt，实际 %T", prog4.Statements[1])
	}

	// 错误：else 后不是代码块
	prog5, pe5 := prsXParse(t, "if x { 1 } else 2")
	prsXErrs(t, pe5, "代码块开始", "代码块结束")
	outer5 := prsXIfStmt(t, prsXOne(t, prog5))
	eb, ok := outer5.Else.(*ast.BlockStmt)
	if !ok || eb == nil {
		t.Fatalf("else 期望 BlockStmt，实际 %T", outer5.Else)
	}
	if len(eb.Stmts) != 1 {
		t.Fatalf("else 块语句数: 期望 1，实际 %d", len(eb.Stmts))
	}
	if got := eb.Stmts[0].String(); got != "2" {
		t.Fatalf("else 块内容: 期望 %q，实际 %q", "2", got)
	}

	// 错误：缺少 then 代码块（文件直接结束）
	prog6, pe6 := prsXParse(t, "if x")
	prsXErrs(t, pe6)
	prsXIfStmt(t, prsXOne(t, prog6))
}

// prsXNilIf 断言 Statement 接口里装的是 typed-nil *ast.IfStmt。
func prsXNilIf(t *testing.T, s ast.Statement) {
	t.Helper()
	rv := reflect.ValueOf(s)
	if rv.Kind() != reflect.Ptr || !rv.IsNil() {
		t.Fatalf("期望 typed-nil *ast.IfStmt，实际 %T", s)
	}
	if _, ok := s.(*ast.IfStmt); !ok {
		t.Fatalf("期望类型 *ast.IfStmt，实际 %T", s)
	}
}

func TestPrsXSwitchStatements(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"switch x { case 1: 1 }", "switch x {\n  case 1: 1\n}"},
		{"switch x { case 1, 2: a = 1 case 3: break default: b = 2 }",
			"switch x {\n  case 1, 2: a = 1\n  case 3: break\n  default: {\n  b = 2\n}\n}"},
		{"switch x { default: 1 }", "switch x {\n  default: {\n  1\n}\n}"},
		{"switch x { 5 case 1: 1 }", "switch x {\n  case 1: 1\n}"}, // 意外 token 被跳过
		{"switch x { case \"a\": x = 1 }", "switch x {\n  case \"a\": x = 1\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言：多 case + default
	prog, p := prsXParse(t, "switch x { case 1, 2: 12 case 3: 3 default: 0 }")
	prsXNoErrs(t, p)
	sw := prsXSwitch(t, prsXOne(t, prog))
	if len(sw.Cases) != 2 {
		t.Fatalf("case 数量: 期望 2，实际 %d", len(sw.Cases))
	}
	if len(sw.Cases[0].Values) != 2 {
		t.Fatalf("第一个 case 值数量: 期望 2，实际 %d", len(sw.Cases[0].Values))
	}
	if _, ok := sw.Cases[0].Values[0].(*ast.Integer); !ok {
		t.Fatalf("case 值期望 Integer，实际 %T", sw.Cases[0].Values[0])
	}
	if sw.Default == nil || len(sw.Default.Stmts) != 1 {
		t.Fatalf("default 期望 1 条语句，实际 %+v", sw.Default)
	}

	// BUG: 重复 default 时 parseSwitchStatement 直接 return nil（不消费第二个 default、
	// 也不加错误），typed-nil 进入 AST，后续 default token 又触发大量“期望表达式”错误。
	prog2, pe2 := prsXParse(t, "switch x { default: 1 default: 2 }")
	if len(pe2.Errors()) == 0 {
		t.Fatalf("重复 default 期望有后续解析错误")
	}
	if len(prog2.Statements) != 1 {
		t.Fatalf("重复 default 期望 1 条 typed-nil 语句，实际 %d", len(prog2.Statements))
	}
	prsXTypedNil(t, prog2.Statements[0])

	// 错误：case 值解析失败
	prog3, pe3 := prsXParse(t, "switch x { case : 1 }")
	prsXErrs(t, pe3)
	sw3 := prsXSwitch(t, prsXOne(t, prog3))
	if len(sw3.Cases) != 0 {
		t.Fatalf("case 解析失败后 Cases 期望 0，实际 %d", len(sw3.Cases))
	}
	// 错误：case 缺少冒号
	prog4, pe4 := prsXParse(t, "switch x { case 1 2 }")
	prsXErrs(t, pe4, "case子句需要 :")
	if sw4 := prsXSwitch(t, prsXOne(t, prog4)); len(sw4.Cases) != 0 {
		t.Fatalf("缺少冒号后 Cases 期望 0，实际 %d", len(sw4.Cases))
	}
	// 错误：case 逗号后值缺失
	prog5, pe5 := prsXParse(t, "switch x { case 1, : 1 }")
	prsXErrs(t, pe5)
	if sw5 := prsXSwitch(t, prsXOne(t, prog5)); len(sw5.Cases) != 0 {
		t.Fatalf("case 逗号后缺值 Cases 期望 0，实际 %d", len(sw5.Cases))
	}
	// 错误：default 缺少冒号
	prog6, pe6 := prsXParse(t, "switch x { default 1 }")
	prsXErrs(t, pe6, "default子句需要 :")
	sw6 := prsXSwitch(t, prsXOne(t, prog6))
	if sw6.Default != nil {
		t.Fatalf("default 解析失败后 Default 期望 nil，实际 %+v", sw6.Default)
	}

	// 错误：缺少 switch 表达式 / 左花括号 / 右花括号
	prog7, pe7 := prsXParse(t, "switch")
	prsXErrs(t, pe7)
	if len(prog7.Statements) != 1 {
		t.Fatalf("switch 期望 1 条 typed-nil 语句，实际 %d", len(prog7.Statements))
	}
	prsXTypedNil(t, prog7.Statements[0])

	prog8, pe8 := prsXParse(t, "switch x")
	prsXErrs(t, pe8, "switch语句需要 {")
	if len(prog8.Statements) != 1 {
		t.Fatalf("switch x 期望 1 条 typed-nil 语句，实际 %d", len(prog8.Statements))
	}
	prsXTypedNil(t, prog8.Statements[0])

	prog9, pe9 := prsXParse(t, "switch x {")
	prsXErrs(t, pe9, "switch语句需要 }")
	if len(prog9.Statements) != 1 {
		t.Fatalf("switch x { 期望 1 条 typed-nil 语句，实际 %d", len(prog9.Statements))
	}
	prsXTypedNil(t, prog9.Statements[0])
}

func TestPrsXWhileStatements(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"while x < 10 { x = x + 1 }", "while (x < 10) {\n  x = (x + 1)\n}"},
		{"while (x < 10) { x = x + 1 }", "while (x < 10) {\n  x = (x + 1)\n}"},
		{"while true { break }", "while true {\n  break\n}"},
		{"while x { continue }", "while x {\n  continue\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言
	prog, p := prsXParse(t, "while i < 3 { i = i + 1 }")
	prsXNoErrs(t, p)
	w := prsXWhile(t, prsXOne(t, prog))
	prsXBinary(t, w.Condition, "<")
	if len(w.Body.Stmts) != 1 {
		t.Fatalf("while body 语句数: 期望 1，实际 %d", len(w.Body.Stmts))
	}

	// 错误：缺少条件（文件直接结束）
	prog2, pe2 := prsXParse(t, "while")
	prsXErrs(t, pe2)
	if len(prog2.Statements) != 1 {
		t.Fatalf("while 期望 1 条 typed-nil 语句，实际 %d", len(prog2.Statements))
	}
	prsXTypedNil(t, prog2.Statements[0])
	if _, ok := prog2.Statements[0].(*ast.WhileStmt); !ok {
		t.Fatalf("期望 typed-nil *ast.WhileStmt，实际 %T", prog2.Statements[0])
	}

	// 错误：缺少循环体
	prog3, pe3 := prsXParse(t, "while x")
	prsXErrs(t, pe3, "代码块开始", "代码块结束")
	prsXWhile(t, prsXOne(t, prog3))

	// 特殊：condition 位置是 { }，被解析成空字典，随后代码块解析失败
	prog4, pe4 := prsXParse(t, "while { }")
	prsXErrs(t, pe4, "代码块开始")
	w4 := prsXWhile(t, prsXOne(t, prog4))
	if d, ok := w4.Condition.(*ast.Dict); !ok || d == nil || len(d.Pairs) != 0 {
		t.Fatalf("while { } 的条件期望空 *ast.Dict，实际 %T", w4.Condition)
	}

	// 错误：while...in 的循环变量不是标识符；剩余的数字 1 会被当成下一条语句
	prog5, pe5 := prsXParse(t, "while 1 in list { }")
	prsXErrs(t, pe5, "期望标识符作为循环变量")
	if len(prog5.Statements) != 2 {
		t.Fatalf("while 1 in list 期望 2 条语句（typed-nil + 数字 1），实际 %d", len(prog5.Statements))
	}
	prsXTypedNil(t, prog5.Statements[0])
	if _, ok := prog5.Statements[0].(*ast.WhileInStmt); !ok {
		t.Fatalf("第一条期望 typed-nil *ast.WhileInStmt，实际 %T", prog5.Statements[0])
	}
	if got := prog5.Statements[1].String(); got != "1" {
		t.Fatalf("第二条期望整数 1，实际 %q", got)
	}
}

func TestPrsXWhileIn(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"while v in list { }", "while v in list {\n  \n}"},
		{"while k, v in d { x = 1 }", "while k, v in d {\n  x = 1\n}"},
		{"while k, v in {\"a\": 1} { }", "while k, v in {\"a\": 1} {\n  \n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	prog, p := prsXParse(t, "while k, v in d { }")
	prsXNoErrs(t, p)
	wi := prsXWhileIn(t, prsXOne(t, prog))
	if len(wi.VarNames) != 2 || wi.VarNames[0].Name != "k" || wi.VarNames[1].Name != "v" {
		t.Fatalf("while...in 变量期望 [k v]，实际 %v", wi.VarNames)
	}
	if got := wi.Container.String(); got != "d" {
		t.Fatalf("while...in 容器期望 d，实际 %q", got)
	}

	// 错误：第二个变量缺失
	prog2, pe2 := prsXParse(t, "while k, in d { }")
	prsXErrs(t, pe2, "期望第二个标识符作为循环变量")
	if len(prog2.Statements) != 1 {
		t.Fatalf("while k, in d 期望 1 条 typed-nil 语句，实际 %d", len(prog2.Statements))
	}
	prsXTypedNil(t, prog2.Statements[0])

	// BUG: 前瞻只看 5 个 token，while a, b, c in list 会被误判为普通 while
	prog3, pe3 := prsXParse(t, "while a, b, c in list { }")
	if len(pe3.Errors()) == 0 {
		t.Fatalf("while a, b, c in list 期望有错误")
	}
	if len(prog3.Statements) != 1 {
		t.Fatalf("期望 1 条语句，实际 %d", len(prog3.Statements))
	}
	if _, ok := prog3.Statements[0].(*ast.WhileStmt); !ok {
		t.Fatalf("期望按普通 while 解析为 *ast.WhileStmt，实际 %T", prog3.Statements[0])
	}
}

func TestPrsXForStatements(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"for {}", "for ; ;  {\n  \n}"},
		{"for var i = 0; i < 5; i++ { print(i) }",
			"for var i auto = 0; (i < 5); (i++) {\n  print(i)\n}"},
		{"for var i = 0; i < 5; { }", "for var i auto = 0; (i < 5);  {\n  \n}"},
		{"for ; i < 5; i++ { }", "for ; (i < 5); (i++) {\n  \n}"},
		{"for i < 5 { }", "for ; (i < 5);  {\n  \n}"},
		{"for ; ; { }", "for ; ;  {\n  \n}"},
		{"for a + b; a < 2; a = a + 1 { }",
			"for (a + b); (a < 2); a = (a + 1) {\n  \n}"},
		{"for { break }", "for ; ;  {\n  break\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言
	prog, p := prsXParse(t, "for var i = 0; i < 5; i++ { print(i) }")
	prsXNoErrs(t, p)
	f := prsXFor(t, prsXOne(t, prog))
	vd, ok := f.Init.(*ast.VarDecl)
	if !ok || vd == nil {
		t.Fatalf("for Init 期望 *ast.VarDecl，实际 %T", f.Init)
	}
	if vd.Type != "auto" {
		t.Fatalf("for Init 类型期望 auto，实际 %q", vd.Type)
	}
	if f.Cond == nil || f.Post == nil || f.Body == nil {
		t.Fatalf("for Cond/Post/Body 不应为 nil")
	}
	es, ok := f.Post.(*ast.ExpressionStmt)
	if !ok || es == nil {
		t.Fatalf("for Post 期望 *ast.ExpressionStmt，实际 %T", f.Post)
	}
	pe, ok := es.Expr.(*ast.PostfixExpr)
	if !ok || pe == nil || pe.Op != "++" {
		t.Fatalf("for Post 表达式期望 (i++)，实际 %T", es.Expr)
	}

	// 错误：for 后直接 EOF
	prog2, pe2 := prsXParse(t, "for")
	prsXErrs(t, pe2, "for语句解析错误")
	if len(prog2.Statements) != 1 {
		t.Fatalf("for 期望 1 条 typed-nil 语句，实际 %d", len(prog2.Statements))
	}
	prsXTypedNil(t, prog2.Statements[0])

	// 错误：for 后表达式然后 EOF
	prog3, pe3 := prsXParse(t, "for i")
	prsXErrs(t, pe3, "for语句语法错误")
	if len(prog3.Statements) != 1 {
		t.Fatalf("for i 期望 1 条 typed-nil 语句，实际 %d", len(prog3.Statements))
	}
	prsXTypedNil(t, prog3.Statements[0])

	// BUG: 非 var 的 C 风格初始化赋值 for i = 0; ... 不被支持：
	// parseExpression 只吃到 i，遇到 '=' 就报“for语句语法错误”。
	progC, peC := prsXParse(t, "for i = 0; i < 5; i = i + 1 { }")
	prsXErrs(t, peC, "for语句语法错误")
	if len(progC.Statements) != 1 {
		t.Fatalf("for i = 0; ... 期望 1 条 typed-nil 语句，实际 %d", len(progC.Statements))
	}
	prsXTypedNil(t, progC.Statements[0])

	// BUG: for var i = 0; ; { } 中 init 的分号被 parseVarStatement 消费后，
	// parseForStatement 又跳过第二个分号，导致条件缺失、后置部分解析失败。
	progE, peE := prsXParse(t, "for var i = 0; ; { }")
	prsXErrs(t, peE, "for语句后置部分解析错误")
	if len(progE.Statements) != 1 {
		t.Fatalf("for var i = 0; ; 期望 1 条 typed-nil 语句，实际 %d", len(progE.Statements))
	}
	prsXTypedNil(t, progE.Statements[0])

	// 错误：for 初始化后缺少条件（init 的 ';' 已被 parseVarStatement 消费）
	prog4, pe4 := prsXParse(t, "for var i = 0;")
	prsXErrs(t, pe4, "for语句条件解析错误")
	if len(prog4.Statements) != 1 {
		t.Fatalf("for var i = 0; 期望 1 条 typed-nil 语句，实际 %d", len(prog4.Statements))
	}
	prsXTypedNil(t, prog4.Statements[0])

	// 错误：for 后置部分解析失败
	prog5, pe5 := prsXParse(t, "for ; i < 5; @ { }")
	prsXErrs(t, pe5, "for语句后置部分解析错误")
	if len(prog5.Statements) != 1 {
		t.Fatalf("for 后置错误期望 1 条 typed-nil 语句，实际 %d", len(prog5.Statements))
	}
	prsXTypedNil(t, prog5.Statements[0])

	// 错误：for ; ; ) 触发 parsePostStatement 的 RParen 分支
	prog6, pe6 := prsXParse(t, "for ; ; ) { }")
	prsXErrs(t, pe6, "for语句后置部分解析错误")
	if len(prog6.Statements) != 1 {
		t.Fatalf("for ; ; ) 期望 1 条 typed-nil 语句，实际 %d", len(prog6.Statements))
	}
	prsXTypedNil(t, prog6.Statements[0])

	// 错误：初始化非法表达式导致条件错误
	prog7, pe7 := prsXParse(t, "for = 1; ; { }")
	prsXErrs(t, pe7)
	if len(prog7.Statements) != 1 {
		t.Fatalf("for = 1 期望 1 条 typed-nil 语句，实际 %d", len(prog7.Statements))
	}
	prsXTypedNil(t, prog7.Statements[0])
}

func TestPrsXForIn(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"for x in [1, 2] { print(x) }", "for x in [1, 2] {\n  print(x)\n}"},
		{"for k, v in d { }", "for k, v in d {\n  \n}"},
		{"for k, v in {\"a\": 1} { }", "for k, v in {\"a\": 1} {\n  \n}"},
		{"for x in list { break }", "for x in list {\n  break\n}"},
		{"for x in list { continue }", "for x in list {\n  continue\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	prog, p := prsXParse(t, "for k, v in d { x = 1 }")
	prsXNoErrs(t, p)
	fi := prsXForIn(t, prsXOne(t, prog))
	if len(fi.VarNames) != 2 || fi.VarNames[0].Name != "k" || fi.VarNames[1].Name != "v" {
		t.Fatalf("for...in 变量期望 [k v]，实际 %v", fi.VarNames)
	}
	if got := fi.Container.String(); got != "d" {
		t.Fatalf("for...in 容器期望 d，实际 %q", got)
	}
	if len(fi.Body.Stmts) != 1 {
		t.Fatalf("for...in body 语句数: 期望 1，实际 %d", len(fi.Body.Stmts))
	}

	// 错误：循环变量是数字；剩余的数字 1 会被当成下一条语句
	prog2, pe2 := prsXParse(t, "for 1 in x { }")
	prsXErrs(t, pe2, "期望标识符作为循环变量")
	if len(prog2.Statements) != 2 {
		t.Fatalf("for 1 in x 期望 2 条语句（typed-nil + 数字 1），实际 %d", len(prog2.Statements))
	}
	prsXTypedNil(t, prog2.Statements[0])
	if _, ok := prog2.Statements[0].(*ast.ForInStmt); !ok {
		t.Fatalf("第一条期望 typed-nil *ast.ForInStmt，实际 %T", prog2.Statements[0])
	}
	if got := prog2.Statements[1].String(); got != "1" {
		t.Fatalf("第二条期望整数 1，实际 %q", got)
	}

	// 错误：逗号后缺少第二个变量
	prog3, pe3 := prsXParse(t, "for i, in x { }")
	prsXErrs(t, pe3, "期望第二个标识符作为循环变量")
	if len(prog3.Statements) != 1 {
		t.Fatalf("for i, in x 期望 1 条 typed-nil 语句，实际 %d", len(prog3.Statements))
	}
	prsXTypedNil(t, prog3.Statements[0])

	// BUG: 前瞻只看 5 个 token，for a, b, c in list 被误判为普通 for
	prog4, pe4 := prsXParse(t, "for a, b, c in list { }")
	prsXErrs(t, pe4, "for语句语法错误")
	if len(prog4.Statements) != 1 {
		t.Fatalf("for a, b, c in list 期望 1 条 typed-nil 语句，实际 %d", len(prog4.Statements))
	}
	prsXTypedNil(t, prog4.Statements[0])
}

func TestPrsXExpressionPrecedence(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"1 + 2 * 3", "(1 + (2 * 3))"},
		{"1 * 2 + 3", "((1 * 2) + 3)"},
		{"1 - 2 - 3", "((1 - 2) - 3)"},
		{"1 / 2 / 3", "((1 / 2) / 3)"},
		{"1 % 2 * 3", "((1 % 2) * 3)"},
		{"a || b && c", "(a || (b && c))"},
		{"a && b || c", "((a && b) || c)"},
		{"a == b && c != d", "((a == b) && (c != d))"},
		{"1 < 2 == 3 > 4", "((1 < 2) == (3 > 4))"},
		{"1 + 2 < 3 * 4", "((1 + 2) < (3 * 4))"},
		{"!a && -b", "((!a) && (-b))"},
		{"!!a", "(!(!a))"},
		{"-(1 + 2)", "(-(1 + 2))"},
		{"(1 + 2) * 3", "((1 + 2) * 3)"},
		{"1 + (2 * 3)", "(1 + (2 * 3))"},
		{"a && b || c && d", "((a && b) || (c && d))"},
		{"1 + 2 * 3 == 7", "((1 + (2 * 3)) == 7)"},
		{"!a == b", "((!a) == b)"},
		{"a + b + c", "((a + b) + c)"},
		{"a % 2", "(a % 2)"},
		{"\"a\" == \"b\"", "(\"a\" == \"b\")"},
		{"true && false", "(true && false)"},
		{"[1] == [2]", "([1] == [2])"},
		{"a = 1 + 2 * 3", "a = (1 + (2 * 3))"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言：结合性/优先级
	prog, p := prsXParse(t, "1 + 2 * 3")
	prsXNoErrs(t, p)
	es, ok := prsXOne(t, prog).(*ast.ExpressionStmt)
	if !ok || es == nil {
		t.Fatalf("期望 ExpressionStmt，实际 %T", prsXOne(t, prog))
	}
	root := prsXBinary(t, es.Expr, "+")
	if _, ok := root.Left.(*ast.Integer); !ok {
		t.Fatalf("root.Left 期望 Integer，实际 %T", root.Left)
	}
	prsXBinary(t, root.Right, "*")

	// BUG: BinaryExpr.StartPos 取的是右操作数解析完成后的当前 token 位置（此处为 EOF），
	// 不是运算符或左操作数的位置。
	prog2, p2 := prsXParse(t, "1 + 2")
	prsXNoErrs(t, p2)
	es2 := prsXOne(t, prog2).(*ast.ExpressionStmt)
	b := es2.Expr.(*ast.BinaryExpr)
	if b.StartPos != (ast.Position{Line: 1, Column: 6}) {
		t.Fatalf("BinaryExpr.StartPos 当前实现期望 EOF 位置 {1 6}，实际 %+v", b.StartPos)
	}
}

func TestPrsXUnaryPostfix(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"i++", "(i++)"},
		{"i--", "(i--)"},
		{"a[0]++", "(a[0]++)"},
		{"-x", "(-x)"},
		{"!x", "(!x)"},
		{"!!x", "(!(!x))"},
		{"--x", "((-x)-x)"}, // 注：--x 会被词法成 TokenDec，见下方单独断言
	}
	for i, c := range cases {
		if i == len(cases)-1 {
			continue // 最后一条是说明性占位，不参与执行
		}
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// BUG: 前缀自减 --x 词法为 TokenDec，解析器不认识它，产生错误
	prog, pe := prsXParse(t, "--x")
	prsXErrs(t, pe, "期望表达式")
	if len(prog.Statements) != 0 {
		t.Fatalf("--x 期望 0 条语句，实际 %d", len(prog.Statements))
	}

	// 错误：数字字面量自增
	prog2, pe2 := prsXParse(t, "5++")
	prsXErrs(t, pe2, "自增自减操作不能用于数字字面量")
	if len(prog2.Statements) != 0 {
		t.Fatalf("5++ 期望 0 条语句，实际 %d", len(prog2.Statements))
	}

	// 错误：函数调用结果自增
	prog3, pe3 := prsXParse(t, "f()++")
	prsXErrs(t, pe3, "自增自减操作只支持变量、下标表达式或数字字面量")
	if len(prog3.Statements) != 0 {
		t.Fatalf("f()++ 期望 0 条语句，实际 %d", len(prog3.Statements))
	}
}

func TestPrsXCallsAndChains(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"f()", "f()"},
		{"f(1, 2)", "f(1, 2)"},
		{"f(g(1), \"a\")", "f(g(1), \"a\")"},
		{"f", "f"},
		{"f(1, 2,)", "f(1, 2)"}, // 尾随逗号被接受但会产生错误，见下方断言
		{"(f)()", "f()"},
		{"print(\"a\").upper()", "print(\"a\").upper()"},
		{"print(\"a\").print(\"b\").upper()", "print(\"a\").print(\"b\").upper()"},
		{"f().foo().bar()", "f().foo().bar()"},
	}
	for _, c := range cases {
		if c.input == "f(1, 2,)" {
			continue // 该输入有解析错误，单独断言
		}
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言：调用参数
	prog, p := prsXParse(t, "add(1, 2 * 3)")
	prsXNoErrs(t, p)
	call := prsXCall(t, prsXOne(t, prog).(*ast.ExpressionStmt).Expr)
	if len(call.Args) != 2 {
		t.Fatalf("调用参数数量: 期望 2，实际 %d", len(call.Args))
	}
	prsXBinary(t, call.Args[1], "*")

	// 尾随逗号：参数仍为 2 个，但报“表达式不完整”
	progT, peT := prsXParse(t, "f(1, 2,)")
	prsXErrs(t, peT, "表达式不完整")
	if got := progT.String(); got != "f(1, 2)" {
		t.Fatalf("尾随逗号 Program.String(): 期望 %q，实际 %q", "f(1, 2)", got)
	}

	// 错误：缺少右括号
	prog2, pe2 := prsXParse(t, "f(1")
	prsXErrs(t, pe2, "函数调用参数列表后")
	if len(prog2.Statements) != 0 {
		t.Fatalf("f(1 期望 0 条语句，实际 %d", len(prog2.Statements))
	}
	// 错误：被调用者不是标识符（P1 修复）。
	// 修复前：parseCall 对非标识符返回 nil 但不消费 '('，parsePostfix 在同一 token 上
	// 无限循环（曾 15s 超时挂死）。现在统一报错并消费 '('，用带超时的 goroutine 隔离验证。
	for _, input := range []string{"5()", "\"a\"()", "f()()", "true()", "[1]()"} {
		input := input
		t.Run("literal_call_"+input, func(t *testing.T) {
			progH, pH := prsXParseNoHang(t, input, 5*time.Second)
			prsXErrs(t, pH, "函数调用必须是标识符")
			if len(progH.Statements) != 0 {
				t.Fatalf("%s 期望 0 条语句，实际 %d", input, len(progH.Statements))
			}
		})
	}

	// 直接测 parseCall 的校验分支（函数入口，不依赖 parsePostfix）
	pCall := New(lexer.New("("))
	if got := pCall.parseCall(&ast.Integer{Value: 5}); got != nil {
		t.Fatalf("parseCall(非标识符) 期望 nil，实际 %T", got)
	}
	prsXErrs(t, pCall, "函数调用必须是标识符")

	// BUG: 以标识符为起点的方法链会生成内部虚拟调用 _value，泄漏到 AST
	progX, peX := prsXParse(t, "x.foo()")
	prsXNoErrs(t, peX)
	chain, ok := prsXOne(t, progX).(*ast.ExpressionStmt).Expr.(*ast.ChainCallExpr)
	if !ok || chain == nil {
		t.Fatalf("x.foo() 期望 *ast.ChainCallExpr，实际 %T", prsXOne(t, progX).(*ast.ExpressionStmt).Expr)
	}
	if len(chain.Calls) != 2 || chain.Calls[0].Function.Name != "_value" {
		t.Fatalf("x.foo() 期望首调用 _value，实际 %+v", chain.Calls)
	}
	if got := chain.String(); got != "_value(x).foo()" {
		t.Fatalf("x.foo() String: 期望 %q，实际 %q", "_value(x).foo()", got)
	}

	// 链式调用错误：点号后直接 EOF
	prog4, pe4 := prsXParse(t, "print(\"a\").")
	prsXErrs(t, pe4, "期望方法名")
	if len(prog4.Statements) != 1 {
		t.Fatalf("print(\"a\"). 期望保留 1 条语句，实际 %d", len(prog4.Statements))
	}
	if got := prog4.String(); got != "print(\"a\")" {
		t.Fatalf("print(\"a\"). 回退后 String: 期望 %q，实际 %q", "print(\"a\")", got)
	}

	// 链式调用错误：点号后是 (
	prog5, pe5 := prsXParse(t, "print(\"a\").()")
	prsXErrs(t, pe5, "期望方法名")
	_ = prog5

	// 链式调用错误：方法名后没有括号
	prog6, pe6 := prsXParse(t, "print(\"a\").upper")
	prsXErrs(t, pe6, "期望 '(' 开始方法调用")
	if got := prog6.String(); got != "print(\"a\")" {
		t.Fatalf("print(\"a\").upper 回退后 String: 期望 %q，实际 %q", "print(\"a\")", got)
	}

	// 链式调用错误：方法调用参数不完整
	prog7, pe7 := prsXParse(t, "print(\"a\").upper(")
	prsXErrs(t, pe7)
	_ = prog7

	// 字符串/列表作为链起点同样生成 _value
	prog8, pe8 := prsXParse(t, "\"a\".upper()")
	prsXNoErrs(t, pe8)
	chain8 := prsXOne(t, prog8).(*ast.ExpressionStmt).Expr.(*ast.ChainCallExpr)
	if got := chain8.String(); got != "_value(\"a\").upper()" {
		t.Fatalf("字符串链 String: 期望 %q，实际 %q", "_value(\"a\").upper()", got)
	}

	// 直接调用未导出的 parseMethodCall（生产代码中为死代码）
	pDirect := New(lexer.New("()"))
	expr := pDirect.parseMethodCall("foo")
	if expr == nil {
		t.Fatalf("parseMethodCall(\"foo\") 期望非 nil，错误: %v", pDirect.Errors())
	}
	if got := expr.String(); got != "foo()" {
		t.Fatalf("parseMethodCall String: 期望 %q，实际 %q", "foo()", got)
	}
	pBad := New(lexer.New("x"))
	if got := pBad.parseMethodCall("foo"); got != nil {
		t.Fatalf("parseMethodCall 非 ( 起点期望 nil，实际 %v", got)
	}
	prsXErrs(t, pBad, "期望 '(' 开始方法调用")

	// 直接调用 parseChainCall 的“只有一个调用”回退分支
	pOne := New(lexer.New("f"))
	left := &ast.CallExpr{Function: &ast.Identifier{Name: "f", StartPos: ast.Position{Line: 1, Column: 1}}}
	if got := pOne.parseChainCall(left); got == nil {
		t.Fatalf("单调用 parseChainCall 期望非 nil")
	}
	pVirt := New(lexer.New("x"))
	if got := pVirt.parseChainCall(&ast.Identifier{Name: "x", StartPos: ast.Position{Line: 1, Column: 1}}); got == nil {
		t.Fatalf("_value 单调用 parseChainCall 期望非 nil")
	} else if id, ok := got.(*ast.Identifier); !ok || id.Name != "x" {
		t.Fatalf("_value 单调用期望还原 Identifier x，实际 %T", got)
	}
	// 已有链且下一个 token 不是点号：应返回原链
	pChain := New(lexer.New("f"))
	chainIn := &ast.ChainCallExpr{Calls: []*ast.CallExpr{
		{Function: &ast.Identifier{Name: "f"}},
		{Function: &ast.Identifier{Name: "g"}},
	}}
	if got := pChain.parseChainCall(chainIn); got == nil {
		t.Fatalf("已有链 parseChainCall 期望非 nil")
	}
}

func TestPrsXListDictIndex(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"[]", "[]"},
		{"[1, 2, 3]", "[1, 2, 3]"},
		{"[[1], [2]]", "[[1], [2]]"},
		{"[\"a\", \"b\"]", "[\"a\", \"b\"]"},
		{"x = {}", "x = {}"},
		{"x = {\"a\": 1}", "x = {\"a\": 1}"},
		{"x = {1: 2}", "x = {1: 2}"},
		{"x = {true: 1}", "x = {true: 1}"}, // BUG: 布尔键检查用 key.String() 与 "true:" 比较，永远不成立
		{"a[0]", "a[0]"},
		{"a[i + 1]", "a[(i + 1)]"},
		{"a[0][1]", "a[0][1]"},
		{"d[\"k\"]", "d[\"k\"]"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言
	prog, p := prsXParse(t, "[1, 2 * 2, 3 + 3]")
	prsXNoErrs(t, p)
	list := prsXList(t, prsXOne(t, prog).(*ast.ExpressionStmt).Expr)
	if len(list.Elements) != 3 {
		t.Fatalf("列表元素数: 期望 3，实际 %d", len(list.Elements))
	}
	prsXBinary(t, list.Elements[1], "*")
	prsXBinary(t, list.Elements[2], "+")

	progD, pD := prsXParse(t, "var d = {\"one\": 1, \"two\": 2}")
	prsXNoErrs(t, pD)
	vdD := prsXVarDecl(t, prsXOne(t, progD))
	dict := prsXDict(t, vdD.Expr)
	if len(dict.Pairs) != 2 {
		t.Fatalf("字典键值对数: 期望 2，实际 %d", len(dict.Pairs))
	}
	for k, v := range dict.Pairs {
		if _, ok := k.(*ast.String); !ok {
			t.Fatalf("字典键期望 *ast.String，实际 %T", k)
		}
		if iv, ok := v.(*ast.Integer); !ok || iv == nil {
			t.Fatalf("字典值期望 *ast.Integer，实际 %T", v)
		}
	}

	// 错误：列表元素解析失败（尾随逗号）
	prog2, pe2 := prsXParse(t, "[1, 2,]")
	prsXErrs(t, pe2, "列表元素解析失败")
	// BUG: 解析失败返回 typed-nil *ast.List 表达式，仍被包进 ExpressionStmt
	if len(prog2.Statements) != 1 {
		t.Fatalf("[1, 2,] 期望 1 条语句（typed-nil 表达式），实际 %d", len(prog2.Statements))
	}
	es2 := prog2.Statements[0].(*ast.ExpressionStmt)
	if rv := reflect.ValueOf(es2.Expr); rv.Kind() != reflect.Ptr || !rv.IsNil() {
		t.Fatalf("期望 typed-nil *ast.List 表达式，实际 %T", es2.Expr)
	}

	// 错误：列表缺少 ]（parseListLiteral 返回 typed-nil *ast.List，被包进 ExpressionStmt）
	prog3, pe3 := prsXParse(t, "[1")
	prsXErrs(t, pe3, "列表字面量后期望是]")
	if len(prog3.Statements) != 1 {
		t.Fatalf("[1 期望 1 条语句（typed-nil 表达式），实际 %d", len(prog3.Statements))
	}
	es3, ok := prog3.Statements[0].(*ast.ExpressionStmt)
	if !ok || es3 == nil {
		t.Fatalf("[1 期望 ExpressionStmt，实际 %T", prog3.Statements[0])
	}
	if rv := reflect.ValueOf(es3.Expr); rv.Kind() != reflect.Ptr || !rv.IsNil() {
		t.Fatalf("[1 期望 typed-nil *ast.List 表达式，实际 %T", es3.Expr)
	}

	// 错误：字典多余逗号（必须放在表达式位置；直接以 { 开头会被当成代码块）
	prog4, pe4 := prsXParse(t, "x = {\"a\": 1,}")
	prsXErrs(t, pe4, "字典中多余的逗号")
	if len(prog4.Statements) != 1 {
		t.Fatalf("字典多余逗号期望 1 条语句，实际 %d", len(prog4.Statements))
	}
	as4, ok := prog4.Statements[0].(*ast.AssignStmt)
	if !ok || as4 == nil {
		t.Fatalf("字典多余逗号期望 AssignStmt，实际 %T", prog4.Statements[0])
	}
	if rv := reflect.ValueOf(as4.Expr); rv.Kind() != reflect.Ptr || !rv.IsNil() {
		t.Fatalf("字典多余逗号期望 typed-nil *ast.Dict 表达式，实际 %T", as4.Expr)
	}

	// 错误：字典缺少冒号
	_, pe5 := prsXParse(t, "x = {\"a\" 1}")
	prsXErrs(t, pe5, "字典键后期望冒号")
	// 错误：字典值缺失
	_, pe6 := prsXParse(t, "x = {\"a\": }")
	prsXErrs(t, pe6, "字典值解析失败")
	// 错误：字典缺少 }
	_, pe7 := prsXParse(t, "x = {\"a\": 1")
	prsXErrs(t, pe7, "字典字面量后")

	// 错误：下标为空
	prog8, pe8 := prsXParse(t, "a[]")
	prsXErrs(t, pe8, "下标表达式解析失败")
	if len(prog8.Statements) != 0 {
		t.Fatalf("a[] 期望 0 条语句，实际 %d", len(prog8.Statements))
	}
	// 错误：下标缺少 ]
	prog9, pe9 := prsXParse(t, "a[1")
	prsXErrs(t, pe9, "下标表达式后期望]")
	if len(prog9.Statements) != 0 {
		t.Fatalf("a[1 期望 0 条语句，实际 %d", len(prog9.Statements))
	}
}

func TestPrsXReturnBreakContinue(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"return 5", "return 5"},
		{"return 5;", "return 5"},
		{"return;", "return"},
		{"return 1 + 2", "return (1 + 2)"},
		{"break", "break"},
		{"break;", "break"},
		{"continue", "continue"},
		{"continue;", "continue"},
		{"if x { return 1 }", "if x {\n  return 1\n}"},
		{"if x { break } else { continue }", "if x {\n  break\n} else {\n  continue\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言：return 无值
	prog, p := prsXParse(t, "return;")
	prsXNoErrs(t, p)
	r := prsXOne(t, prog).(*ast.ReturnStmt)
	if r.Expr != nil {
		t.Fatalf("return; 的 Expr 期望 nil，实际 %T", r.Expr)
	}

	// 错误：return 后文件直接结束（无分号）
	prog2, pe2 := prsXParse(t, "return")
	prsXErrs(t, pe2, "表达式不完整，文件已结束")
	r2 := prsXOne(t, prog2).(*ast.ReturnStmt)
	if r2.Expr != nil {
		t.Fatalf("return 的 Expr 期望 nil，实际 %T", r2.Expr)
	}

	// break/continue 后紧跟别的语句
	prog3, p3 := prsXParse(t, "break 5")
	if len(prog3.Statements) != 2 {
		t.Fatalf("break 5 期望 2 条语句，实际 %d", len(prog3.Statements))
	}
	if _, ok := prog3.Statements[0].(*ast.BreakStmt); !ok {
		t.Fatalf("第一条期望 BreakStmt，实际 %T", prog3.Statements[0])
	}
	_ = p3
}

func TestPrsXBlocks(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"{}", "{\n  \n}"},
		{"{ var x = 1 }", "{\n  var x auto = 1\n}"},
		{"{ var x = 1; y = 2 }", "{\n  var x auto = 1\n  y = 2\n}"},
		{"{ { } }", "{\n  {\n  \n}\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言
	prog, p := prsXParse(t, "{ var x = 1; y = 2 }")
	prsXNoErrs(t, p)
	b := prsXOne(t, prog).(*ast.BlockStmt)
	if len(b.Stmts) != 2 {
		t.Fatalf("块语句数: 期望 2，实际 %d", len(b.Stmts))
	}

	// 错误：缺少 }
	prog2, pe2 := prsXParse(t, "{ var x = 1")
	prsXErrs(t, pe2, "代码块结束")
	if got := prog2.String(); got != "{\n  var x auto = 1\n}" {
		t.Fatalf("缺少 } 时 Program.String(): 期望 %q，实际 %q", "{\n  var x auto = 1\n}", got)
	}

	// 错误：块内非法 token（错误恢复不应挂起）
	prog3, pe3 := prsXParse(t, "{ @ }")
	prsXErrs(t, pe3, "期望表达式")
	if len(prog3.Statements) != 1 {
		t.Fatalf("{ @ } 期望 1 条语句，实际 %d", len(prog3.Statements))
	}
	if b3, ok := prog3.Statements[0].(*ast.BlockStmt); !ok || b3 == nil || len(b3.Stmts) != 0 {
		t.Fatalf("{ @ } 期望空 BlockStmt，实际 %T", prog3.Statements[0])
	}
}

// TestPrsXEmptyStatementsAndSemicolonAfterBlock 覆盖 P1 修复：语句位置的分号按空语句跳过。
// 修复前“块语句结束后紧跟分号”（尤其是块内嵌套：{ { }; }）会让 parseBlockStatement
// 在 recoverFromError 的语句边界判断上原地打转（死循环）。
func TestPrsXEmptyStatementsAndSemicolonAfterBlock(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"{};", "{\n  \n}"},              // 顶层块后跟分号
		{"{ { }; }", "{\n  {\n  \n}\n}"}, // 块内：内层块结束后紧跟分号
		{"{ ; }", "{\n  \n}"},            // 块内空语句
		{"{ ;; \n }", "{\n  \n}"},        // 连续空语句
		{"if x { } ;", "if x {\n  \n}"},  // 控制流语句后跟分号
		{"while x { };", "while x {\n  \n}"},
		{";", ""},  // 顶层空语句
		{";;", ""}, // 多个顶层空语句
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prog, p := prsXParseNoHang(t, c.input, 5*time.Second)
			prsXNoErrs(t, p)
			if got := prog.String(); got != c.want {
				t.Fatalf("input=%q Program.String(): 期望 %q，实际 %q", c.input, c.want, got)
			}
		})
	}

	// 结构断言：空语句不产生语句节点
	prog, p := prsXParseNoHang(t, "{ ; }", 5*time.Second)
	prsXNoErrs(t, p)
	b := prsXOne(t, prog).(*ast.BlockStmt)
	if len(b.Stmts) != 0 {
		t.Fatalf("{ ; } 期望空块，实际 %d 条语句", len(b.Stmts))
	}
}

func TestPrsXChromeHttpHost(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"chrome", "chrome  "},
		{"chrome \"start\" \"url\"", "chrome \"start\" \"url\" "},
		{"chrome start url=8080", "chrome \"start\" \"url=8080\" "},
		{"chrome \"a\", \"b\"", "chrome \"a\" \"b\" "},
		{"chrome \"a b\"", "chrome \"a b\" "},
		{"chrome 1 2", "chrome \"1\" \"2\" "},
		{"http get \"url\"", "http \"get\" \"url\" "},
		{"http", "http  "},
		{"host message \"hi\"", "host \"message\" \"hi\" "},
		{"host", "host  "},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 结构断言：chrome 参数
	prog, p := prsXParse(t, "chrome start url=8080")
	prsXNoErrs(t, p)
	cst := prsXOne(t, prog).(*ast.ChromeStmt)
	if len(cst.Args) != 2 {
		t.Fatalf("chrome 参数数: 期望 2，实际 %d", len(cst.Args))
	}
	for i, want := range []string{"start", "url=8080"} {
		s, ok := cst.Args[i].(*ast.String)
		if !ok || s == nil || s.Value != want {
			t.Fatalf("chrome 参数[%d]: 期望 String(%q)，实际 %T(%v)", i, want, cst.Args[i], cst.Args[i])
		}
	}
	// BUG: 参数节点的 StartPos 全部取解析结束后的当前 token 位置（EOF），丢失真实位置
	if cst.Args[0].Pos() != cst.Args[1].Pos() {
		t.Fatalf("chrome 参数位置当前实现应全部相同（EOF 位置），实际 %+v / %+v", cst.Args[0].Pos(), cst.Args[1].Pos())
	}

	// 多行：chrome 只消费同一行的参数
	prog2, p2 := prsXParse(t, "chrome \"a\"\nvar x = 1")
	prsXNoErrs(t, p2)
	if len(prog2.Statements) != 2 {
		t.Fatalf("多行 chrome 期望 2 条语句，实际 %d", len(prog2.Statements))
	}
	if c2, ok := prog2.Statements[0].(*ast.ChromeStmt); !ok || len(c2.Args) != 1 {
		t.Fatalf("多行 chrome 期望 1 个参数，实际 %T", prog2.Statements[0])
	}
	if _, ok := prog2.Statements[1].(*ast.VarDecl); !ok {
		t.Fatalf("多行 chrome 后第二条期望 VarDecl，实际 %T", prog2.Statements[1])
	}

	// http/host 结构断言
	prog3, p3 := prsXParse(t, "http get \"url\"")
	prsXNoErrs(t, p3)
	hst := prsXOne(t, prog3).(*ast.HttpStmt)
	if len(hst.Args) != 2 {
		t.Fatalf("http 参数数: 期望 2，实际 %d", len(hst.Args))
	}
	if hst.Args[0].String() != "\"get\"" {
		t.Fatalf("http 第一个参数期望 \"get\"，实际 %q", hst.Args[0].String())
	}
	if s, ok := hst.Args[0].(*ast.String); !ok || s.Value != "get" {
		t.Fatalf("http 第一个参数 Value 期望 get，实际 %T", hst.Args[0])
	}
	prog4, p4 := prsXParse(t, "host message \"hi\"")
	prsXNoErrs(t, p4)
	host := prsXOne(t, prog4).(*ast.HostStmt)
	if len(host.Args) != 2 || host.Args[1].String() != "\"hi\"" {
		t.Fatalf("host 参数异常: %v", host.Args)
	}
}

func TestPrsXChromeArgsReader(t *testing.T) {
	// 直接调用未导出的 readChromeArgs，覆盖逗号/等号/连续 token 分支
	p := New(lexer.New("a b=1, c 2"))
	args := p.readChromeArgs()
	want := []string{"a", "b=1", "c", "2"}
	if len(args) != len(want) {
		t.Fatalf("readChromeArgs 参数数: 期望 %d，实际 %d（%v）", len(want), len(args), args)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("readChromeArgs[%d]: 期望 %q，实际 %q（全部 %v）", i, want[i], args[i], args)
		}
	}

	// 空输入
	p2 := New(lexer.New(""))
	if got := p2.readChromeArgs(); len(got) != 0 {
		t.Fatalf("空输入 readChromeArgs 期望 0 参数，实际 %v", got)
	}
}

func TestPrsXErrorRecoveryAndStats(t *testing.T) {
	// 错误信息带行列前缀
	_, p := prsXParse(t, "var = 1")
	errs := p.Errors()
	joined := strings.Join(errs, "|")
	if !strings.Contains(joined, "第1行") {
		t.Fatalf("错误信息期望含行列前缀，实际 %v", errs)
	}

	// 太多错误时提前停止解析
	prog, pMany := prsXParse(t, "@ @ @ @ @ @ @")
	if len(pMany.Errors()) <= 5 {
		t.Fatalf("大量非法 token 期望错误数 >5，实际 %d", len(pMany.Errors()))
	}
	if len(prog.Statements) != 0 {
		t.Fatalf("大量非法 token 期望 0 条语句，实际 %d", len(prog.Statements))
	}

	// Cleanup 清空错误与 lexer
	p.Cleanup()
	if len(p.Errors()) != 0 {
		t.Fatalf("Cleanup 后 Errors 期望空，实际 %v", p.Errors())
	}
	if p.lexer != nil {
		t.Fatalf("Cleanup 后 lexer 期望 nil")
	}

	// CleanErrors 去重
	pDup := New(lexer.New(""))
	for i := 0; i < 3; i++ {
		pDup.addError("重复错误")
	}
	if len(pDup.Errors()) != 3 {
		t.Fatalf("期望 3 条重复错误，实际 %d", len(pDup.Errors()))
	}
	cleaned := pDup.CleanErrors()
	if len(cleaned) != 1 {
		t.Fatalf("CleanErrors 去重后期望 1 条，实际 %d（%v）", len(cleaned), cleaned)
	}
	// BUG: CleanErrors 名为清理但并不修改 p.errors
	if len(pDup.Errors()) != 3 {
		t.Fatalf("CleanErrors 后 Errors 仍应为 3（未真正清理），实际 %d", len(pDup.Errors()))
	}

	// CleanErrors 截断（>5 条唯一错误）
	pTrunc := New(lexer.New(""))
	for i := 0; i < 8; i++ {
		pTrunc.addError("唯一错误%d", i)
	}
	trunc := pTrunc.CleanErrors()
	if len(trunc) != 6 {
		t.Fatalf("CleanErrors 截断后期望 6 条（5+提示），实际 %d（%v）", len(trunc), trunc)
	}
	if trunc[5] != "... 还有更多错误" {
		t.Fatalf("CleanErrors 最后一条期望 %q，实际 %q", "... 还有更多错误", trunc[5])
	}

	// CleanErrors 空错误
	pEmpty := New(lexer.New(""))
	if got := pEmpty.CleanErrors(); len(got) != 0 {
		t.Fatalf("空错误 CleanErrors 期望 0，实际 %v", got)
	}

	// 深度限制：checkDepth 为 > 判断，depth=1001 时失败
	pDepth := New(lexer.New("var x = 1"))
	pDepth.depth = maxParseDepth + 1
	if prog := pDepth.ParseProgram(); prog != nil {
		t.Fatalf("depth=%d 时 ParseProgram 期望 nil，实际 %+v", pDepth.depth, prog)
	}
	prsXErrs(t, pDepth, "解析递归深度超过限制")

	// 空输入：没有任何语句也不报错（ParseProgram 循环条件直接跳过）
	progEmpty, pEmptyInput := prsXParse(t, "")
	if len(pEmptyInput.Errors()) != 0 {
		t.Fatalf("空输入期望 0 错误，实际 %v", pEmptyInput.Errors())
	}
	if len(progEmpty.Statements) != 0 {
		t.Fatalf("空输入期望 0 条语句，实际 %d", len(progEmpty.Statements))
	}

	// 表达式错误分类（空输入不会进入 parseExpression，故不在此表）
	for _, c := range []struct {
		input string
		sub   string
	}{
		{")", "表达式不完整"},
		{"]", "表达式不完整"},
		{"}", "表达式不完整"},
		// 语句位置的分号现在是“空语句”，不再报错；该错误分类改由表达式位置触发
		{"f(;)", "表达式不能以分号开始"},
		{":", "无法解析表达式"},
	} {
		c := c
		t.Run("expr_err_"+c.input, func(t *testing.T) {
			_, p := prsXParse(t, c.input)
			prsXErrs(t, p, c.sub)
		})
	}

	// 整数溢出错误：parseInteger 返回未类型化的 nil 接口，因此不产生语句
	progBig, pBig := prsXParse(t, "9999999999999999999999")
	prsXErrs(t, pBig, "无法解析整数")
	if len(progBig.Statements) != 0 {
		t.Fatalf("整数溢出期望 0 条语句，实际 %d", len(progBig.Statements))
	}

	// 直接覆盖 parseInteger / parseFloat 的错误分支
	pInt := New(lexer.New(""))
	pInt.curTok = lexer.Token{Type: lexer.TokenInt, Literal: "abc"}
	if got := pInt.parseInteger(); got != nil {
		t.Fatalf("parseInteger 非法字面量期望 nil，实际 %v", got)
	}
	prsXErrs(t, pInt, "无法解析整数")
	pFloat := New(lexer.New(""))
	pFloat.curTok = lexer.Token{Type: lexer.TokenFloat, Literal: "abc"}
	if got := pFloat.parseFloat(); got != nil {
		t.Fatalf("parseFloat 非法字面量期望 nil，实际 %v", got)
	}
	prsXErrs(t, pFloat, "无法解析浮点数")

	// 直接覆盖 expect 的自定义消息分支
	pExp := New(lexer.New("x"))
	_ = pExp.expect(lexer.TokenRParen, "自定义期望")
	prsXErrs(t, pExp, "自定义期望")

	// 直接覆盖 bool 解析
	pBool := New(lexer.New("true"))
	if got := pBool.parseBoolean(); got == nil || got.String() != "true" {
		t.Fatalf("parseBoolean 期望 true，实际 %v", got)
	}
}

func TestPrsXMalformedNoPanic(t *testing.T) {
	inputs := []string{
		"if", "if x", "if x {", "if", "while", "while x", "while x {",
		"for", "for i", "for i in", "switch", "switch x", "switch x {",
		"var", "var x:", "var x =", "x =", "x[", "a[", "f(", "f(1",
		"[", "[1", "{", "{\"a\"", "{\"a\":", "{\"a\": 1", "(1", "1 +", "!", "-",
		"a.", "a.b(", "a.b(", "x.foo", "x.foo(", "[1, 2,]", "{\"a\": 1,}",
		"if x { @ }", "{ @ }", "@", "1 = 2", "x += 1", "for = 1; ; { }",
		"for i = 0;", "for i = 0; i < 5;", "for i = 0; i < 5; @ { }",
		"for ; ; ) { }", "if x { 1 } elif { 2 }", "if x { 1 } else 2",
		"switch x { case : 1 }", "switch x { case 1 2 }", "switch x { default 1 }",
	}
	for _, input := range inputs {
		input := input
		t.Run(input, func(t *testing.T) {
			prog, p := prsXParse(t, input)
			if len(p.Errors()) == 0 {
				t.Fatalf("input=%q 期望有解析错误", input)
			}
			// 只做类型/数量安全断言，不调用可能 panic 的 Program.String()
			for i, stmt := range prog.Statements {
				if stmt == nil {
					t.Fatalf("input=%q 语句[%d] 是 nil 接口", input, i)
				}
			}
		})
	}
}

func TestPrsXUnterminatedStringAccepted(t *testing.T) {
	// BUG: 未闭合字符串被词法器原样接受，解析器不报错
	prog, p := prsXParse(t, "var x = \"abc")
	if len(p.Errors()) != 0 {
		t.Fatalf("未闭合字符串期望被静默接受（0 错误），实际 %v", p.Errors())
	}
	if got := prog.String(); got != "var x auto = \"abc\"" {
		t.Fatalf("未闭合字符串 Program.String(): 期望 %q，实际 %q", "var x auto = \"abc\"", got)
	}
}

func TestPrsXNumericLiterals(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"var x = 3.14", "var x auto = 3.14"},
		{"var x = .5", "var x auto = 0.5"},
		{"var x = 1.", "var x auto = 1"}, // 词法给 INT "1."，由 parseFloat 解析成 1
		{"x = 0.0", "x = 0"},
		{"1.5 + 2.5", "(1.5 + 2.5)"},
		{"x = 2.5 * 2", "x = (2.5 * 2)"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 直接覆盖 parseInteger 的“字面量含小数点转 parseFloat”分支
	p := New(lexer.New(""))
	p.curTok = lexer.Token{Type: lexer.TokenInt, Literal: "1.5"}
	got := p.parseInteger()
	if got == nil || got.String() != "1.5" {
		t.Fatalf("parseInteger(\"1.5\") 期望 Float 1.5，实际 %v", got)
	}
	if _, ok := got.(*ast.Float); !ok {
		t.Fatalf("期望 *ast.Float，实际 %T", got)
	}

	// 直接覆盖 parseDictLiteral 的“非 { 起点”失败分支
	pD := New(lexer.New("x"))
	if got := pD.parseDictLiteral(); got != nil {
		t.Fatalf("parseDictLiteral 非 { 起点期望 nil，实际 %v", got)
	}
	prsXErrs(t, pD, "字典开始")
}

func TestPrsXDanglingOperators(t *testing.T) {
	inputs := []string{
		"a ||", "a &&", "a ==", "a !=", "a <", "a >=",
		"a +", "a -", "a *", "a /", "a %",
	}
	for _, input := range inputs {
		input := input
		t.Run(input, func(t *testing.T) {
			prog, p := prsXParse(t, input)
			prsXErrs(t, p)
			if len(prog.Statements) != 1 {
				t.Fatalf("input=%q 期望保留 1 条左操作数语句，实际 %d", input, len(prog.Statements))
			}
			if got := prog.Statements[0].String(); got != "a" {
				t.Fatalf("input=%q 期望回退为 %q，实际 %q", input, "a", got)
			}
		})
	}
}

func TestPrsXChainStarts(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"[1].len()", "_value([1]).len()"},
		{"(x).foo()", "_value(x).foo()"},
		{"true.foo()", "_value(true).foo()"},
		{"x = {}.len()", "x = _value({}).len()"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.input, func(t *testing.T) {
			prsXStmtStr(t, c.input, c.want)
		})
	}

	// 数字字面量后接点号：parsePostfix 对 Integer/Float 直接回退，不进入链式调用
	prog, p := prsXParse(t, "5 .foo()")
	prsXErrs(t, p)
	if len(prog.Statements) != 1 || prog.Statements[0].String() != "5" {
		t.Fatalf("5 .foo() 期望只保留整数 5，实际 %d 条", len(prog.Statements))
	}
}

// TestPrsXChineseIdentifierAndApostropheScript 是词法 P1 修复（UTF-8 标识符、引号内单引号）
// 在解析层的集成回归：中文变量名 + 含 it's 的字符串 + 反引号 xpath（内部含单/双引号）。
func TestPrsXChineseIdentifierAndApostropheScript(t *testing.T) {
	input := "var \u53d8\u91cf = \"it's \u4e2d\u6587\"\nprint(\u53d8\u91cf)\nchrome click=`//*[@id='a']`"
	prog, p := prsXParseNoHang(t, input, 5*time.Second)
	prsXNoErrs(t, p)

	if len(prog.Statements) != 3 {
		t.Fatalf("期望 3 条语句，实际 %d", len(prog.Statements))
	}

	vd := prsXVarDecl(t, prog.Statements[0])
	if vd.Name == nil || vd.Name.Name != "\u53d8\u91cf" {
		t.Fatalf("中文变量名: 期望 %q，实际 %+v", "\u53d8\u91cf", vd.Name)
	}
	s, ok := vd.Expr.(*ast.String)
	if !ok || s == nil || s.Value != "it's \u4e2d\u6587" {
		t.Fatalf("字符串字面量: 期望 %q，实际 %T(%v)", "it's \u4e2d\u6587", vd.Expr, vd.Expr)
	}

	call := prsXCall(t, prog.Statements[1].(*ast.ExpressionStmt).Expr)
	if len(call.Args) != 1 {
		t.Fatalf("print 参数数: 期望 1，实际 %d", len(call.Args))
	}
	prsXIdent(t, call.Args[0], "\u53d8\u91cf")

	cst := prog.Statements[2].(*ast.ChromeStmt)
	if len(cst.Args) != 1 {
		t.Fatalf("chrome 参数数: 期望 1，实际 %d", len(cst.Args))
	}
	if cs, ok := cst.Args[0].(*ast.String); !ok || cs.Value != "click=//*[@id='a']" {
		t.Fatalf("chrome 参数: 期望 %q，实际 %T(%v)", "click=//*[@id='a']", cst.Args[0], cst.Args[0])
	}
}

// TestPrsXDictAndCaseEdges 覆盖字典/下标/case 体的边界错误路径。
func TestPrsXDictAndCaseEdges(t *testing.T) {
	// 错误：字典键解析失败（@{）
	prog, pe := prsXParse(t, "x = {@: 1}")
	prsXErrs(t, pe, "字典键解析失败")
	if len(prog.Statements) != 1 {
		t.Fatalf("x = {@: 1} 期望 1 条语句，实际 %d", len(prog.Statements))
	}
	as, ok := prog.Statements[0].(*ast.AssignStmt)
	if !ok || as == nil {
		t.Fatalf("期望 AssignStmt，实际 %T", prog.Statements[0])
	}
	if rv := reflect.ValueOf(as.Expr); rv.Kind() != reflect.Ptr || !rv.IsNil() {
		t.Fatalf("期望 typed-nil 表达式，实际 %T", as.Expr)
	}

	// case 体内非法 token：parseStatementBlock 跳过 nil 语句后继续解析下一个 case
	prog2, pe2 := prsXParse(t, "switch x { case 1: @ case 2: 2 }")
	prsXErrs(t, pe2)
	sw := prsXSwitch(t, prsXOne(t, prog2))
	if len(sw.Cases) != 2 {
		t.Fatalf("case 数量: 期望 2，实际 %d", len(sw.Cases))
	}
	if len(sw.Cases[0].Body.Stmts) != 0 {
		t.Fatalf("case 1 体期望 0 条语句，实际 %d", len(sw.Cases[0].Body.Stmts))
	}
	if len(sw.Cases[1].Body.Stmts) != 1 {
		t.Fatalf("case 2 体期望 1 条语句，实际 %d", len(sw.Cases[1].Body.Stmts))
	}

	// 下标解析失败后的两种恢复路径
	prog3, pe3 := prsXParse(t, "a[+ 1]")
	prsXErrs(t, pe3)
	if len(prog3.Statements) != 0 {
		t.Fatalf("a[+ 1] 期望 0 条语句，实际 %d", len(prog3.Statements))
	}
	prog4, pe4 := prsXParse(t, "a[1 @]")
	prsXErrs(t, pe4, "下标表达式后期望]")
	if len(prog4.Statements) != 0 {
		t.Fatalf("a[1 @] 期望 0 条语句，实际 %d", len(prog4.Statements))
	}
}
