package ast

// 本文件为 dsl/ast 的补充白盒测试（符号前缀 astX），只新增测试，不改产品代码。
// String() 断言逐字符精确；发现格式缺陷处用 // BUG: 标注并写入 findings。
// 注意：ast 包当前没有 TokenLiteral() 方法（Node 接口只有 Pos()/String()）。

import (
	"strings"
	"testing"
)

func astXPos(line, col int) Position { return Position{Line: line, Column: col} }

func astXInt(v int64) *Integer { return &Integer{StartPos: astXPos(1, 1), Value: v} }
func astXStr(s string) *String { return &String{StartPos: astXPos(1, 1), Value: s} }
func astXBool(b bool) *Boolean { return &Boolean{StartPos: astXPos(1, 1), Value: b} }
func astXIdent(n string) *Identifier {
	return &Identifier{StartPos: astXPos(1, 1), Name: n}
}

func astXBlock(stmts ...Statement) *BlockStmt { return &BlockStmt{Stmts: stmts} }
func astXStmtInt(v int64) Statement           { return &ExpressionStmt{Expr: astXInt(v)} }

// astXNodes 是全部节点类型（用于接口/零值 Pos 检查）。
func astXNodes() []Node {
	return []Node{
		&Program{}, &ExpressionStmt{}, &Identifier{}, &Integer{}, &Float{}, &String{},
		&Boolean{}, &BinaryExpr{}, &UnaryExpr{}, &CallExpr{}, &AssignStmt{}, &VarDecl{},
		&BlockStmt{}, &IfStmt{}, &WhileStmt{}, &BreakStmt{}, &ContinueStmt{}, &ReturnStmt{},
		&ForStmt{}, &List{}, &IndexExpr{}, &Dict{}, &IndexAssignStmt{}, &ChainCallExpr{},
		&SwitchStmt{}, &CaseClause{}, &PostfixExpr{}, &ForInStmt{}, &WhileInStmt{},
		&ChromeStmt{}, &HttpStmt{}, &HostStmt{},
	}
}

func TestAstXAllNodesImplementNode(t *testing.T) {
	for _, n := range astXNodes() {
		if n == nil {
			t.Fatal("节点不应为 nil")
		}
		_ = n.Pos()
	}
}

func TestAstXPos(t *testing.T) {
	pos := astXPos(7, 9)
	cases := []struct {
		name string
		node Node
	}{
		{"Program", &Program{StartPos: pos}},
		{"ExpressionStmt", &ExpressionStmt{StartPos: pos}},
		{"Identifier", &Identifier{StartPos: pos}},
		{"Integer", &Integer{StartPos: pos}},
		{"Float", &Float{StartPos: pos}},
		{"String", &String{StartPos: pos}},
		{"Boolean", &Boolean{StartPos: pos}},
		{"BinaryExpr", &BinaryExpr{StartPos: pos}},
		{"UnaryExpr", &UnaryExpr{StartPos: pos}},
		{"CallExpr", &CallExpr{StartPos: pos}},
		{"AssignStmt", &AssignStmt{StartPos: pos}},
		{"VarDecl", &VarDecl{StartPos: pos}},
		{"BlockStmt", &BlockStmt{StartPos: pos}},
		{"IfStmt", &IfStmt{StartPos: pos}},
		{"WhileStmt", &WhileStmt{StartPos: pos}},
		{"BreakStmt", &BreakStmt{StartPos: pos}},
		{"ContinueStmt", &ContinueStmt{StartPos: pos}},
		{"ReturnStmt", &ReturnStmt{StartPos: pos}},
		{"ForStmt", &ForStmt{StartPos: pos}},
		{"List", &List{StartPos: pos}},
		{"IndexExpr", &IndexExpr{StartPos: pos}},
		{"Dict", &Dict{StartPos: pos}},
		{"IndexAssignStmt", &IndexAssignStmt{StartPos: pos}},
		{"ChainCallExpr", &ChainCallExpr{StartPos: pos}},
		{"SwitchStmt", &SwitchStmt{StartPos: pos}},
		{"CaseClause", &CaseClause{StartPos: pos}},
		{"PostfixExpr", &PostfixExpr{StartPos: pos}},
		{"ForInStmt", &ForInStmt{StartPos: pos}},
		{"WhileInStmt", &WhileInStmt{StartPos: pos}},
		{"ChromeStmt", &ChromeStmt{StartPos: pos}},
		{"HttpStmt", &HttpStmt{StartPos: pos}},
		{"HostStmt", &HostStmt{StartPos: pos}},
	}
	if len(cases) != 32 {
		t.Fatalf("应有 32 个节点类型，实际 %d", len(cases))
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if got := c.node.Pos(); got != pos {
				t.Fatalf("%s.Pos(): 期望 %+v，实际 %+v", c.name, pos, got)
			}
		})
	}

	// 零值位置
	for _, n := range astXNodes() {
		if got := n.Pos(); got != (Position{}) {
			t.Fatalf("零值节点 Pos(): 期望 {0 0}，实际 %+v（类型 %T）", got, n)
		}
	}
}

func TestAstXProgramString(t *testing.T) {
	if got := (&Program{}).String(); got != "" {
		t.Fatalf("空 Program.String(): 期望 \"\"，实际 %q", got)
	}
	if got := (&Program{Statements: []Statement{}}).String(); got != "" {
		t.Fatalf("空语句列表 Program.String(): 期望 \"\"，实际 %q", got)
	}

	// BUG: 多条语句直接拼接，无换行/分号分隔
	prog := &Program{Statements: []Statement{
		&VarDecl{StartPos: astXPos(1, 1), Name: astXIdent("x"), Type: "int", Expr: astXInt(1)},
		&AssignStmt{StartPos: astXPos(1, 1), Left: astXIdent("y"), Expr: astXInt(2)},
	}}
	if got := prog.String(); got != "var x int = 1y = 2" {
		t.Fatalf("Program.String(): 期望 %q，实际 %q", "var x int = 1y = 2", got)
	}

	printCall := &CallExpr{Function: astXIdent("print"), Args: []Expression{astXInt(1)}}
	prog2 := &Program{Statements: []Statement{
		&ExpressionStmt{Expr: printCall},
		&BlockStmt{Stmts: []Statement{&BreakStmt{}}},
	}}
	if got := prog2.String(); got != "print(1){\n  break\n}" {
		t.Fatalf("Program.String() 2: 期望 %q，实际 %q", "print(1){\n  break\n}", got)
	}
}

func TestAstXExpressionString(t *testing.T) {
	binNestedRight := &BinaryExpr{
		Left:  astXIdent("x"),
		Op:    "+",
		Right: &BinaryExpr{Left: astXIdent("y"), Op: "*", Right: astXIdent("z")},
	}
	binWithUnary := &BinaryExpr{
		Left:  &UnaryExpr{Op: "-", Expr: astXInt(5)},
		Op:    "*",
		Right: astXInt(2),
	}
	binLogical := &BinaryExpr{
		Left:  astXIdent("x"),
		Op:    "||",
		Right: &BinaryExpr{Left: astXIdent("a"), Op: "&&", Right: astXIdent("b")},
	}
	unaryNested := &UnaryExpr{Op: "!", Expr: &UnaryExpr{Op: "-", Expr: astXIdent("a")}}
	callNested := &CallExpr{Function: astXIdent("f"), Args: []Expression{
		&CallExpr{Function: astXIdent("g"), Args: []Expression{astXInt(1)}},
	}}
	callUnary := &CallExpr{Function: astXIdent("f"), Args: []Expression{
		&UnaryExpr{Op: "!", Expr: astXIdent("x")},
	}}
	listNested := &List{Elements: []Expression{
		&List{Elements: []Expression{astXInt(1)}},
		&List{Elements: []Expression{astXInt(2)}},
	}}
	indexExpr := &IndexExpr{
		Left:  astXIdent("a"),
		Index: &BinaryExpr{Left: astXIdent("i"), Op: "+", Right: astXInt(1)},
	}
	dictSingle := &Dict{Pairs: map[Expression]Expression{astXStr("a"): astXInt(1)}}
	dictIntKey := &Dict{Pairs: map[Expression]Expression{astXInt(1): astXStr("v")}}
	dictBoolKey := &Dict{Pairs: map[Expression]Expression{astXBool(true): astXInt(1)}}
	postfixIndex := &PostfixExpr{
		Left: &IndexExpr{Left: astXIdent("a"), Index: astXInt(0)},
		Op:   "++",
	}
	chainSingle := &ChainCallExpr{Calls: []*CallExpr{{Function: astXIdent("f")}}}
	chainTwo := &ChainCallExpr{Calls: []*CallExpr{
		{Function: astXIdent("print"), Args: []Expression{astXStr("a")}},
		{Function: astXIdent("upper")},
	}}
	chainThree := &ChainCallExpr{Calls: []*CallExpr{
		{Function: astXIdent("a")},
		{Function: astXIdent("b"), Args: []Expression{astXInt(1)}},
		{Function: astXIdent("c")},
	}}

	cases := []struct {
		name string
		node Node
		want string
	}{
		{"Identifier", astXIdent("myVar"), "myVar"},
		{"Identifier empty", astXIdent(""), ""},
		{"Integer zero", astXInt(0), "0"},
		{"Integer positive", astXInt(123), "123"},
		{"Integer negative", astXInt(-42), "-42"},
		{"Integer max", astXInt(9223372036854775807), "9223372036854775807"},
		{"Float 3.14", &Float{Value: 3.14}, "3.14"},
		{"Float zero", &Float{Value: 0}, "0"},
		{"Float negative", &Float{Value: -2.5}, "-2.5"},
		{"Float integral", &Float{Value: 1.0}, "1"},
		{"Float exponent", &Float{Value: 1000000}, "1e+06"},
		{"Float small", &Float{Value: 0.0001}, "0.0001"},
		{"String plain", astXStr("abc"), `"abc"`},
		{"String empty", astXStr(""), `""`},
		{"String with space", astXStr("hello world"), `"hello world"`},
		// BUG: String() 不做内部引号/换行转义，输出不是合法的词法字面量
		{"String with inner quotes", astXStr(`a"b`), `"a"b"`},
		{"String with newline", astXStr("a\nb"), "\"a\nb\""},
		{"Boolean true", astXBool(true), "true"},
		{"Boolean false", astXBool(false), "false"},
		{"Binary plus", &BinaryExpr{Left: astXIdent("x"), Op: "+", Right: astXIdent("y")}, "(x + y)"},
		{"Binary nested right", binNestedRight, "(x + (y * z))"},
		{"Binary with unary", binWithUnary, "((-5) * 2)"},
		{"Binary logical", binLogical, "(x || (a && b))"},
		{"Unary not", &UnaryExpr{Op: "!", Expr: astXIdent("flag")}, "(!flag)"},
		{"Unary minus", &UnaryExpr{Op: "-", Expr: astXInt(15)}, "(-15)"},
		{"Unary nested", unaryNested, "(!(-a))"},
		{"Call no args", &CallExpr{Function: astXIdent("f")}, "f()"},
		{"Call empty args slice", &CallExpr{Function: astXIdent("f"), Args: []Expression{}}, "f()"},
		{"Call args", &CallExpr{Function: astXIdent("add"), Args: []Expression{astXInt(1), astXStr("a")}}, `add(1, "a")`},
		{"Call nested arg", callNested, "f(g(1))"},
		{"Call unary arg", callUnary, "f((!x))"},
		{"List empty", &List{}, "[]"},
		{"List empty slice", &List{Elements: []Expression{}}, "[]"},
		{"List ints", &List{Elements: []Expression{astXInt(1), astXInt(2), astXInt(3)}}, "[1, 2, 3]"},
		{"List nested", listNested, "[[1], [2]]"},
		{"List strings", &List{Elements: []Expression{astXStr("a"), astXStr("b")}}, `["a", "b"]`},
		{"Index", &IndexExpr{Left: astXIdent("a"), Index: astXInt(0)}, "a[0]"},
		{"Index expr", indexExpr, "a[(i + 1)]"},
		{"Dict nil pairs", &Dict{}, "{}"},
		{"Dict empty pairs", &Dict{Pairs: map[Expression]Expression{}}, "{}"},
		{"Dict single", dictSingle, `{"a": 1}`},
		{"Dict int key", dictIntKey, `{1: "v"}`},
		{"Dict bool key", dictBoolKey, "{true: 1}"},
		{"Postfix inc", &PostfixExpr{Left: astXIdent("i"), Op: "++"}, "(i++)"},
		{"Postfix dec", &PostfixExpr{Left: astXIdent("i"), Op: "--"}, "(i--)"},
		{"Postfix index", postfixIndex, "(a[0]++)"},
		{"Chain empty", &ChainCallExpr{}, ""},
		{"Chain single", chainSingle, "f()"},
		{"Chain two", chainTwo, `print("a").upper()`},
		{"Chain three", chainThree, "a().b(1).c()"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if got := c.node.String(); got != c.want {
				t.Fatalf("%s.String(): 期望 %q，实际 %q", c.name, c.want, got)
			}
		})
	}
}

func TestAstXDictMultiplePairs(t *testing.T) {
	d := &Dict{Pairs: map[Expression]Expression{
		astXStr("a"): astXInt(1),
		astXStr("b"): astXInt(2),
	}}
	got := d.String()
	if !strings.HasPrefix(got, "{") || !strings.HasSuffix(got, "}") {
		t.Fatalf("Dict.String() 括号格式错误: %q", got)
	}
	for _, part := range []string{`"a": 1`, `"b": 2`} {
		if !strings.Contains(got, part) {
			t.Fatalf("Dict.String() 缺少 %q: %q", part, got)
		}
	}
	if strings.Count(got, ":") != 2 {
		t.Fatalf("Dict.String() 应有 2 个冒号: %q", got)
	}
}

func TestAstXStatementString(t *testing.T) {
	printIBody := astXBlock(&ExpressionStmt{Expr: &CallExpr{Function: astXIdent("print"), Args: []Expression{astXIdent("i")}}})
	ifNoElse := &IfStmt{
		Condition: astXIdent("flag"),
		Then:      astXBlock(&ReturnStmt{Expr: astXInt(1)}),
	}
	ifElse := &IfStmt{
		Condition: &BinaryExpr{Left: astXIdent("x"), Op: "<", Right: astXInt(1)},
		Then:      astXBlock(&BreakStmt{}),
		Else:      astXBlock(&ContinueStmt{}),
	}
	ifElseIf := &IfStmt{
		Condition: astXIdent("a"),
		Then:      astXBlock(&BreakStmt{}),
		Else: &IfStmt{
			Condition: astXIdent("b"),
			Then:      astXBlock(&ContinueStmt{}),
		},
	}
	whileStmt := &WhileStmt{
		Condition: astXIdent("i"),
		Body:      astXBlock(&ExpressionStmt{Expr: astXIdent("i")}),
	}
	forFull := &ForStmt{
		Init: &VarDecl{Name: astXIdent("i"), Type: "int", Expr: astXInt(0)},
		Cond: &BinaryExpr{Left: astXIdent("i"), Op: "<", Right: astXInt(5)},
		Post: &ExpressionStmt{Expr: &PostfixExpr{Left: astXIdent("i"), Op: "++"}},
		Body: printIBody,
	}
	forEmpty := &ForStmt{Body: astXBlock()}
	forInitOnly := &ForStmt{Init: &AssignStmt{Left: astXIdent("i"), Expr: astXInt(0)}, Body: astXBlock()}
	forCondPost := &ForStmt{
		Cond: astXIdent("ok"),
		Post: &AssignStmt{Left: astXIdent("i"), Expr: &BinaryExpr{Left: astXIdent("i"), Op: "+", Right: astXInt(1)}},
		Body: astXBlock(),
	}
	forInTwo := &ForInStmt{
		VarNames:  []*Identifier{astXIdent("k"), astXIdent("v")},
		Container: astXIdent("list"),
		Body:      astXBlock(&AssignStmt{Left: astXIdent("x"), Expr: astXInt(1)}),
	}
	forInOne := &ForInStmt{
		VarNames:  []*Identifier{astXIdent("x")},
		Container: &List{Elements: []Expression{astXInt(1), astXInt(2)}},
		Body:      astXBlock(),
	}
	whileInTwo := &WhileInStmt{
		VarNames:  []*Identifier{astXIdent("k"), astXIdent("v")},
		Container: astXIdent("dict"),
		Body:      astXBlock(&BreakStmt{}),
	}
	whileInOne := &WhileInStmt{
		VarNames:  []*Identifier{astXIdent("v")},
		Container: astXIdent("list"),
		Body:      astXBlock(),
	}

	cases := []struct {
		name string
		node Node
		want string
	}{
		{"ExpressionStmt", &ExpressionStmt{Expr: astXIdent("x")}, "x"},
		{"ExpressionStmt call", &ExpressionStmt{Expr: &CallExpr{Function: astXIdent("print"), Args: []Expression{astXStr("hi")}}}, `print("hi")`},
		{"Assign", &AssignStmt{Left: astXIdent("x"), Expr: astXInt(20)}, "x = 20"},
		{"Assign expr", &AssignStmt{Left: astXIdent("x"), Expr: &BinaryExpr{Left: astXIdent("x"), Op: "+", Right: astXInt(1)}}, "x = (x + 1)"},
		{"Var with init", &VarDecl{Name: astXIdent("x"), Type: "int", Expr: astXInt(10)}, "var x int = 10"},
		{"Var without init", &VarDecl{Name: astXIdent("y"), Type: "auto"}, "var y auto"},
		// BUG: Type 为空时输出 "var x " 带尾随空格
		{"Var empty type", &VarDecl{Name: astXIdent("x")}, "var x "},
		{"Var empty type with init", &VarDecl{Name: astXIdent("x"), Expr: astXInt(1)}, "var x  = 1"},
		{"Block empty", &BlockStmt{}, "{\n  \n}"},
		{"Block one", &BlockStmt{Stmts: []Statement{&BreakStmt{}}}, "{\n  break\n}"},
		{"Block two", &BlockStmt{Stmts: []Statement{
			&VarDecl{Name: astXIdent("x"), Type: "int", Expr: astXInt(1)},
			&AssignStmt{Left: astXIdent("y"), Expr: astXInt(2)},
		}}, "{\n  var x int = 1\n  y = 2\n}"},
		{"If no else", ifNoElse, "if flag {\n  return 1\n}"},
		{"If else block", ifElse, "if (x < 1) {\n  break\n} else {\n  continue\n}"},
		{"If else if", ifElseIf, "if a {\n  break\n} else if b {\n  continue\n}"},
		{"While", whileStmt, "while i {\n  i\n}"},
		{"Break", &BreakStmt{}, "break"},
		{"Continue", &ContinueStmt{}, "continue"},
		{"Return value", &ReturnStmt{Expr: astXInt(42)}, "return 42"},
		{"Return no value", &ReturnStmt{}, "return"},
		{"For full", forFull, "for var i int = 0; (i < 5); (i++) {\n  print(i)\n}"},
		{"For empty", forEmpty, "for ; ;  {\n  \n}"},
		{"For init only", forInitOnly, "for i = 0; ;  {\n  \n}"},
		{"For cond post", forCondPost, "for ; ok; i = (i + 1) {\n  \n}"},
		{"IndexAssign", &IndexAssignStmt{
			Target: &IndexExpr{Left: astXIdent("a"), Index: astXInt(0)},
			Expr:   astXInt(1),
		}, "a[0] = 1"},
		{"IndexAssign string", &IndexAssignStmt{
			Target: &IndexExpr{Left: astXIdent("d"), Index: astXStr("k")},
			Expr:   astXStr("v"),
		}, `d["k"] = "v"`},
		{"ForIn two vars", forInTwo, "for k, v in list {\n  x = 1\n}"},
		{"ForIn one var", forInOne, "for x in [1, 2] {\n  \n}"},
		{"WhileIn two vars", whileInTwo, "while k, v in dict {\n  break\n}"},
		{"WhileIn one var", whileInOne, "while v in list {\n  \n}"},
		{"Chrome empty", &ChromeStmt{}, "chrome  "},
		{"Chrome one arg", &ChromeStmt{Args: []Expression{astXStr("start")}}, `chrome "start" `},
		{"Chrome two args", &ChromeStmt{Args: []Expression{astXStr("start"), astXInt(8080)}}, `chrome "start" 8080 `},
		{"Http empty", &HttpStmt{}, "http  "},
		{"Http args", &HttpStmt{Args: []Expression{astXStr("get"), astXStr("url")}}, `http "get" "url" `},
		{"Host empty", &HostStmt{}, "host  "},
		{"Host args", &HostStmt{Args: []Expression{astXStr("message"), astXStr("hi")}}, `host "message" "hi" `},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if got := c.node.String(); got != c.want {
				t.Fatalf("%s.String(): 期望 %q，实际 %q", c.name, c.want, got)
			}
		})
	}
}

func TestAstXSwitchAndCaseString(t *testing.T) {
	switchOneCase := &SwitchStmt{
		Expr:  astXIdent("x"),
		Cases: []*CaseClause{{Values: []Expression{astXInt(1)}, Body: astXBlock(astXStmtInt(1))}},
	}
	switchTwoCases := &SwitchStmt{
		Expr: astXIdent("x"),
		Cases: []*CaseClause{
			{Values: []Expression{astXInt(1), astXInt(2)}, Body: astXBlock(astXStmtInt(12))},
			{Values: []Expression{astXStr("a")}, Body: astXBlock()},
		},
	}
	switchDefaultEmpty := &SwitchStmt{Expr: astXIdent("x"), Default: astXBlock()}
	switchDefaultStmt := &SwitchStmt{
		Expr:    astXIdent("x"),
		Default: astXBlock(&AssignStmt{Left: astXIdent("y"), Expr: astXInt(2)}),
	}
	switchCasesDefault := &SwitchStmt{
		Expr:    astXIdent("x"),
		Cases:   []*CaseClause{{Values: []Expression{astXInt(1)}, Body: astXBlock(astXStmtInt(1))}},
		Default: astXBlock(astXStmtInt(0)),
	}
	caseTwoStmts := &CaseClause{
		Values: []Expression{astXInt(1)},
		Body:   astXBlock(astXStmtInt(1), astXStmtInt(2)),
	}
	caseNoValues := &CaseClause{Body: astXBlock(&BreakStmt{})}

	cases := []struct {
		name string
		node Node
		want string
	}{
		{"Switch no cases", &SwitchStmt{Expr: astXIdent("x")}, "switch x {\n}"},
		{"Switch empty cases slice", &SwitchStmt{Expr: astXIdent("x"), Cases: []*CaseClause{}}, "switch x {\n}"},
		{"Switch one case", switchOneCase, "switch x {\n  case 1: 1\n}"},
		{"Switch two cases multi values", switchTwoCases, "switch x {\n  case 1, 2: 12\n  case \"a\": \n}"},
		{"Case nil body", &CaseClause{Values: []Expression{astXInt(1)}}, "case 1: "},
		{"Case empty body", &CaseClause{Values: []Expression{astXInt(1)}, Body: &BlockStmt{}}, "case 1: "},
		{"Case two stmts", caseTwoStmts, "case 1: 1\n  2"},
		{"Case no values", caseNoValues, "case : break"},
		// BUG: default 分支输出把 BlockStmt 的大括号原样保留，缩进语义混乱
		{"Switch default empty", switchDefaultEmpty, "switch x {\n  default: {\n  \n}\n}"},
		{"Switch default stmt", switchDefaultStmt, "switch x {\n  default: {\n  y = 2\n}\n}"},
		{"Switch cases and default", switchCasesDefault, "switch x {\n  case 1: 1\n  default: {\n  0\n}\n}"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if got := c.node.String(); got != c.want {
				t.Fatalf("%s.String(): 期望 %q，实际 %q", c.name, c.want, got)
			}
		})
	}
}

func TestAstXStringZeroOptionalFields(t *testing.T) {
	if got := (&VarDecl{Name: astXIdent("x"), Type: "", Expr: nil}).String(); got != "var x " {
		t.Fatalf("VarDecl 空 Type nil Expr: 期望 %q，实际 %q", "var x ", got)
	}
	if got := (&ReturnStmt{Expr: nil}).String(); got != "return" {
		t.Fatalf("ReturnStmt nil Expr: 期望 %q，实际 %q", "return", got)
	}
	if got := (&IfStmt{Condition: astXIdent("c"), Then: &BlockStmt{}, Else: nil}).String(); got != "if c {\n  \n}" {
		t.Fatalf("IfStmt nil Else: 期望 %q，实际 %q", "if c {\n  \n}", got)
	}
	if got := (&ForStmt{Body: astXBlock()}).String(); got != "for ; ;  {\n  \n}" {
		t.Fatalf("ForStmt 全 nil: 期望 %q，实际 %q", "for ; ;  {\n  \n}", got)
	}
	if got := (&SwitchStmt{Expr: astXIdent("x"), Cases: nil, Default: nil}).String(); got != "switch x {\n}" {
		t.Fatalf("SwitchStmt 全 nil: 期望 %q，实际 %q", "switch x {\n}", got)
	}
	if got := (&Dict{Pairs: nil}).String(); got != "{}" {
		t.Fatalf("Dict nil Pairs: 期望 %q，实际 %q", "{}", got)
	}
	if got := (&List{Elements: nil}).String(); got != "[]" {
		t.Fatalf("List nil Elements: 期望 %q，实际 %q", "[]", got)
	}
	if got := (&ChainCallExpr{Calls: nil}).String(); got != "" {
		t.Fatalf("ChainCallExpr nil Calls: 期望 %q，实际 %q", "", got)
	}
	if got := (&CallExpr{Function: astXIdent("f"), Args: nil}).String(); got != "f()" {
		t.Fatalf("CallExpr nil Args: 期望 %q，实际 %q", "f()", got)
	}
}

func TestAstXStmtAndExprInterfaces(t *testing.T) {
	var exprStmt Statement = &ExpressionStmt{Expr: astXIdent("x")}
	if got := exprStmt.String(); got != "x" {
		t.Fatalf("ExpressionStmt 作为 Statement: 期望 %q，实际 %q", "x", got)
	}
	stmts := []Statement{
		&VarDecl{}, &AssignStmt{}, &IndexAssignStmt{}, &ExpressionStmt{}, &BlockStmt{},
		&IfStmt{}, &WhileStmt{}, &BreakStmt{}, &ContinueStmt{}, &ReturnStmt{}, &ForStmt{},
		&ForInStmt{}, &WhileInStmt{}, &SwitchStmt{}, &ChromeStmt{}, &HttpStmt{}, &HostStmt{},
	}
	for _, s := range stmts {
		if s == nil {
			t.Fatal("Statement 不应为 nil")
		}
	}
	exprs := []Expression{
		&Identifier{}, &Integer{}, &Float{}, &String{}, &Boolean{}, &BinaryExpr{},
		&UnaryExpr{}, &CallExpr{}, &List{}, &IndexExpr{}, &Dict{}, &ChainCallExpr{},
		&PostfixExpr{},
	}
	for _, e := range exprs {
		if e == nil {
			t.Fatal("Expression 不应为 nil")
		}
	}
	if len(stmts) != 17 || len(exprs) != 13 {
		t.Fatalf("接口实现数量异常: statements=%d expressions=%d", len(stmts), len(exprs))
	}
	_ = stmtNodeMarker(stmts)
	_ = exprStmt
}

// stmtNodeMarker 仅用于确保 Statement 切片能赋给 Node 切片。
func stmtNodeMarker(stmts []Statement) []Node {
	out := make([]Node, 0, len(stmts))
	for _, s := range stmts {
		out = append(out, s)
	}
	return out
}
