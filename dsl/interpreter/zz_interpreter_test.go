package interpreter

// 本文件是 dsl/interpreter 包的白盒单元测试（新增文件），所有包级符号统一使用 intX 前缀。
// 规则：
//   - 不修改任何生产代码，也不修改既有 interpreter_test.go；
//   - 通过 TestMain 在 m.Run 前把 IsREPL 置为 true，避免错误分支直接 os.Exit 杀死测试进程；
//   - 已知缺陷只用测试固定证据（recover / 断言返回值为 nil / 子进程退出码），不做修复；
//   - 因包内测试导入 dsl/builtins 会形成 import cycle（builtins -> interpreter），
//     本文件对 _examples 脚本使用等价测试替身（fake Function）注册到解释器全局上下文，
//     见 intXRegisterScriptFakes 与其上方说明。

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ChromeBot/dsl/ast"
	"ChromeBot/dsl/lexer"
	"ChromeBot/dsl/parser"
)

const intXChildModeEnv = "CHROMEBOT_INTX_SUBPROCESS_MODE"

// TestMain 只做两件事：
//  1. m.Run 前把 IsREPL 置 true，避免 interpreter.go 中 292/301/308/339/377 与 bakedin_fn.go:368
//     的 os.Exit(0) 分支把测试进程直接结束；
//  2. 当环境变量 CHROMEBOT_INTX_SUBPROCESS_MODE 非空时，在 m.Run 之前（此时 testing 尚未开启
//     “os.Exit(0) 视为 panic”的保护）执行对应缺陷路径并真实退出进程，父测试据此断言退出码为 0。
//
// 子进程模式只用于固定 P1 缺陷证据，不在普通测试里触发 os.Exit。
func TestMain(m *testing.M) {
	IsREPL = true
	if mode := os.Getenv(intXChildModeEnv); mode != "" {
		intXRunChildMode(mode)
		os.Exit(3) // intXRunChildMode 必须走到 os.Exit(0)，走到这里说明模式未命中
	}
	os.Exit(m.Run())
}

// intXRunChildMode 在子进程的 TestMain 中执行，故意走 os.Exit(0) 分支。
func intXRunChildMode(mode string) {
	switch mode {
	case "undefined_var":
		// interpreter.go:337-340：未定义变量打印错误后 os.Exit(0)
		IsREPL = false
		i := NewInterpreter()
		i.evaluateExpr(&ast.Identifier{Name: "intXChildMissingVar"}, i.global, 1)
	case "error_show":
		// interpreter.go:298-303
		IsREPL = false
		i := NewInterpreter()
		i.ErrorShow(1, "intX child error_show")
	case "error_message":
		// interpreter.go:305-310
		IsREPL = false
		i := NewInterpreter()
		i.ErrorMessage("intX child error_message")
	case "unsupported_stmt":
		// interpreter.go:289-294
		IsREPL = false
		i := NewInterpreter()
		i.evaluateStmt(nil, i.global, 1)
	case "unsupported_expr":
		// interpreter.go:374-379
		IsREPL = false
		i := NewInterpreter()
		i.evaluateExpr(nil, i.global, 1)
	case "exit_builtin":
		// builtin_fn.go:367-370：exit() 无条件 os.Exit(0)
		_, _ = builtExit(nil)
	}
}

// -------------------------------------------------------------------------
// 基础测试工具
// -------------------------------------------------------------------------

func intXParseRaw(src string) (*ast.Program, []string) {
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	return prog, p.Errors()
}

// intXIsolateScopeMap 历史上用于清理全局作用域映射；修复后该全局映射已删除，
// 保留空实现以让既有测试辅助函数继续可用。
func intXIsolateScopeMap(t *testing.T) {
	t.Helper()
}

func intXRunSource(t *testing.T, src string) (*Interpreter, Value) {
	t.Helper()
	intXIsolateScopeMap(t)
	prog, errs := intXParseRaw(src)
	if len(errs) != 0 {
		t.Fatalf("解析源码失败: %q\n错误: %v", src, errs)
	}
	i := NewInterpreter()
	ret, _ := i.Interpret(prog)
	// 修复后 Interpret 会把执行错误返回给调用方；需要断言错误的用例通过 i.Errors() 检查，
	// 不需要错误的用例只关心返回值，因此这里不因 err != nil 直接失败。
	return i, ret
}

// intXRunSourceErr 适用于期望执行失败的用例，返回解释器与首个错误。
func intXRunSourceErr(t *testing.T, src string) (*Interpreter, error) {
	t.Helper()
	prog, errs := intXParseRaw(src)
	if len(errs) != 0 {
		t.Fatalf("解析源码失败: %q\n错误: %v", src, errs)
	}
	i := NewInterpreter()
	_, err := i.Interpret(prog)
	return i, err
}

// intXGlobal 直接读取全局上下文 variables，避免 GetVar 的 children 扫描（作用域泄漏）干扰断言。
func intXGlobal(t *testing.T, i *Interpreter, name string) Value {
	t.Helper()
	v, ok := i.global.variables[name]
	if !ok {
		t.Fatalf("全局变量 %q 不存在，现有变量: %v", name, intXVarNames(i.global))
	}
	return v
}

func intXVarNames(c *Context) []string {
	names := make([]string, 0, len(c.variables))
	for k := range c.variables {
		names = append(names, k)
	}
	return names
}

func intXInt(t *testing.T, v Value, want int64) {
	t.Helper()
	got, ok := v.(int64)
	if !ok {
		t.Fatalf("期望 int64(%d)，实际类型 %T(%v)", want, v, v)
	}
	if got != want {
		t.Fatalf("期望 int64(%d)，实际 %d", want, got)
	}
}

func intXFloat(t *testing.T, v Value, want float64) {
	t.Helper()
	got, ok := v.(float64)
	if !ok {
		t.Fatalf("期望 float64(%v)，实际类型 %T(%v)", want, v, v)
	}
	if got != want {
		t.Fatalf("期望 float64(%v)，实际 %v", want, got)
	}
}

func intXString(t *testing.T, v Value, want string) {
	t.Helper()
	got, ok := v.(string)
	if !ok {
		t.Fatalf("期望 string(%q)，实际类型 %T(%v)", want, v, v)
	}
	if got != want {
		t.Fatalf("期望 string(%q)，实际 %q", want, got)
	}
}

func intXBool(t *testing.T, v Value, want bool) {
	t.Helper()
	got, ok := v.(bool)
	if !ok {
		t.Fatalf("期望 bool(%v)，实际类型 %T(%v)", want, v, v)
	}
	if got != want {
		t.Fatalf("期望 bool(%v)，实际 %v", want, got)
	}
}

func intXNil(t *testing.T, v Value) {
	t.Helper()
	if v != nil {
		t.Fatalf("期望 nil，实际 %T(%v)", v, v)
	}
}

func intXList(t *testing.T, v Value) []Value {
	t.Helper()
	list, ok := v.([]Value)
	if !ok {
		t.Fatalf("期望 []Value，实际类型 %T(%v)", v, v)
	}
	return list
}

func intXDict(t *testing.T, v Value) DictType {
	t.Helper()
	d, ok := v.(DictType)
	if !ok {
		t.Fatalf("期望 DictType，实际类型 %T(%v)", v, v)
	}
	return d
}

func intXEqual(t *testing.T, v Value, want Value) {
	t.Helper()
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("期望 %#v，实际 %#v", want, v)
	}
}

// intXRecovered 执行 fn 并返回 recover 到的 panic 值。
func intXRecovered(fn func()) (r interface{}, panicked bool) {
	defer func() {
		if v := recover(); v != nil {
			r = v
			panicked = true
		}
	}()
	fn()
	return nil, false
}

func intXExpectPanic(t *testing.T, fn func()) interface{} {
	t.Helper()
	r, ok := intXRecovered(fn)
	if !ok {
		t.Fatalf("期望发生 panic，但没有 panic")
	}
	return r
}

func intXExpectNilPointerPanic(t *testing.T, fn func()) {
	t.Helper()
	r := intXExpectPanic(t, fn)
	if !strings.Contains(fmt.Sprint(r), "nil pointer") {
		t.Fatalf("期望 nil pointer dereference panic，实际: %v", r)
	}
}

// intXCall 用新建解释器执行一次内部计算函数，并断言返回值与 errors 数量。
func intXCall(t *testing.T, fn func(*Interpreter) Value, want Value, wantErrors int) {
	t.Helper()
	intXIsolateScopeMap(t)
	i := NewInterpreter()
	got := fn(i)
	if len(i.errors) != wantErrors {
		t.Fatalf("期望 errors=%d，实际 %d: %v", wantErrors, len(i.errors), i.errors)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("期望返回值 %#v，实际 %#v", want, got)
	}
}

// intXBuiltinCall 直接调用内置函数（builtin_fn.go/base_fn.go 中的纯函数）。
func intXBuiltinCall(t *testing.T, fn Function, args []Value, want Value, wantErr bool) Value {
	t.Helper()
	got, err := fn(args)
	if wantErr {
		if err == nil {
			t.Fatalf("期望返回 error，实际 nil（args=%#v, ret=%#v）", args, got)
		}
		return got
	}
	if err != nil {
		t.Fatalf("期望无 error，实际: %v（args=%#v）", err, args)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("期望 %#v，实际 %#v（args=%#v）", want, got, args)
	}
	return got
}

// intXRunExitChild 启动本测试二进制的子进程，在子进程 TestMain 中走 os.Exit(0) 分支。
// 父进程断言：退出码为 0（这正是缺陷），且子进程没有跑完正常测试（无 PASS/FAIL 标记）。
func intXRunExitChild(t *testing.T, mode string, wantMarker string) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), intXChildModeEnv+"="+mode)
	cmd.Dir = t.TempDir() // 避免子进程在仓库目录产生任何文件
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("期望子进程退出码为 0（缺陷表现），实际 err=%v, output=%q", err, string(out))
	}
	if strings.Contains(string(out), "PASS") || strings.Contains(string(out), "FAIL") {
		t.Fatalf("子进程没有在缺陷分支终止，output=%q", string(out))
	}
	if wantMarker != "" && !strings.Contains(string(out), wantMarker) {
		t.Fatalf("子进程输出缺少标记 %q: %q", wantMarker, string(out))
	}
}

// -------------------------------------------------------------------------
// Context：GetVar / SetVar / GetFunc / Const / children 扫描泄漏 / 粘性映射
// -------------------------------------------------------------------------

func TestIntXContextBasics(t *testing.T) {
	g := NewContext(nil)
	g.SetVar("intXA", int64(1))
	if v, ok := g.GetVar("intXA"); !ok || v != int64(1) {
		t.Fatalf("GetVar(intXA) = %v,%v", v, ok)
	}
	if _, ok := g.GetVar("intXAbsent"); ok {
		t.Fatalf("不存在的变量不应被找到")
	}

	child := NewContext(g)
	child.SetVar("intXB", int64(2))
	if v, ok := child.GetVar("intXB"); !ok || v != int64(2) {
		t.Fatalf("子上下文 GetVar(intXB) = %v,%v", v, ok)
	}

	// 父 -> 子：子上下文查找父变量。
	if v, ok := child.GetVar("intXA"); !ok || v != int64(1) {
		t.Fatalf("子上下文应能读取父变量，实际 %v,%v", v, ok)
	}

	// 函数查找是递归的（GetFunc 会沿 parent 链递归）。
	g.SetFunc("intXFn", func(args []Value) (Value, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("intXFn 需要 1 个参数")
		}
		return args[0], nil
	})
	fn, ok := child.GetFunc("intXFn")
	if !ok || fn == nil {
		t.Fatalf("子上下文应能递归找到父函数")
	}
	child.SetFunc("intXFn", func(args []Value) (Value, error) { return "child", nil })
	fn, ok = child.GetFunc("intXFn")
	if !ok {
		t.Fatalf("子上下文局部函数应存在")
	}
	if v, err := fn(nil); err != nil || v != "child" {
		t.Fatalf("子上下文应优先使用局部函数，实际 %v,%v", v, err)
	}
	if _, ok := child.GetFunc("intXNopeFn"); ok {
		t.Fatalf("不存在的函数不应被找到")
	}
}

func TestIntXContextAncestorLookup(t *testing.T) {
	// 修复后 GetVar 沿 parent 链递归，两层块作用域可以读到祖父变量。
	g := NewContext(nil)
	g.SetVar("intXG", int64(7))
	c1 := NewContext(g)
	c2 := NewContext(c1)

	if v, ok := c1.GetVar("intXG"); !ok || v != int64(7) {
		t.Fatalf("一层子上下文应能读到父变量，实际 %v,%v", v, ok)
	}
	if v, ok := c2.GetVar("intXG"); !ok || v != int64(7) {
		t.Fatalf("两层孙上下文应能读到祖父变量，实际 %v,%v", v, ok)
	}
}

func TestIntXContextNoChildrenScan(t *testing.T) {
	// 修复后父上下文不会再扫描子上下文变量（作用域泄漏消除）。
	g := NewContext(nil)
	c1 := NewContext(g)
	c1.SetVar("intXLeaked", "child-value")
	if v, ok := g.GetVar("intXLeaked"); ok {
		t.Fatalf("父 GetVar 不应命中子上下文变量（作用域泄漏），实际 %v", v)
	}

	// 子上下文之间互不可见。
	c2 := NewContext(g)
	c2.SetVar("intXOnlyC2", "second")
	c1.SetVar("intXOnlyC1", "first")
	if v, ok := c1.GetVar("intXOnlyC2"); ok {
		t.Fatalf("兄弟上下文不应互相可见，实际 %v", v)
	}
	if v, ok := c2.GetVar("intXOnlyC1"); ok {
		t.Fatalf("兄弟上下文不应互相可见，实际 %v", v)
	}
}

func TestIntXContextNoWriteBack(t *testing.T) {
	// 修复后 SetVar 只写当前作用域，块内赋值不会写回外层。
	g := NewContext(nil)
	child := NewContext(g)
	g.SetVar("intXNoWB", int64(1))

	if _, ok := child.GetVar("intXNoWB"); !ok {
		t.Fatalf("子上下文应读到父变量")
	}
	child.SetVar("intXNoWB", int64(2))
	if v, _ := g.GetVar("intXNoWB"); v != int64(1) {
		t.Fatalf("子 SetVar 不应写回父上下文，实际父值 %v", v)
	}
	if v, _ := child.GetVar("intXNoWB"); v != int64(2) {
		t.Fatalf("子变量应为新值，实际 %v", v)
	}
}

func TestIntXContextIDUnique(t *testing.T) {
	// 修复后上下文 ID 使用进程内原子计数器，同一毫秒大量创建也不会重复。
	const n = 500
	ids := make(map[string]struct{}, n)
	for idx := 0; idx < n; idx++ {
		c := NewContext(nil)
		ids[c.id] = struct{}{}
	}
	if len(ids) != n {
		t.Fatalf("上下文 id 仍有重复：%d 个上下文得到 %d 个不同 id", n, len(ids))
	}
}

func TestIntXContextConst(t *testing.T) {
	constName := "intXConstValue"
	Const.Store(constName, "const-value")
	t.Cleanup(func() { Const.Delete(constName) })

	g := NewContext(nil)
	g.SetVar(constName, "should-not-be-set") // 常量名禁止 SetVar
	if v, ok := g.variables[constName]; ok {
		t.Fatalf("SetVar 不应写入全局常量，实际写入了 %v", v)
	}
	if v, ok := g.GetVar(constName); !ok || v != "const-value" {
		t.Fatalf("GetVar 应优先返回全局常量，实际 %v,%v", v, ok)
	}

	child := NewContext(g)
	if v, ok := child.GetVar(constName); !ok || v != "const-value" {
		t.Fatalf("子上下文也应优先返回全局常量，实际 %v,%v", v, ok)
	}
	Const.Delete(constName)
	// 删除常量后可以重新 SetVar。
	g.SetVar(constName, "normal")
	if v, ok := g.GetVar(constName); !ok || v != "normal" {
		t.Fatalf("常量删除后应恢复普通变量语义，实际 %v,%v", v, ok)
	}
}


// -------------------------------------------------------------------------
// 语句：var / 赋值 / if / switch / while / for / for-in / while-in / return
// -----------------------------------------------------------------

func TestIntXVarDecl(t *testing.T) {
	// 无初值：int/string/bool 有默认值，其它类型（auto/float 等）为 nil。
	i, ret := intXRunSource(t, `
var a
var b: int
var c: string
var d: bool
var e: float
return [a, b, c, d, e]
`)
	_ = i
	list := intXList(t, ret)
	if len(list) != 5 {
		t.Fatalf("期望 5 个元素，实际 %d", len(list))
	}
	intXNil(t, list[0])
	intXInt(t, list[1], 0)
	intXString(t, list[2], "")
	intXBool(t, list[3], false)
	intXNil(t, list[4])

	// 多变量 + 引用。
	i, ret = intXRunSource(t, `var a = 1; var b = 2; var c = a + b; return c`)
	intXInt(t, intXGlobal(t, i, "c"), 3)
	intXInt(t, ret, 3)

	// 有类型且带初值。
	i, ret = intXRunSource(t, `var a: int = 4; var s: string = "x"; var t: bool = true; return [a, s, t]`)
	list = intXList(t, ret)
	intXInt(t, list[0], 4)
	intXString(t, list[1], "x")
	intXBool(t, list[2], true)
}

func TestIntXAssignStmtAllOperators(t *testing.T) {
	i, ret := intXRunSource(t, `
var a = 1
a = a + 2
a = a - 1
a = a * 3
a = a / 2
a = a % 4
return a
`)
	intXInt(t, ret, 3)

	// 未定义变量直接赋值不会报错（SetVar 不校验），会新建变量。
	// BUG 观察点：解释器对“赋值给未声明变量”静默接受（interpreter.go:407-412）。
	i, ret = intXRunSource(t, `x = 1; return x`)
	intXInt(t, ret, 1)
	if len(i.errors) != 0 {
		t.Fatalf("赋值未声明变量不应产生 errors，实际 %v", i.errors)
	}
}

func TestIntXIndexAssignStmt(t *testing.T) {
	i, ret := intXRunSource(t, `var l = [1, 2, 3]; l[1] = 99; return l`)
	list := intXList(t, ret)
	intXInt(t, list[0], 1)
	intXInt(t, list[1], 99)
	intXInt(t, list[2], 3)

	i, ret = intXRunSource(t, `var d = {}; d["k"] = 1; return d`)
	d := intXDict(t, ret)
	intXInt(t, d["k"], 1)
	_ = i

	i, ret = intXRunSource(t, `var m = [[1,2],[3,4]]; m[0][1] = 9; return m[0][1]`)
	intXInt(t, ret, 9)

	// 错误分支：下标越界 / 下标类型错 / 容器类型错 / 字典键不可哈希。
	// 修复后执行错误会通过 Interpret 返回，不再“继续执行到 return”。
	i, err := intXRunSourceErr(t, `var l = [1]; l[5] = 2; return l[0]`)
	if err == nil || !strings.Contains(err.Error(), "下标越界") {
		t.Fatalf("列表越界赋值应返回越界错误，实际 %v", err)
	}
	if len(i.errors) != 1 {
		t.Fatalf("列表越界赋值应产生 1 个 error，实际 %d: %v", len(i.errors), i.errors)
	}

	i, err = intXRunSourceErr(t, `var l = [1]; l["a"] = 2`)
	if err == nil || len(i.errors) != 1 {
		t.Fatalf("列表非整数下标赋值应产生 1 个 error，实际 %v", i.errors)
	}

	i, err = intXRunSourceErr(t, `var x = 1; x[0] = 2`)
	if err == nil || len(i.errors) != 1 {
		t.Fatalf("非容器下标赋值应产生 1 个 error，实际 %v", i.errors)
	}

	i, _ = intXRunSource(t, `var d = {}; d[[1]] = 2`)
	if len(i.errors) != 1 {
		t.Fatalf("字典不可哈希键赋值应产生 1 个 error，实际 %v", i.errors)
	}
}

func TestIntXIfStmt(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Value
	}{
		{"if true", `if (true) { return 10 }`, int64(10)},
		{"if false", `if (false) { return 10 }`, nil},
		{"else if", `var x = 0; if (false) { x = 1 } else if (true) { return 2 } else { return 3 }`, int64(2)},
		{"else", `if (false) { return 1 } else { return 4 }`, int64(4)},
		{"truthy int", `if (1) { return 10 }`, int64(10)},
		{"truthy empty string is false", `if ("") { return 1 } else { return 2 }`, int64(2)},
		{"truthy non-empty string", `if ("x") { return 1 }`, int64(1)},
		{"truthy list default", `if ([1]) { return 1 }`, int64(1)},
		{"elif", `if (false) { return 1 } elif (true) { return 2 } else { return 3 }`, int64(2)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ret := intXRunSource(t, c.src)
			if !reflect.DeepEqual(ret, c.want) {
				t.Fatalf("期望 %#v，实际 %#v", c.want, ret)
			}
		})
	}

	// 块内赋值默认不回写外层（只有先读后写的粘性映射会回写），见 Context 作用域缺陷。
	i, ret := intXRunSource(t, `
var x = 10
if (true) { x = 20 }
return x
`)
	intXInt(t, ret, 10)
	_ = i
}

func intXBlock(stmts ...ast.Statement) *ast.BlockStmt {
	return &ast.BlockStmt{Stmts: stmts}
}

func TestIntXSwitchStmt(t *testing.T) {
	// 直接构造 AST 调用 evaluateSwitchStmt：脚本里的 case return 只会成为
	// evaluateSwitchStmt 的返回值，不会被 Interpret 透传（见本函数末尾缺陷用例）。
	intXIsolateScopeMap(t)

	t.Run("multi value", func(t *testing.T) {
		i := NewInterpreter()
		sw := &ast.SwitchStmt{
			Expr: &ast.Integer{Value: 2},
			Cases: []*ast.CaseClause{
				{Values: []ast.Expression{&ast.Integer{Value: 1}}, Body: intXBlock(&ast.ReturnStmt{Expr: &ast.String{Value: "one"}})},
				{Values: []ast.Expression{&ast.Integer{Value: 2}, &ast.Integer{Value: 3}}, Body: intXBlock(&ast.ReturnStmt{Expr: &ast.String{Value: "two-three"}})},
			},
			Default: intXBlock(&ast.ReturnStmt{Expr: &ast.String{Value: "def"}}),
		}
		intXString(t, i.evaluateSwitchStmt(sw, i.global, 1), "two-three")
	})

	t.Run("default", func(t *testing.T) {
		i := NewInterpreter()
		sw := &ast.SwitchStmt{
			Expr: &ast.Integer{Value: 9},
			Cases: []*ast.CaseClause{
				{Values: []ast.Expression{&ast.Integer{Value: 1}}, Body: intXBlock(&ast.ReturnStmt{Expr: &ast.String{Value: "one"}})},
			},
			Default: intXBlock(&ast.ReturnStmt{Expr: &ast.String{Value: "def"}}),
		}
		intXString(t, i.evaluateSwitchStmt(sw, i.global, 1), "def")
	})

	t.Run("no match no default", func(t *testing.T) {
		i := NewInterpreter()
		sw := &ast.SwitchStmt{
			Expr: &ast.Integer{Value: 9},
			Cases: []*ast.CaseClause{
				{Values: []ast.Expression{&ast.Integer{Value: 1}}, Body: intXBlock(&ast.ReturnStmt{Expr: &ast.String{Value: "one"}})},
			},
		}
		intXNil(t, i.evaluateSwitchStmt(sw, i.global, 1))
	})

	t.Run("break in case", func(t *testing.T) {
		i := NewInterpreter()
		i.global.SetVar("x", int64(0))
		sw := &ast.SwitchStmt{
			Expr: &ast.Integer{Value: 2},
			Cases: []*ast.CaseClause{
				{Values: []ast.Expression{&ast.Integer{Value: 2}}, Body: intXBlock(
					&ast.AssignStmt{Left: &ast.Identifier{Name: "x"}, Expr: &ast.Integer{Value: 1}},
					&ast.BreakStmt{},
				)},
			},
		}
		intXNil(t, i.evaluateSwitchStmt(sw, i.global, 1))
		// case 内赋值写在 case 上下文中，不会回写全局（作用域缺陷）。
		intXInt(t, i.global.variables["x"], 0)
	})

	t.Run("return in case", func(t *testing.T) {
		i := NewInterpreter()
		sw := &ast.SwitchStmt{
			Expr: &ast.Integer{Value: 2},
			Cases: []*ast.CaseClause{
				{Values: []ast.Expression{&ast.Integer{Value: 2}}, Body: intXBlock(&ast.ReturnStmt{Expr: &ast.Integer{Value: 5}})},
			},
		}
		intXInt(t, i.evaluateSwitchStmt(sw, i.global, 1), 5)
	})

	t.Run("case expression", func(t *testing.T) {
		i := NewInterpreter()
		i.global.SetVar("k", int64(1))
		sw := &ast.SwitchStmt{
			Expr: &ast.Identifier{Name: "k"},
			Cases: []*ast.CaseClause{
				{Values: []ast.Expression{&ast.Identifier{Name: "k"}}, Body: intXBlock(&ast.ReturnStmt{Expr: &ast.String{Value: "self"}})},
			},
		}
		intXString(t, i.evaluateSwitchStmt(sw, i.global, 1), "self")
	})

	// 修复后 switch 分支里的 return 会正确透传到外层。
	t.Run("return in switch propagated", func(t *testing.T) {
		_, ret := intXRunSource(t, `
switch 2 {
case 2:
	return "inner"
}
return "after"
`)
		intXString(t, ret, "inner")
	})
}

func TestIntXWhileStmt(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int64
	}{
		{"basic", `
var i = 0
while (i < 5) {
	i = i + 1
}
return i
`, 5},
		{"break", `
var i = 0
while (i < 5) {
	i = i + 1
	if (i == 3) {
		break
	}
}
return i
`, 3},
		{"continue", `
var i = 0
var c = 0
while (i < 5) {
	i = i + 1
	if (i == 2) {
		continue
	}
	c = c + 1
}
return c
`, 4},
		{"return", `
var i = 0
while (true) {
	i = i + 1
	if (i == 3) {
		return i
	}
}
return 0
`, 3},
		{"false cond", `
var i = 0
while (false) {
	i = i + 1
}
return 1
`, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ret := intXRunSource(t, c.src)
			intXInt(t, ret, c.want)
		})
	}
}

func TestIntXForStmt(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int64
	}{
		{"c style", `
var sum = 0
for var i = 0; i < 5; i = i + 1 {
	sum = sum + i
}
return sum
`, 10},
		{"break", `
var sum = 0
for var i = 0; i <= 5; i = i + 1 {
	if (i == 3) {
		break
	}
	sum = sum + i
}
return sum
`, 3},
		{"continue", `
var sum = 0
for var i = 0; i < 5; i = i + 1 {
	if (i == 2) {
		continue
	}
	sum = sum + i
}
return sum
`, 8},
		{"infinite break", `
var i = 0
for {
	i = i + 1
	if (i == 5) {
		break
	}
}
return i
`, 5},
		{"condition only", `
var i = 0
for i < 3 {
	i = i + 1
}
return i
`, 3},
		{"post nil", `
var r = 0
for var j = 0; j < 3; {
	j = j + 1
	if (j == 3) {
		break
	}
	r = r + 1
}
return r
`, 2},
		{"return in body", `
for var i = 0; i < 2; i = i + 1 {
	return 7
}
return 0
`, 7},
		{"postfix in post", `
var i = 0
for ; i < 3; i++ {
}
return i
`, 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ret := intXRunSource(t, c.src)
			intXInt(t, ret, c.want)
		})
	}

	// 直接构造 AST 覆盖 Init/Post 的提前返回分支（这些分支脚本难以自然构造）。
	t.Run("init break returns early", func(t *testing.T) {
		i := NewInterpreter()
		stmt := &ast.ForStmt{
			Init: &ast.BreakStmt{},
			Body: &ast.BlockStmt{},
		}
		intXNil(t, i.evaluateForStmt(stmt, i.global, 1))
		if !i.global.hasBreak {
			t.Fatalf("Init 中的 break 应设置 hasBreak")
		}
		i.global.hasBreak = false
	})
	t.Run("post break returns nil", func(t *testing.T) {
		i := NewInterpreter()
		stmt := &ast.ForStmt{
			Post: &ast.BreakStmt{},
			Body: &ast.BlockStmt{},
		}
		intXNil(t, i.evaluateForStmt(stmt, i.global, 1))
	})
	t.Run("post return returns nil but sets return", func(t *testing.T) {
		i := NewInterpreter()
		stmt := &ast.ForStmt{
			Post: &ast.ReturnStmt{Expr: &ast.Integer{Value: 9}},
			Body: &ast.BlockStmt{},
		}
		// evaluateForStmt 丢弃 Post 的返回值，但会保留 hasReturn/returnVal。
		intXNil(t, i.evaluateForStmt(stmt, i.global, 1))
		if !i.global.hasReturn || i.global.returnVal == nil {
			t.Fatalf("Post 中的 return 应设置全局 return 状态")
		}
		intXInt(t, *i.global.returnVal, 9)
	})
	t.Run("init expression stmt", func(t *testing.T) {
		i := NewInterpreter()
		i.global.SetVar("intXInit", int64(0))
		stmt := &ast.ForStmt{
			Init: &ast.ExpressionStmt{Expr: &ast.Integer{Value: 1}},
			Cond: &ast.Boolean{Value: false},
			Body: &ast.BlockStmt{},
		}
		intXNil(t, i.evaluateForStmt(stmt, i.global, 1))
	})
}

func TestIntXForInStmt(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Value
		errs int
	}{
		{"list one var", `
var s = 0
for i in [1,2,3] {
	s = s + i
}
return s
`, int64(6), 0},
		{"list two vars", `
var s = 0
for idx, val in [10,20,30] {
	s = s + idx + val
}
return s
`, int64(63), 0},
		{"dict one var", `
var s = ""
for k in {"a":1,"b":2} {
	s = s + str(k)
}
return len(s)
`, int64(2), 0},
		{"dict two vars", `
var s = 0
for k, v in {"a":1,"b":2} {
	s = s + v
}
return s
`, int64(3), 0},
		{"break", `
var s = 0
for i in [1,2,3] {
	if (i == 2) {
		break
	}
	s = s + i
}
return s
`, int64(1), 0},
		{"continue", `
var s = 0
for i in [1,2,3] {
	if (i == 2) {
		continue
	}
	s = s + i
}
return s
`, int64(4), 0},
		{"return", `
for i in [1,2,3] {
	if (i == 2) {
		return 99
	}
}
return 0
`, int64(99), 0},
		{"container nil", `
var c
for x in c {
}
return 1
`, nil, 1},
		{"non container", `
for x in 5 {
}
return 1
`, nil, 1},
		{"sync body var", `
for x in [1,2,3] {
	var y = x
}
return y
`, int64(3), 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i, ret := intXRunSource(t, c.src)
			if !reflect.DeepEqual(ret, c.want) {
				t.Fatalf("期望 %#v，实际 %#v", c.want, ret)
			}
			if len(i.errors) != c.errs {
				t.Fatalf("期望 errors=%d，实际 %v", c.errs, i.errors)
			}
		})
	}

	// 超过 2 个循环变量 / 0 个循环变量（解析器不产生，直接构造 AST 覆盖分支）。
	t.Run("too many vars", func(t *testing.T) {
		i := NewInterpreter()
		stmt := &ast.ForInStmt{
			VarNames:  []*ast.Identifier{{Name: "a"}, {Name: "b"}, {Name: "c"}},
			Container: &ast.List{Elements: []ast.Expression{&ast.Integer{Value: 1}}},
			Body:      &ast.BlockStmt{},
		}
		intXNil(t, i.evaluateForInStmt(stmt, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("zero vars", func(t *testing.T) {
		i := NewInterpreter()
		stmt := &ast.ForInStmt{
			VarNames:  []*ast.Identifier{},
			Container: &ast.List{Elements: []ast.Expression{&ast.Integer{Value: 1}}},
			Body:      &ast.BlockStmt{},
		}
		intXNil(t, i.evaluateForInStmt(stmt, i.global, 1))
		if len(i.errors) != 0 {
			t.Fatalf("0 个变量不应报错，实际 %v", i.errors)
		}
	})
}

func TestIntXWhileInStmt(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Value
		errs int
	}{
		{"list one var", `
var s = 0
while i in [1,2,3] {
	s = s + i
}
return s
`, int64(6), 0},
		{"list two vars", `
var s = 0
while idx, val in [10,20,30] {
	s = s + idx + val
}
return s
`, int64(63), 0},
		{"dict one var", `
var s = ""
while k in {"a":1,"b":2} {
	s = s + str(k)
}
return len(s)
`, int64(2), 0},
		{"dict two vars", `
var s = 0
while k, v in {"a":1,"b":2} {
	s = s + v
}
return s
`, int64(3), 0},
		{"break", `
var s = 0
while i in [1,2,3] {
	if (i == 2) {
		break
	}
	s = s + i
}
return s
`, int64(1), 0},
		{"continue", `
var s = 0
while i in [1,2,3] {
	if (i == 2) {
		continue
	}
	s = s + i
}
return s
`, int64(4), 0},
		{"return", `
while i in [1,2,3] {
	if (i == 2) {
		return 88
	}
}
return 0
`, int64(88), 0},
		{"container nil", `
var c
while x in c {
}
return 1
`, nil, 1},
		{"non container", `
while x in 5 {
}
return 1
`, nil, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i, ret := intXRunSource(t, c.src)
			if !reflect.DeepEqual(ret, c.want) {
				t.Fatalf("期望 %#v，实际 %#v", c.want, ret)
			}
			if len(i.errors) != c.errs {
				t.Fatalf("期望 errors=%d，实际 %v", c.errs, i.errors)
			}
		})
	}

	t.Run("too many vars", func(t *testing.T) {
		i := NewInterpreter()
		stmt := &ast.WhileInStmt{
			VarNames:  []*ast.Identifier{{Name: "a"}, {Name: "b"}, {Name: "c"}},
			Container: &ast.List{Elements: []ast.Expression{&ast.Integer{Value: 1}}},
			Body:      &ast.BlockStmt{},
		}
		intXNil(t, i.evaluateWhileInStmt(stmt, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("zero vars", func(t *testing.T) {
		i := NewInterpreter()
		stmt := &ast.WhileInStmt{
			VarNames:  []*ast.Identifier{},
			Container: &ast.List{Elements: []ast.Expression{&ast.Integer{Value: 1}}},
			Body:      &ast.BlockStmt{},
		}
		intXNil(t, i.evaluateWhileInStmt(stmt, i.global, 1))
	})
}

// -------------------------------------------------------------------------
// 嵌套块中的 break/continue 控制流（修复后不再 panic）
// -------------------------------------------------------------------------

func TestIntXNestedBlockBreakContinue(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int64
	}{
		{"for break nested", `
var sum = 0
for var i = 0; i < 3; i++ {
	if (true) {
		{ break }
	}
	sum = sum + 1
}
return sum
`, 0},
		{"for continue nested", `
var sum = 0
for var i = 0; i < 3; i++ {
	if (true) {
		{ continue }
	}
	sum = sum + 1
}
return sum
`, 0},
		{"while break nested", `
var i = 0
while i < 3 {
	i = i + 1
	if (true) {
		{ break }
	}
}
return i
`, 1},
		{"while continue nested", `
var i = 0
while i < 3 {
	i = i + 1
	if (true) {
		{ continue }
	}
}
return i
`, 3},
		{"forin break nested", `
var n = 0
for x in [1,2,3] {
	if (true) {
		{ break }
	}
	n = n + 1
}
return n
`, 0},
		{"forin continue nested", `
var n = 0
for x in [1,2,3] {
	if (true) {
		{ continue }
	}
	n = n + 1
}
return n
`, 0},
		{"whilein break nested", `
var n = 0
var seen = 0
while x in [1,2,3] {
	if (true) {
		{ break }
	}
	n = n + 1
}
return n
`, 0},
		{"whilein continue nested", `
var n = 0
while x in [1,2,3] {
	if (true) {
		{ continue }
	}
	n = n + 1
}
return n
`, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ret := intXRunSource(t, c.src)
			intXInt(t, ret, c.want)
		})
	}

	// 单层块内的 break 是正常的。
	i, ret := intXRunSource(t, `
var i = 0
while (i < 3) {
	i = i + 1
	if (i == 2) {
		break
	}
}
return i
`)
	intXInt(t, ret, 2)
	_ = i
}

func TestIntXBlockStmtDirect(t *testing.T) {
	// 直接覆盖 evaluateBlockStmt 对 BreakStmt/ContinueStmt 的直接处理分支。
	i := NewInterpreter()
	ctx := NewContext(nil)
	intXNil(t, i.evaluateBlockStmt(&ast.BlockStmt{Stmts: []ast.Statement{&ast.BreakStmt{}}}, ctx, 1))
	if !ctx.hasBreak {
		t.Fatalf("break 应设置 hasBreak")
	}
	ctx.hasBreak = false
	intXNil(t, i.evaluateBlockStmt(&ast.BlockStmt{Stmts: []ast.Statement{&ast.ContinueStmt{}}}, ctx, 1))
	if !ctx.hasContinue {
		t.Fatalf("continue 应设置 hasContinue")
	}
	ctx.hasContinue = false
	intXNil(t, i.evaluateBlockStmt(&ast.BlockStmt{Stmts: []ast.Statement{&ast.ExpressionStmt{Expr: &ast.Integer{Value: 1}}}}, ctx, 1))
}

func TestIntXBlockScopeLeak(t *testing.T) {
	// 修复后块内 var 不再泄漏到块外。
	i, ret := intXRunSource(t, `
if (true) {
	var y = 5
}
return y
`)
	intXNil(t, ret)
	if len(i.errors) == 0 {
		t.Fatalf("块外读取块内变量应产生错误（作用域已隔离）")
	}

	// 修复后两层嵌套块可以读到祖父变量。
	i, ret = intXRunSource(t, `
var x = 1
{
	var y = 2
	{
		var z = 3
		return x + y + z
	}
}
`)
	intXInt(t, ret, 6)
	if len(i.errors) != 0 {
		t.Fatalf("两层嵌套应能读到祖父变量，实际 errors=%v", i.errors)
	}

	// 只有一层父级时正常。
	i, ret = intXRunSource(t, `var x = 1; { var y = 2; return x + y }`)
	intXInt(t, ret, 3)
	_ = i
}

func TestIntXReturnStmt(t *testing.T) {
	i, ret := intXRunSource(t, `return 10; var x = 2; return x`)
	intXInt(t, ret, 10)
	if !i.global.hasReturn {
		t.Fatalf("return 后 hasReturn 应为 true")
	}

	// 解析器目前不支持裸 `return`（parseReturnStatement 会把 EOF 当表达式解析并报错），
	// 因此直接构造 AST 覆盖 evaluateReturnStmt 的 nil Expr 分支。
	i = NewInterpreter()
	intXNil(t, i.evaluateReturnStmt(&ast.ReturnStmt{}, i.global, 1))
	if !i.global.hasReturn {
		t.Fatalf("空 return 也应设置 hasReturn")
	}

	prog, errs := intXParseRaw(``)
	if len(errs) != 0 {
		t.Fatalf("空程序不应有解析错误: %v", errs)
	}
	i = NewInterpreter()
	ret, err := i.Interpret(prog)
	if err != nil || ret != nil {
		t.Fatalf("空程序应返回 (nil,nil)，实际 %v,%v", ret, err)
	}

	// 多语句无 return。
	i, ret = intXRunSource(t, `var a = 1; var b = 2; a + b`)
	intXNil(t, ret)

	// if 中的 return 会透传到全局上下文。
	i, ret = intXRunSource(t, `
if (10 > 1) {
	if (10 > 1) {
		return 10
	}
	return 1
}
`)
	intXInt(t, ret, 10)
	_ = i
}

// -------------------------------------------------------------------------
// 表达式：字面量 / 二元 / 一元 / 后缀 / 调用 / 列表 / 字典 / 下标 / 链式
// -----------------------------------------------------------------

func TestIntXExpressions(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Value
	}{
		{"int", `return 5`, int64(5)},
		{"float", `return 5.5`, 5.5},
		{"string", `return "abc"`, "abc"},
		{"bool", `return true`, true},
		{"add", `return 1 + 2`, int64(3)},
		{"sub", `return 5 - 3`, int64(2)},
		{"mul", `return 2 * 3`, int64(6)},
		{"div", `return 7 / 2`, int64(3)},
		{"mod", `return 7 % 3`, int64(1)},
		{"int+float", `return 1 + 2.5`, 3.5},
		{"float+int", `return 2.5 + 1`, 3.5},
		{"float*int", `return 2.5 * 2`, 5.0},
		{"string concat", `return "a" + "b"`, "ab"},
		{"int+string", `return 1 + "a"`, "1a"},
		{"float+string", `return 1.5 + "a"`, "1.500000a"},
		{"string+int", `return "a" + 1`, "a1"},
		{"string+bool", `return "a" + true`, "atrue"},
		{"eq int", `return 1 == 1`, true},
		{"ne", `return 1 != 2`, true},
		{"eq mixed false", `return 1 == 1.0`, false},
		{"lt", `return 1 < 2`, true},
		{"le", `return 2 <= 2`, true},
		{"gt", `return 2 > 1`, true},
		{"ge", `return 2 >= 2`, true},
		{"string lt", `return "abc" < "abd"`, true},
		{"and", `return true && false`, false},
		{"or", `return false || true`, true},
		{"and truthy", `return 1 && 2`, true},
		{"or truthy", `return 0 || 2`, true},
		{"list eq", `return [1,2] == [1,2]`, true},
		{"list ne len", `return [1,2] == [1]`, false},
		{"dict eq", `return {"a":1} == {"a":1}`, true},
		{"list add", `return [1,2] + [3]`, []Value{int64(1), int64(2), int64(3)}},
		{"list add scalar", `return [1] + 2`, []Value{int64(1), int64(2)}},
		{"dict merge", `return {"a":1} + {"b":2}`, DictType{"a": int64(1), "b": int64(2)}},
		{"precedence", `return 1 + 2 * 3`, int64(7)},
		{"paren", `return (1 + 2) * 3`, int64(9)},
		{"unary minus int", `return -5`, int64(-5)},
		{"unary minus float", `return -5.5`, -5.5},
		{"not", `return !true`, false},
		{"not truthy", `return !0`, true},
		{"double not", `return !!5`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ret := intXRunSource(t, c.src)
			if !reflect.DeepEqual(ret, c.want) {
				t.Fatalf("源码 %q 期望 %#v，实际 %#v", c.src, c.want, ret)
			}
		})
	}

	// 错误表达式：返回 nil（比较类错误返回 false）并记录 error。
	errCases := []struct {
		name string
		src  string
		want Value
	}{
		{"div zero", `return 7 / 0`, nil},
		{"mod zero", `return 7 % 0`, nil},
		{"unary minus string", `return -"a"`, nil},
		{"int - string", `return 1 - "a"`, nil},
		{"int * string", `return 2 * "a"`, nil},
		{"int % float", `return 7 % 2.5`, nil},
		{"string / int", `return "a" / 2`, nil},
		{"float - string", `return 1.5 - "a"`, nil},
		{"string * int", `return "a" * 2`, nil},
		{"int < string", `return 1 < "a"`, nil},
		{"string < int", `return "a" < 1`, nil},
		{"bool < bool", `return true < false`, nil},
		{"bool + bool", `return true + true`, nil},
	}
	for _, c := range errCases {
		t.Run(c.name, func(t *testing.T) {
			i, ret := intXRunSource(t, c.src)
			if !reflect.DeepEqual(ret, c.want) {
				t.Fatalf("期望 %#v，实际 %#v", c.want, ret)
			}
			if len(i.errors) != 1 {
				t.Fatalf("期望 errors=1，实际 %d: %v", len(i.errors), i.errors)
			}
		})
	}
}

func TestIntXUnaryAndPostfix(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Value
	}{
		{"postfix int", `var x = 5; return x++`, int64(5)},
		{"postfix dec", `var x = 5; x--; return x`, int64(4)},
		{"postfix float", `var f = 1.5; f++; return f`, 2.5},
		{"postfix list elem", `var l = [1,2,3]; l[1]++; return l[1]`, int64(3)},
		{"postfix dict elem", `var d = {"a":1}; d["a"]--; return d["a"]`, int64(0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ret := intXRunSource(t, c.src)
			if !reflect.DeepEqual(ret, c.want) {
				t.Fatalf("期望 %#v，实际 %#v", c.want, ret)
			}
		})
	}

	// 错误/边界分支。
	i, ret := intXRunSource(t, `nope++`)
	intXNil(t, ret)
	if len(i.errors) != 1 {
		t.Fatalf("未定义变量的 ++ 应记录 1 个 error，实际 %v", i.errors)
	}

	i, ret = intXRunSource(t, `var s = "a"; s++; return s`)
	intXNil(t, ret)
	if len(i.errors) != 1 {
		t.Fatalf("字符串 ++ 应记录 1 个 error，实际 %v", i.errors)
	}

	i, _ = intXRunSource(t, `var d = {"a":1}; d["b"]++`)
	if len(i.errors) != 1 {
		t.Fatalf("字典不存在键的 ++ 应记录 1 个 error，实际 %v", i.errors)
	}
	i, _ = intXRunSource(t, `var d = {"a":1}; d[[1]]++`)
	if len(i.errors) != 1 {
		t.Fatalf("字典不可哈希键的 ++ 应记录 1 个 error，实际 %v", i.errors)
	}
	i, _ = intXRunSource(t, `var l = [1]; l[5]++`)
	if len(i.errors) != 1 {
		t.Fatalf("列表越界 ++ 应记录 1 个 error，实际 %v", i.errors)
	}

	// 直接构造 AST 覆盖 evaluatePostfixExpr 的默认左值/非法操作符分支。
	t.Run("unsupported left type", func(t *testing.T) {
		i := NewInterpreter()
		p := &ast.PostfixExpr{Left: &ast.Boolean{Value: true}, Op: "++"}
		intXNil(t, i.evaluatePostfixExpr(p, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("integer literal", func(t *testing.T) {
		i := NewInterpreter()
		p := &ast.PostfixExpr{Left: &ast.Integer{Value: 1}, Op: "++"}
		intXNil(t, i.evaluatePostfixExpr(p, i.global, 1))
		// 数字字面量分支打印提示后继续 increment(nil) 并记录 1 个 error。
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("unsupported operator", func(t *testing.T) {
		i := NewInterpreter()
		i.global.SetVar("intXP", int64(1))
		p := &ast.PostfixExpr{Left: &ast.Identifier{Name: "intXP"}, Op: "**"}
		intXNil(t, i.evaluatePostfixExpr(p, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("increment/decrement unsupported type", func(t *testing.T) {
		i := NewInterpreter()
		intXBool(t, i.increment(true), true)
		if len(i.errors) != 1 {
			t.Fatalf("increment(bool) 应记录 1 个 error，实际 %v", i.errors)
		}
		intXString(t, i.decrement("s"), "s")
		if len(i.errors) != 2 {
			t.Fatalf("decrement(string) 应累计 2 个 error，实际 %v", i.errors)
		}
	})
	t.Run("unary unsupported operator", func(t *testing.T) {
		i := NewInterpreter()
		intXNil(t, i.evaluateUnaryExpr(&ast.UnaryExpr{Op: "~", Expr: &ast.Integer{Value: 1}}, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("binary unsupported operator", func(t *testing.T) {
		i := NewInterpreter()
		intXNil(t, i.evaluateBinaryExpr(&ast.BinaryExpr{
			Op:    "&",
			Left:  &ast.Integer{Value: 1},
			Right: &ast.Integer{Value: 2},
		}, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
}

func TestIntXCallAndChain(t *testing.T) {
	_, ret := intXRunSource(t, `return len("ab")`)
	intXInt(t, ret, 2)

	// 未定义函数：记录 error，返回 nil，Interpret 仍返回 (nil,nil)。
	i, ret := intXRunSource(t, `return nope()`)
	intXNil(t, ret)
	if len(i.errors) != 1 {
		t.Fatalf("未定义函数应记录 1 个 error，实际 %v", i.errors)
	}

	// 函数返回 error 的分支。
	i = NewInterpreter()
	i.global.SetFunc("intXFail", func(args []Value) (Value, error) {
		return nil, fmt.Errorf("intXFail 故意失败")
	})
	prog, errs := intXParseRaw(`return intXFail()`)
	if len(errs) != 0 {
		t.Fatalf("解析错误: %v", errs)
	}
	ret, err := i.Interpret(prog)
	if err == nil || ret != nil {
		t.Fatalf("函数错误时 Interpret 应返回 (nil,error)，实际 %v,%v", ret, err)
	}
	if len(i.errors) != 1 {
		t.Fatalf("函数错误应记录 1 个 error，实际 %v", i.errors)
	}

	// 链式调用：普通链。
	_, ret = intXRunSource(t, `return print("hello").print("world")`)
	intXString(t, ret, "world")

	// 链式调用：变量/字面量作为首调用（_value 包装）。
	i = NewInterpreter()
	i.global.SetFunc("upper", func(args []Value) (Value, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("upper 需要 1 个参数")
		}
		return strings.ToUpper(fmt.Sprint(args[0])), nil
	})
	prog, errs = intXParseRaw(`return "abc".upper()`)
	if len(errs) != 0 {
		t.Fatalf("链式调用解析错误: %v", errs)
	}
	ret, _ = i.Interpret(prog)
	intXString(t, ret, "ABC")

	i, ret = intXRunSource(t, `var x = "xyz"; return x.print()`)
	intXString(t, ret, "xyz")

	// 链式调用未定义函数/未定义首调用。
	i, ret = intXRunSource(t, `return "x".nope()`)
	intXNil(t, ret)
	if len(i.errors) != 1 {
		t.Fatalf("链式未定义函数应记录 1 个 error，实际 %v", i.errors)
	}

	i, _ = intXRunSource(t, `return zzz.nope()`)
	if len(i.errors) == 0 {
		t.Fatalf("链式未定义首调用应记录 error")
	}

	// 直接构造 AST：_value 参数个数错误、后续调用函数错误。
	t.Run("_value two args", func(t *testing.T) {
		i := NewInterpreter()
		chain := &ast.ChainCallExpr{Calls: []*ast.CallExpr{{
			Function: &ast.Identifier{Name: "_value"},
			Args:     []ast.Expression{&ast.Integer{Value: 1}, &ast.Integer{Value: 2}},
		}}}
		intXNil(t, i.evaluateChainCall(chain, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("chain subsequent error", func(t *testing.T) {
		i := NewInterpreter()
		i.global.SetFunc("intXFail", func(args []Value) (Value, error) {
			return nil, fmt.Errorf("chain fail")
		})
		chain := &ast.ChainCallExpr{Calls: []*ast.CallExpr{
			{Function: &ast.Identifier{Name: "print"}, Args: []ast.Expression{&ast.String{Value: "a"}}},
			{Function: &ast.Identifier{Name: "intXFail"}},
		}}
		intXNil(t, i.evaluateChainCall(chain, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
	t.Run("chain first call unknown identifier", func(t *testing.T) {
		i := NewInterpreter()
		chain := &ast.ChainCallExpr{Calls: []*ast.CallExpr{
			{Function: &ast.Identifier{Name: "intXNoSuchThing"}},
			{Function: &ast.Identifier{Name: "print"}},
		}}
		intXNil(t, i.evaluateChainCall(chain, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("应记录 1 个 error，实际 %v", i.errors)
		}
	})
}

func TestIntXIndexExpr(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Value
		ok   bool
	}{
		{"list index", `return [1,2,3][1]`, int64(2), true},
		{"list index expr", `return [1,2,3][1+1]`, int64(3), true},
		{"dict index", `return {"a":1}["a"]`, int64(1), true},
		{"nested", `return {"a":{"b":2}}["a"]["b"]`, int64(2), true},
		{"list out of range", `return [1,2][5]`, nil, false},
		{"list negative", `return [1,2][-1]`, nil, false},
		{"list float index", `return [1,2][1.5]`, nil, false},
		{"dict missing key", `return {"a":1}["b"]`, nil, false},
		{"dict unhashable key", `return {"a":1}[[1]]`, nil, false},
		{"non container", `return "abc"[0]`, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i, ret := intXRunSource(t, c.src)
			if c.ok {
				if !reflect.DeepEqual(ret, c.want) {
					t.Fatalf("期望 %#v，实际 %#v", c.want, ret)
				}
				if len(i.errors) != 0 {
					t.Fatalf("不应有 error: %v", i.errors)
				}
				return
			}
			intXNil(t, ret)
			if len(i.errors) != 1 {
				t.Fatalf("期望 1 个 error，实际 %v", i.errors)
			}
		})
	}
}

func TestIntXDictExprAndMarshalJSON(t *testing.T) {
	i, ret := intXRunSource(t, `return {"a": 1, "b": {"c": [1, "x"]}}`)
	d := intXDict(t, ret)
	intXInt(t, d["a"], int64(1))
	nested := intXDict(t, d["b"])
	list := intXList(t, nested["c"])
	intXInt(t, list[0], int64(1))
	intXString(t, list[1], "x")
	_ = i

	// 不可哈希键。
	i, ret = intXRunSource(t, `return {[1]: 2}`)
	intXNil(t, ret)
	if len(i.errors) != 1 {
		t.Fatalf("不可哈希字典键应记录 1 个 error，实际 %v", i.errors)
	}

	t.Run("MarshalJSON basic", func(t *testing.T) {
		dt := DictType{
			"name":   "John",
			int64(1): "one",
			true:     "yes",
			1.5:      "f",
			"nested": DictType{"a": []Value{int64(1), "b", DictType{"c": int64(2)}}},
		}
		b, err := dt.MarshalJSON()
		if err != nil {
			t.Fatalf("MarshalJSON 不应失败: %v", err)
		}
		var out map[string]interface{}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("MarshalJSON 输出不是合法 JSON: %v\n%s", err, b)
		}
		for _, k := range []string{"name", "1", "true", "1.5"} {
			if _, ok := out[k]; !ok {
				t.Fatalf("缺少键 %q，输出=%v", k, out)
			}
		}
		nested, ok := out["nested"].(map[string]interface{})
		if !ok {
			t.Fatalf("嵌套 DictType 未被序列化: %T", out["nested"])
		}
		if _, ok := nested["a"]; !ok {
			t.Fatalf("嵌套列表未序列化: %v", nested)
		}
	})

	t.Run("MarshalJSON nil dict", func(t *testing.T) {
		var dt DictType
		b, err := dt.MarshalJSON()
		if err != nil {
			t.Fatalf("nil DictType 序列化失败: %v", err)
		}
		if !strings.Contains(string(b), "{") {
			t.Fatalf("输出异常: %s", b)
		}
	})

	t.Run("MarshalJSON error for func value", func(t *testing.T) {
		dt := DictType{"bad": func() {}}
		if _, err := dt.MarshalJSON(); err == nil {
			t.Fatalf("函数值应导致序列化失败")
		}
	})

	t.Run("nil key default string", func(t *testing.T) {
		dt := DictType{nil: int64(1)}
		b, err := dt.MarshalJSON()
		if err != nil {
			t.Fatalf("nil key 序列化失败: %v", err)
		}
		var out map[string]interface{}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("输出不是合法 JSON: %v\n%s", err, b)
		}
		if _, ok := out["<nil>"]; !ok {
			t.Fatalf("nil key 应转成 <nil>，输出=%v", out)
		}
	})
}

// -------------------------------------------------------------------------
// 错误处理：除零/未定义变量/未知函数会记录到 errors 并通过 Interpret 返回给调用方
// -------------------------------------------------------------------------

func TestIntXErrorsAreExposed(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		wantNilRet bool
		wantErrors int
	}{
		{"undefined variable", `return intXMissingVar`, true, 1},
		{"divide by zero", `return 1 / 0`, true, 1},
		{"mod by zero", `return 1 % 0`, true, 1},
		{"unknown function", `return intXNope()`, true, 1},
		{"builtin type error", `return len(1)`, true, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i, err := intXRunSourceErr(t, c.src)
			_ = i
			if err == nil {
				t.Fatalf("修复后执行错误应通过 Interpret 返回，实际 err=nil")
			}
			if len(i.Errors()) != c.wantErrors {
				t.Fatalf("期望 errors=%d，实际 %d: %v", c.wantErrors, len(i.Errors()), i.Errors())
			}
		})
	}

	// ErrorShow / ErrorMessage 记录 errors（不再终止进程）。
	i := NewInterpreter()
	i.ErrorShow(1, "intX ErrorShow")
	i.ErrorMessage("intX ErrorMessage")
	if len(i.errors) != 2 {
		t.Fatalf("ErrorShow/ErrorMessage 应记录 errors，实际 %v", i.errors)
	}

	// 错误会中断后续语句并向调用方返回。
	i, ret := intXRunSource(t, `var a = 1; len(1); a = a + 1; return a`)
	intXNil(t, ret)
	if len(i.errors) != 1 {
		t.Fatalf("期望 errors=1，实际 %v", i.errors)
	}
}

// -------------------------------------------------------------------------
// base_fn.go：bool / add / sub / mul / div / mod / equal / valuesEqual / less / greater
// -------------------------------------------------------------------------

func TestIntXBaseBool(t *testing.T) {
	cases := []struct {
		name string
		in   Value
		want bool
	}{
		{"bool true", true, true},
		{"bool false", false, false},
		{"int64 zero", int64(0), false},
		{"int64 nonzero", int64(-1), true},
		{"float64 zero", float64(0), false},
		{"float64 nonzero", 0.5, true},
		{"string empty", "", false},
		{"string nonempty", "x", true},
		{"nil", nil, false},
		{"list default nonnil", []Value{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.bool(c.in) }, c.want, 0)
		})
	}
}

func TestIntXBaseAddSubMul(t *testing.T) {
	// add
	addCases := []struct {
		name       string
		l, r       Value
		want       Value
		wantErrors int
	}{
		{"int+int", int64(1), int64(2), int64(3), 0},
		{"int+float", int64(1), 2.5, 3.5, 0},
		{"int+string", int64(1), "a", "1a", 0},
		{"float+int", 1.5, int64(2), 3.5, 0},
		{"float+float", 1.5, 2.5, 4.0, 0},
		{"float+string", 1.5, "a", "1.500000a", 0},
		{"string+int", "a", int64(1), "a1", 0},
		{"string+bool", "a", true, "atrue", 0},
		{"string+nil", "a", nil, "a<nil>", 0},
		{"list+list", []Value{int64(1)}, []Value{int64(2)}, []Value{int64(1), int64(2)}, 0},
		{"list+scalar", []Value{int64(1)}, int64(2), []Value{int64(1), int64(2)}, 0},
		{"dict+dict", DictType{"a": int64(1)}, DictType{"b": int64(2)}, DictType{"a": int64(1), "b": int64(2)}, 0},
		{"dict+list error", DictType{"a": int64(1)}, []Value{}, nil, 1},
		{"bool+bool error", true, false, nil, 1},
	}
	for _, c := range addCases {
		t.Run("add "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.add(c.l, c.r) }, c.want, c.wantErrors)
		})
	}

	// sub
	subCases := []struct {
		name       string
		l, r       Value
		want       Value
		wantErrors int
	}{
		{"int-int", int64(5), int64(2), int64(3), 0},
		{"int-float", int64(5), 1.5, 3.5, 0},
		{"int-string error", int64(5), "a", nil, 1},
		{"float-int", 5.5, int64(1), 4.5, 0},
		{"float-float", 5.5, 1.5, 4.0, 0},
		{"float-string error", 5.5, "a", nil, 1},
		{"string-int error", "a", int64(1), nil, 1},
	}
	for _, c := range subCases {
		t.Run("sub "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.sub(c.l, c.r) }, c.want, c.wantErrors)
		})
	}

	// mul
	mulCases := []struct {
		name       string
		l, r       Value
		want       Value
		wantErrors int
	}{
		{"int*int", int64(2), int64(3), int64(6), 0},
		{"int*float", int64(2), 1.5, 3.0, 0},
		{"int*string error", int64(2), "a", nil, 1},
		{"float*int", 1.5, int64(2), 3.0, 0},
		{"float*float", 1.5, 1.5, 2.25, 0},
		{"float*string error", 1.5, "a", nil, 1},
		{"string*int error", "a", int64(1), nil, 1},
	}
	for _, c := range mulCases {
		t.Run("mul "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.mul(c.l, c.r) }, c.want, c.wantErrors)
		})
	}
}

func TestIntXBaseDivMod(t *testing.T) {
	divCases := []struct {
		name       string
		l, r       Value
		want       Value
		wantErrors int
	}{
		{"int/int", int64(7), int64(2), int64(3), 0},
		{"int/int zero", int64(7), int64(0), nil, 1},
		{"int/float", int64(7), 2.0, 3.5, 0},
		{"int/float zero", int64(7), 0.0, nil, 1},
		{"int/string error", int64(7), "a", nil, 1},
		{"float/int", 7.5, int64(2), 3.75, 0},
		{"float/int zero", 7.5, int64(0), nil, 1},
		{"float/float", 7.5, 2.5, 3.0, 0},
		{"float/float zero", 7.5, 0.0, nil, 1},
		{"float/string error", 7.5, "a", nil, 1},
		{"string/int error", "a", int64(2), nil, 1},
	}
	for _, c := range divCases {
		t.Run("div "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.div(c.l, c.r) }, c.want, c.wantErrors)
		})
	}

	modCases := []struct {
		name       string
		l, r       Value
		want       Value
		wantErrors int
	}{
		{"int%int", int64(7), int64(3), int64(1), 0},
		{"int%zero", int64(7), int64(0), nil, 1},
		{"int%float error", int64(7), 2.0, nil, 1},
		{"float%int error", 7.5, int64(2), nil, 1},
	}
	for _, c := range modCases {
		t.Run("mod "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.mod(c.l, c.r) }, c.want, c.wantErrors)
		})
	}
}

func TestIntXBaseEqualAndCompare(t *testing.T) {
	equalCases := []struct {
		name string
		l, r Value
		want bool
	}{
		{"list equal", []Value{int64(1), int64(2)}, []Value{int64(1), int64(2)}, true},
		{"list diff len", []Value{int64(1), int64(2)}, []Value{int64(1)}, false},
		{"list diff elem", []Value{int64(1)}, []Value{int64(2)}, false},
		{"list vs nonlist", []Value{int64(1)}, int64(1), false},
		{"dict equal", DictType{"a": int64(1)}, DictType{"a": int64(1)}, true},
		{"dict diff", DictType{"a": int64(1)}, DictType{"a": int64(2)}, false},
		{"mixed numeric", int64(1), 1.0, false},
		{"nil nil", nil, nil, true},
		{"string", "a", "a", true},
	}
	for _, c := range equalCases {
		t.Run("equal "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.equal(c.l, c.r) }, c.want, 0)
		})
	}

	valuesEqualCases := []struct {
		name string
		l, r Value
		want bool
	}{
		{"list equal", []Value{int64(1), []Value{int64(2)}}, []Value{int64(1), []Value{int64(2)}}, true},
		{"list diff len", []Value{int64(1)}, []Value{}, false},
		{"list diff nested", []Value{[]Value{int64(1)}}, []Value{[]Value{int64(2)}}, false},
		{"list vs nonlist", []Value{int64(1)}, int64(1), false},
		{"dict equal nested", DictType{"a": []Value{int64(1)}}, DictType{"a": []Value{int64(1)}}, true},
		{"dict diff len", DictType{"a": int64(1)}, DictType{}, false},
		{"dict missing key", DictType{"a": int64(1)}, DictType{"b": int64(1)}, false},
		{"dict diff value", DictType{"a": int64(1)}, DictType{"a": int64(2)}, false},
		{"dict vs non dict", DictType{"a": int64(1)}, int64(1), false},
		{"default", int64(1), int64(1), true},
	}
	for _, c := range valuesEqualCases {
		t.Run("valuesEqual "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.valuesEqual(c.l, c.r) }, c.want, 0)
		})
	}

	lessCases := []struct {
		name       string
		l, r       Value
		want       bool
		wantErrors int
	}{
		{"int<int", int64(1), int64(2), true, 0},
		{"int<float", int64(1), 1.5, true, 0},
		{"float<int", 1.5, int64(2), true, 0},
		{"float<float", 1.5, 1.5, false, 0},
		{"string<string", "a", "b", true, 0},
		{"int<string error", int64(1), "a", false, 1},
		{"string<int error", "a", int64(1), false, 1},
		{"bool<bool error", true, false, false, 1},
	}
	for _, c := range lessCases {
		t.Run("less "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.less(c.l, c.r) }, c.want, c.wantErrors)
		})
	}

	greaterCases := []struct {
		name       string
		l, r       Value
		want       bool
		wantErrors int
	}{
		{"int>int", int64(2), int64(1), true, 0},
		{"int>float", int64(2), 1.5, true, 0},
		{"float>int", 1.5, int64(1), true, 0},
		{"float>float", 1.5, 1.5, false, 0},
		{"string>string", "b", "a", true, 0},
		{"int>string error", int64(1), "a", false, 1},
		{"string>int error", "a", int64(1), false, 1},
		{"bool>bool error", true, false, false, 1},
	}
	for _, c := range greaterCases {
		t.Run("greater "+c.name, func(t *testing.T) {
			intXCall(t, func(i *Interpreter) Value { return i.greater(c.l, c.r) }, c.want, c.wantErrors)
		})
	}
}

// -------------------------------------------------------------------------
// builtin_fn.go：每个内置函数的正常 + 参数不足 / 类型错误分支
// -------------------------------------------------------------------------

func TestIntXBuiltinPrint(t *testing.T) {
	intXBuiltinCall(t, builtinPrint, nil, nil, false)
	v := intXBuiltinCall(t, builtinPrint, []Value{int64(1), "a"}, "a", false)
	intXString(t, v, "a")
	v = intXBuiltinCall(t, builtinPrint, []Value{DictType{"a": int64(1)}}, DictType{"a": int64(1)}, false)
	intXDict(t, v)
	intXEqual(t, v, DictType{"a": int64(1)})
	// 覆盖 print 中 dictToString 的多种容器分支。
	_, err := builtinPrint([]Value{
		[]Value{int64(1), "a"},
		map[interface{}]interface{}{"k": "v"},
		map[string]string{"k": "v"},
		[]map[string]string{{"k": "v"}},
	})
	if err != nil {
		t.Fatalf("print 不应返回 error: %v", err)
	}
}

func TestIntXDictToString(t *testing.T) {
	cases := []struct {
		name string
		in   Value
		want string
	}{
		{"nil", nil, "nil"},
		{"nil dict", DictType(nil), "dict[]"},
		{"dict", DictType{"a": int64(1)}, "dict[a:1]"},
		{"list", []Value{int64(1), "a"}, "[1, a]"},
		{"nested dict in list", []Value{DictType{"b": int64(2)}}, "[dict[b:2]]"},
		{"nil string map", map[string]string(nil), "dict[]"},
		{"string map", map[string]string{"k": "v"}, "dict[k:v]"},
		{"string map arr", []map[string]string{{"k": "v"}}, "dict[0:dict[k:v]]"},
		{"nil string map arr", []map[string]string(nil), "dict[]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := dictToString(c.in); got != c.want {
				t.Fatalf("期望 %q，实际 %q", c.want, got)
			}
		})
	}
}

func TestIntXBuiltinConversions(t *testing.T) {
	// int
	intCases := []struct {
		name string
		in   Value
		want Value
		err  bool
	}{
		{"int64", int64(5), int64(5), false},
		{"float64", 5.9, int64(5), false},
		{"string", "42", int64(42), false},
		{"bad string", "not-a-number", nil, true},
		{"true", true, int64(1), false},
		{"false", false, int64(0), false},
		{"nil", nil, nil, true},
	}
	for _, c := range intCases {
		t.Run("int "+c.name, func(t *testing.T) {
			intXBuiltinCall(t, builtinInt, []Value{c.in}, c.want, c.err)
		})
	}
	intXBuiltinCall(t, builtinInt, nil, nil, true)
	intXBuiltinCall(t, builtinInt, []Value{int64(1), int64(2)}, nil, true)

	// str
	intXBuiltinCall(t, builtinStr, []Value{int64(5)}, "5", false)
	intXBuiltinCall(t, builtinStr, []Value{nil}, "<nil>", false)
	intXBuiltinCall(t, builtinStr, nil, nil, true)
	intXBuiltinCall(t, builtinStr, []Value{int64(1), int64(2)}, nil, true)

	// len
	lenCases := []struct {
		name string
		in   Value
		want Value
		err  bool
	}{
		{"string", "abc", int64(3), false},
		{"list", []Value{int64(1)}, int64(1), false},
		{"dict", DictType{"a": int64(1)}, int64(1), false},
		{"unsupported", int64(1), nil, true},
	}
	for _, c := range lenCases {
		t.Run("len "+c.name, func(t *testing.T) {
			intXBuiltinCall(t, builtinLen, []Value{c.in}, c.want, c.err)
		})
	}
	intXBuiltinCall(t, builtinLen, nil, nil, true)
	intXBuiltinCall(t, builtinLen, []Value{"a", "b"}, nil, true)
}

func TestIntXBuiltinDictHelpers(t *testing.T) {
	// keys
	keys := intXBuiltinCall(t, builtinKeys, []Value{DictType{"a": int64(1)}}, []Value{"a"}, false)
	if l := intXList(t, keys); len(l) != 1 {
		t.Fatalf("keys 长度应为 1，实际 %d", len(l))
	}
	intXBuiltinCall(t, builtinKeys, []Value{[]Value{}}, nil, true)
	intXBuiltinCall(t, builtinKeys, nil, nil, true)

	// values
	values := intXBuiltinCall(t, builtinValues, []Value{DictType{"a": int64(1)}}, []Value{int64(1)}, false)
	if l := intXList(t, values); len(l) != 1 {
		t.Fatalf("values 长度应为 1，实际 %d", len(l))
	}
	intXBuiltinCall(t, builtinValues, []Value{[]Value{}}, nil, true)
	intXBuiltinCall(t, builtinValues, nil, nil, true)

	// items
	items := intXBuiltinCall(t, builtinItems, []Value{DictType{"a": int64(1)}}, []Value{[]Value{"a", int64(1)}}, false)
	if l := intXList(t, items); len(l) != 1 {
		t.Fatalf("items 长度应为 1，实际 %d", len(l))
	}
	intXBuiltinCall(t, builtinItems, []Value{[]Value{}}, nil, true)
	intXBuiltinCall(t, builtinItems, nil, nil, true)

	// has：dict 命中/未命中。
	intXBuiltinCall(t, builtinHas, []Value{DictType{"a": int64(1)}, "a"}, true, false)
	intXBuiltinCall(t, builtinHas, []Value{DictType{"a": int64(1)}, "b"}, false, false)
	intXBuiltinCall(t, builtinHas, []Value{[]Value{int64(1), int64(2)}, int64(2)}, true, false)
	intXBuiltinCall(t, builtinHas, []Value{[]Value{int64(1), int64(2)}, int64(9)}, false, false)
	intXBuiltinCall(t, builtinHas, []Value{"not-container", "a"}, nil, true)
	intXBuiltinCall(t, builtinHas, nil, nil, true)
	intXBuiltinCall(t, builtinHas, []Value{DictType{}}, nil, true)

	// 修复后列表元素使用深度比较，嵌套列表/字典不再 panic。
	t.Run("has list of list", func(t *testing.T) {
		got, err := builtinHas([]Value{[]Value{[]Value{int64(1)}}, []Value{int64(1)}})
		if err != nil {
			t.Fatalf("has 嵌套列表不应报错: %v", err)
		}
		if got != true {
			t.Fatalf("has 嵌套列表应命中，实际 %v", got)
		}
	})

	// delete
	d := DictType{"a": int64(1)}
	intXBuiltinCall(t, builtinDelete, []Value{d, "a"}, nil, false)
	if _, ok := d["a"]; ok {
		t.Fatalf("delete 未删除键")
	}
	intXBuiltinCall(t, builtinDelete, []Value{"not-dict", "a"}, nil, true)
	intXBuiltinCall(t, builtinDelete, nil, nil, true)
	intXBuiltinCall(t, builtinDelete, []Value{DictType{}}, nil, true)
}

func TestIntXBuiltinTypeOf(t *testing.T) {
	cases := []struct {
		name string
		in   Value
		want string
	}{
		{"int64", int64(1), "int"},
		{"float64", 1.5, "float"},
		{"string", "a", "string"},
		{"bool", true, "bool"},
		{"[]Value", []Value{}, "list"},
		{"[]interface{}", []interface{}{}, "list"},
		{"[]int", []int{}, "list"},
		{"map[Value]Value", map[Value]Value{}, "dict"},
		{"map[interface{}]interface{}", map[interface{}]interface{}{}, "dict"},
		{"DictType", DictType{}, "dict"},
		// BUG(builtin_fn.go:333-340)：fallback 里写的是 "map[string]interface{}"，
		// 而 fmt.Sprintf("%T") 实际输出 "map[string]interface {}"（带空格），永远不会命中，
		// 因此 map[string]interface{} 被判成 "unknown"。
		{"map[string]interface{}", map[string]interface{}{}, "unknown"},
		{"nil", nil, "unknown"},
		{"struct", struct{}{}, "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			intXBuiltinCall(t, builtinTypeOf, []Value{c.in}, c.want, false)
		})
	}
	intXBuiltinCall(t, builtinTypeOf, nil, nil, true)
	intXBuiltinCall(t, builtinTypeOf, []Value{int64(1), int64(2)}, nil, true)
}

func TestIntXBuiltinCopyAppendExitTpl(t *testing.T) {
	// copy：gob 编解码失败被静默吞掉，返回 nil,nil。
	intXBuiltinCall(t, builtinCopy, []Value{int64(5), new(int64)}, nil, false)
	intXBuiltinCall(t, builtinCopy, []Value{func() {}, new(int64)}, nil, false)
	intXBuiltinCall(t, builtinCopy, []Value{int64(5), nil}, nil, false)
	intXBuiltinCall(t, builtinCopy, []Value{int64(5)}, nil, true)
	intXBuiltinCall(t, builtinCopy, nil, nil, true)

	// append
	got := intXBuiltinCall(t, builtAppend, []Value{[]Value{int64(1)}, int64(2)}, []Value{int64(1), int64(2)}, false)
	intXList(t, got)
	intXBuiltinCall(t, builtAppend, []Value{[]Value{}}, nil, true)
	intXBuiltinCall(t, builtAppend, nil, nil, true)
	// 修复后第一个参数不是 []Value 时返回 error，不再 panic。
	t.Run("append non list", func(t *testing.T) {
		if _, err := builtAppend([]Value{int64(1), int64(2)}); err == nil {
			t.Fatalf("append 非列表应返回 error")
		}
	})

	// tpl
	intXBuiltinCall(t, builtTpl, []Value{"hi {{.name}}", DictType{"name": "bob"}}, "hi bob", false)
	intXBuiltinCall(t, builtTpl, []Value{"x"}, nil, true)
	intXBuiltinCall(t, builtTpl, []Value{"x", "not-dict"}, nil, true)
	intXBuiltinCall(t, builtTpl, []Value{int64(1), DictType{}}, nil, true)
	// 修复后模板解析错误会返回 error，不再对 nil 模板 Execute 触发 panic。
	t.Run("bad template", func(t *testing.T) {
		if _, err := builtTpl([]Value{"{{", DictType{}}); err == nil {
			t.Fatalf("坏模板应返回 error")
		}
	})
}

// -------------------------------------------------------------------------
// interactive.go：chrome / http / host 关键字求值
// -------------------------------------------------------------------------

func TestIntXInteractiveChrome(t *testing.T) {
	i := NewInterpreter()
	i.global.SetFunc("chrome", func(args []Value) (Value, error) {
		return args[0], nil
	})
	ret := i.evaluateStmt(&ast.ChromeStmt{Args: []ast.Expression{&ast.String{Value: "hello"}}}, i.global, 1)
	intXString(t, ret, "hello")
	if len(i.errors) != 0 {
		t.Fatalf("chrome 成功不应有 error: %v", i.errors)
	}

	// 未定义 chrome。
	i = NewInterpreter()
	intXNil(t, i.evaluateChromeStmt(&ast.ChromeStmt{}, i.global, 1))
	if len(i.errors) != 1 {
		t.Fatalf("未定义 chrome 应记录 1 个 error，实际 %v", i.errors)
	}

	// chrome 调用返回 error。
	i = NewInterpreter()
	i.global.SetFunc("chrome", func(args []Value) (Value, error) { return nil, fmt.Errorf("chrome fail") })
	intXNil(t, i.evaluateChromeStmt(&ast.ChromeStmt{Args: []ast.Expression{&ast.String{Value: "a"}}}, i.global, 1))
	if len(i.errors) != 1 {
		t.Fatalf("chrome 错误应记录 1 个 error，实际 %v", i.errors)
	}
}

func TestIntXInteractiveHTTP(t *testing.T) {
	// 成功：参数解析 + 变量替换 + 非字符串参数忽略。
	i := NewInterpreter()
	var captured map[string]Value
	i.global.SetVar("intXUrlVar", "https://example.test/u")
	i.global.SetFunc("http", func(args []Value) (Value, error) {
		captured = args[0].(map[string]Value)
		return "intX-http-ok", nil
	})
	stmt := &ast.HttpStmt{Args: []ast.Expression{
		&ast.String{Value: "get"},
		&ast.String{Value: "url=intXUrlVar"},
		&ast.String{Value: "to=rse"},
		&ast.String{Value: "body=payload"},
		&ast.Integer{Value: 5},
	}}
	ret := i.evaluateStmt(stmt, i.global, 1)
	intXString(t, ret, "intX-http-ok")
	if len(i.errors) != 0 {
		t.Fatalf("http 成功不应有 error: %v", i.errors)
	}
	if captured["method"] != "get" {
		t.Fatalf("method 解析错误: %v", captured)
	}
	if captured["url"] != "https://example.test/u" {
		t.Fatalf("url 变量替换错误: %v", captured)
	}
	if captured["to"] != "rse" {
		t.Fatalf("to 解析错误: %v", captured)
	}
	if captured["body"] != "payload" {
		t.Fatalf("body 解析错误: %v", captured)
	}

	// 变量不存在时按字面量处理。
	i = NewInterpreter()
	i.global.SetFunc("http", func(args []Value) (Value, error) {
		captured = args[0].(map[string]Value)
		return "ok", nil
	})
	intXString(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{
		&ast.String{Value: "get"},
		&ast.String{Value: "url=intXNoSuchVar"},
	}}, i.global, 1), "ok")
	if captured["url"] != "intXNoSuchVar" {
		t.Fatalf("不存在的变量应按字面量处理: %v", captured)
	}

	// 未定义 http / 无参数 / 非法 method / 缺 url / 参数没值。
	i = NewInterpreter()
	intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{&ast.String{Value: "get"}}}, i.global, 1))

	i = NewInterpreter()
	i.global.SetFunc("http", func(args []Value) (Value, error) { return "ok", nil })
	intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{}, i.global, 1))
	intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{
		&ast.String{Value: "trace"},
		&ast.String{Value: "url=https://example.test"},
	}}, i.global, 1))
	intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{
		&ast.String{Value: "get"},
		&ast.String{Value: "to=rse"},
	}}, i.global, 1))
	intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{
		&ast.String{Value: "get"},
		&ast.String{Value: "url"},
	}}, i.global, 1))
	intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{
		&ast.String{Value: "get"},
		&ast.String{Value: "url=https://example.test"},
		&ast.String{Value: "to"},
	}}, i.global, 1))
	if len(i.errors) != 5 {
		t.Fatalf("上述 5 个 ErrorShow 分支应各记录 1 个 error，实际 %d: %v", len(i.errors), i.errors)
	}

	// 注册的 http 函数返回 error。
	i = NewInterpreter()
	i.global.SetFunc("http", func(args []Value) (Value, error) { return nil, fmt.Errorf("http fail") })
	intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{
		&ast.String{Value: "get"},
		&ast.String{Value: "url=https://example.test"},
	}}, i.global, 1))
	if len(i.errors) != 1 {
		t.Fatalf("http 错误应记录 1 个 error，实际 %v", i.errors)
	}

	// 修复后 http 第一个参数非 string 不再 panic，而是记录错误。
	t.Run("non string method", func(t *testing.T) {
		i := NewInterpreter()
		i.global.SetFunc("http", func(args []Value) (Value, error) { return nil, nil })
		intXNil(t, i.evaluateHttpStmt(&ast.HttpStmt{Args: []ast.Expression{&ast.Integer{Value: 123}}}, i.global, 1))
		if len(i.errors) != 1 {
			t.Fatalf("非字符串 method 应记录 1 个 error，实际 %v", i.errors)
		}
	})
}

func TestIntXInteractiveHost(t *testing.T) {
	i := NewInterpreter()
	var captured []Value
	i.global.SetFunc("host", func(args []Value) (Value, error) {
		captured = args
		return "host-ok", nil
	})
	ret := i.evaluateStmt(&ast.HostStmt{Args: []ast.Expression{
		&ast.String{Value: "info"},
		&ast.String{Value: "name to=name"},
	}}, i.global, 1)
	intXString(t, ret, "host-ok")
	if len(captured) != 2 || captured[0] != "info" {
		t.Fatalf("host 参数错误: %#v", captured)
	}

	// 未定义 host。
	i = NewInterpreter()
	intXNil(t, i.evaluateHostStmt(&ast.HostStmt{}, i.global, 1))

	// host 无参数。
	i = NewInterpreter()
	i.global.SetFunc("host", func(args []Value) (Value, error) { return nil, nil })
	intXNil(t, i.evaluateHostStmt(&ast.HostStmt{}, i.global, 1))

	// host 返回 error。
	i = NewInterpreter()
	i.global.SetFunc("host", func(args []Value) (Value, error) { return nil, fmt.Errorf("host fail") })
	intXNil(t, i.evaluateHostStmt(&ast.HostStmt{Args: []ast.Expression{&ast.String{Value: "info"}}}, i.global, 1))
	if len(i.errors) != 1 {
		t.Fatalf("host 错误应记录 1 个 error，实际 %v", i.errors)
	}
}

func TestIntXDispatchDefaults(t *testing.T) {
	// evaluateStmt/evaluateExpr 的 default 分支只打印错误（IsREPL=true 时不会 os.Exit）。
	i := NewInterpreter()
	intXNil(t, i.evaluateStmt(nil, i.global, 1))
	i = NewInterpreter()
	intXNil(t, i.evaluateExpr(nil, i.global, 1))
}

// -------------------------------------------------------------------------
// _examples 行为测试用的等价测试替身
//
// 说明：本文件位于 package interpreter 内，若 import "ChromeBot/dsl/builtins"
// 会形成 import cycle（builtins -> interpreter），因此无法在这里调用
// builtins.RegisterBuiltins（已在交付说明与 findings 中记录该限制）。
// 为了让 _examples 脚本真正经过 lexer+parser+Interpreter 全链路执行，这里把脚本
// 依赖的函数注册成语义等价、完全离线的 Function；真实 builtins 的独立单元测试
// 由其它包负责（不在本文件覆盖范围内）。
// -------------------------------------------------------------------------

type intXScriptFakes struct {
	httpCalls     []map[string]Value
	jsonSaveCalls [][]Value
}

func intXUpper(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("upper 需要 1 个参数")
	}
	return strings.ToUpper(fmt.Sprint(args[0])), nil
}

func intXLower(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("lower 需要 1 个参数")
	}
	return strings.ToLower(fmt.Sprint(args[0])), nil
}

func intXRepeat(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("repeat 需要 2 个参数")
	}
	n, ok := args[1].(int64)
	if !ok {
		return nil, fmt.Errorf("repeat 第二个参数必须是整数")
	}
	if n < 0 || n > 100 {
		return nil, fmt.Errorf("repeat 次数超出测试替身范围")
	}
	return strings.Repeat(fmt.Sprint(args[0]), int(n)), nil
}

func intXTrim(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("trim 需要 1 个参数")
	}
	return strings.TrimSpace(fmt.Sprint(args[0])), nil
}

func intXSplit(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("split 需要 2 个参数")
	}
	parts := strings.Split(fmt.Sprint(args[0]), fmt.Sprint(args[1]))
	out := make([]Value, len(parts))
	for idx, p := range parts {
		out[idx] = p
	}
	return out, nil
}

func intXReplace(args []Value) (Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("replace 需要 3 个参数")
	}
	return strings.ReplaceAll(fmt.Sprint(args[0]), fmt.Sprint(args[1]), fmt.Sprint(args[2])), nil
}

func intXReplaceN(args []Value) (Value, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("replaceN 需要 4 个参数")
	}
	n, ok := args[3].(int64)
	if !ok {
		return nil, fmt.Errorf("replaceN 第四个参数必须是整数")
	}
	return strings.Replace(fmt.Sprint(args[0]), fmt.Sprint(args[1]), fmt.Sprint(args[2]), int(n)), nil
}

// intXReg 与 builtins 的 Reg 语义一致：正则提取所有匹配串，返回 []Value。
func intXReg(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Reg 需要 2 个参数")
	}
	s, ok := args[0].(string)
	pat, ok2 := args[1].(string)
	if !ok || !ok2 {
		return nil, fmt.Errorf("Reg 参数必须是字符串")
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, err
	}
	matches := re.FindAllString(s, -1)
	out := make([]Value, len(matches))
	for idx, m := range matches {
		out[idx] = m
	}
	return out, nil
}

func intXPassThrough(args []Value) (Value, error) {
	if len(args) == 0 {
		return "", nil
	}
	return args[0], nil
}

func intXTimeNow(args []Value) (Value, error) { return int64(1700000000), nil }
func intXTimeNowMilli(args []Value) (Value, error) {
	return int64(1700000000123), nil
}
func intXTimeSleep(args []Value) (Value, error) { return nil, nil }
func intXTimeDate(args []Value) (Value, error) {
	return "2026-01-02 03:04:05", nil
}
func intXTimeToDate(args []Value) (Value, error) {
	if len(args) == 1 {
		if ts, ok := args[0].(int64); ok {
			return time.Unix(ts, 0).Format("2006-01-02 15:04:05"), nil
		}
	}
	return "2026-01-02 03:04:05", nil
}
func intXTimeToDateAT(args []Value) (Value, error) { return intXTimeToDate(args) }
func intXTimeBeginDay(args []Value) (Value, error) {
	return int64(1700000000), nil
}
func intXTimeEndDay(args []Value) (Value, error) {
	return int64(1700086400), nil
}
func intXAgo(unit int64) Function {
	return func(args []Value) (Value, error) {
		if len(args) == 1 {
			if n, ok := args[0].(int64); ok {
				return int64(1700000000) - n*unit, nil
			}
		}
		return int64(1700000000), nil
	}
}
func intXDayDiffAtUnix(args []Value) (Value, error) {
	if len(args) == 2 {
		a, ok1 := args[0].(int64)
		b, ok2 := args[1].(int64)
		if ok1 && ok2 {
			return (a - b) / 86400, nil
		}
	}
	return int64(0), nil
}
func intXDayDiff(args []Value) (Value, error)  { return int64(0), nil }
func intXNowToEnd(args []Value) (Value, error) { return int64(100), nil }
func intXIsToday(args []Value) (Value, error)  { return "12:00:00", nil }
func intXWeek(args []Value) (Value, error)     { return "周四", nil }
func intXWeekXinQi(args []Value) (Value, error) {
	return "星期四", nil
}

func intXConvertJSONValue(v interface{}) Value {
	switch x := v.(type) {
	case map[string]interface{}:
		d := DictType{}
		for k, val := range x {
			d[k] = intXConvertJSONValue(val)
		}
		return d
	case []interface{}:
		out := make([]Value, len(x))
		for idx, item := range x {
			out[idx] = intXConvertJSONValue(item)
		}
		return out
	default:
		return v
	}
}

func intXJSONFn(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("json 需要 1 个参数")
	}
	if s, ok := args[0].(string); ok {
		var data interface{}
		if err := json.Unmarshal([]byte(s), &data); err != nil {
			return nil, err
		}
		return intXConvertJSONValue(data), nil
	}
	b, err := json.Marshal(args[0])
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func intXJSONFindFn(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("jsonFind 需要 2 个参数")
	}
	s, ok1 := args[0].(string)
	path, ok2 := args[1].(string)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("jsonFind 参数必须是字符串")
	}
	var data interface{}
	if err := json.Unmarshal([]byte(s), &data); err != nil {
		return nil, err
	}
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		if seg == "" {
			continue
		}
		if strings.HasPrefix(seg, "[") {
			idx, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(seg, "["), "]"))
			if err != nil {
				return nil, err
			}
			list, ok := data.([]interface{})
			if !ok || idx < 0 || idx >= len(list) {
				return nil, fmt.Errorf("jsonFind 数组下标非法")
			}
			data = list[idx]
			continue
		}
		m, ok := data.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("jsonFind 路径不是对象")
		}
		data = m[seg]
	}
	return intXConvertJSONValue(data), nil
}

func intXJSONISFn(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("jsonIS 需要 1 个参数")
	}
	s, ok := args[0].(string)
	if !ok {
		return nil, fmt.Errorf("jsonIS 参数必须是字符串")
	}
	return json.Valid([]byte(s)), nil
}

func intXJSONSaveFn(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("jsonSave 需要 2 个参数")
	}
	return true, nil
}

// intXRegisterScriptFakes 注册 _examples 脚本执行所需的内置函数替身（全部离线）。
func intXRegisterScriptFakes(i *Interpreter) *intXScriptFakes {
	fs := &intXScriptFakes{}

	// 会被脚本调用的“退出/网络”函数必须替换掉，避免 os.Exit 或真实网络。
	i.global.SetFunc("exit", func(args []Value) (Value, error) { return nil, nil })
	i.global.SetFunc("http", func(args []Value) (Value, error) {
		if len(args) == 1 {
			if m, ok := args[0].(map[string]Value); ok {
				fs.httpCalls = append(fs.httpCalls, m)
			}
		}
		return "intX-http-ok", nil
	})
	i.global.SetFunc("jsonSave", func(args []Value) (Value, error) {
		fs.jsonSaveCalls = append(fs.jsonSaveCalls, args)
		return true, nil
	})

	// 字符串函数（部分为真实语义，其余用直通替身保证脚本可完整执行）。
	i.global.SetFunc("upper", intXUpper)
	i.global.SetFunc("lower", intXLower)
	i.global.SetFunc("repeat", intXRepeat)
	i.global.SetFunc("trim", intXTrim)
	i.global.SetFunc("split", intXSplit)
	i.global.SetFunc("replace", intXReplace)
	i.global.SetFunc("replaceN", intXReplaceN)
	i.global.SetFunc("Reg", intXReg)
	for _, name := range []string{
		"CleanWhitespace", "StrDeleteSpace", "UnicodeDec", "UnescapeUnicode",
		"Base64Encode", "Base64Decode", "UrlBase64Encode", "UrlBase64Decode",
		"MD5", "MD516", "GBKToUTF8", "UTF8ToGBK", "UTF8ToGB2312", "GB2312ToUTF8",
		"UTF8ToGB18030", "GB18030ToUTF8", "UTF8ToBIG5", "BIG5ToUTF8",
		"UTF8ToLatin1", "Latin1ToUTF8", "RegHtml", "RegHtmlText", "RegFn", "RegDel", "RegHas",
	} {
		i.global.SetFunc(name, intXPassThrough)
	}

	// 时间函数。
	i.global.SetFunc("now", intXTimeNow)
	i.global.SetFunc("Timestamp", intXTimeNow)
	i.global.SetFunc("TimestampMilli", intXTimeNowMilli)
	i.global.SetFunc("sleep", intXTimeSleep)
	i.global.SetFunc("date", intXTimeDate)
	i.global.SetFunc("TimestampToDate", intXTimeToDate)
	i.global.SetFunc("TimestampToDateAT", intXTimeToDateAT)
	i.global.SetFunc("BeginDayUnix", intXTimeBeginDay)
	i.global.SetFunc("EndDayUnix", intXTimeEndDay)
	i.global.SetFunc("MinuteAgo", intXAgo(60))
	i.global.SetFunc("HourAgo", intXAgo(3600))
	i.global.SetFunc("DayAgo", intXAgo(86400))
	i.global.SetFunc("DayDiffAtUnix", intXDayDiffAtUnix)
	i.global.SetFunc("DayDiff", intXDayDiff)
	i.global.SetFunc("NowToEnd", intXNowToEnd)
	i.global.SetFunc("IsToday", intXIsToday)
	i.global.SetFunc("Timestamp2Week", intXWeek)
	i.global.SetFunc("Timestamp2WeekXinQi", intXWeekXinQi)

	// JSON 函数。
	i.global.SetFunc("json", intXJSONFn)
	i.global.SetFunc("jsonFind", intXJSONFindFn)
	i.global.SetFunc("jsonIS", intXJSONISFn)

	return fs
}

func intXExampleSource(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "_examples", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取示例脚本失败 %s: %v", path, err)
	}
	return string(data)
}

func intXRunExample(t *testing.T, name string) (*Interpreter, *intXScriptFakes, Value) {
	t.Helper()
	intXIsolateScopeMap(t)
	src := intXExampleSource(t, name)
	prog, errs := intXParseRaw(src)
	if len(errs) != 0 {
		t.Fatalf("示例 %s 解析失败: %v", name, errs)
	}
	i := NewInterpreter()
	fs := intXRegisterScriptFakes(i)
	ret, err := i.Interpret(prog)
	if err != nil {
		t.Fatalf("示例 %s 执行返回 error（约定应为 nil）: %v", name, err)
	}
	return i, fs, ret
}

func TestIntXBehaviorExamples(t *testing.T) {
	t.Run("case_var", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_var.cbs")
		intXString(t, intXGlobal(t, i, "s1"), "HELLO WORD")
		l4 := intXList(t, intXGlobal(t, i, "l4"))
		if len(l4) != 6 {
			t.Fatalf("l4 长度应为 6，实际 %d", len(l4))
		}
		intXInt(t, l4[0], 1)
		intXInt(t, l4[3], 1)
		intXInt(t, l4[5], 6)
		d3 := intXDict(t, intXGlobal(t, i, "d3"))
		nested := intXDict(t, d3["nested"])
		intXInt(t, nested["inner"], 42)
		aList := intXList(t, intXGlobal(t, i, "a"))
		if len(aList) != 2 {
			t.Fatalf("a 长度应为 2，实际 %d", len(aList))
		}
		intXBool(t, intXGlobal(t, i, "b1"), true)
		intXBool(t, intXGlobal(t, i, "b2"), false)
		if len(i.errors) != 0 {
			t.Fatalf("case_var 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_for", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_for.cbs")
		intXInt(t, intXGlobal(t, i, "sum"), 10)
		list := intXList(t, intXGlobal(t, i, "list"))
		if len(list) != 4 {
			t.Fatalf("list 长度应为 4，实际 %d", len(list))
		}
		intXInt(t, intXGlobal(t, i, "i"), 4)
		if len(i.errors) != 0 {
			t.Fatalf("case_for 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_if", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_if.cbs")
		intXInt(t, intXGlobal(t, i, "a"), 10)
		if len(i.errors) != 0 {
			t.Fatalf("case_if 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_switch", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_switch.cbs")
		intXInt(t, intXGlobal(t, i, "x"), 2)
		if len(i.errors) != 0 {
			t.Fatalf("case_switch 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_inc_dec", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_inc_dec.cbs")
		intXInt(t, intXGlobal(t, i, "i"), 5)
		intXInt(t, intXGlobal(t, i, "j"), 6)
		intXInt(t, intXGlobal(t, i, "a"), 11)
		intXInt(t, intXGlobal(t, i, "b"), 15)
		intXInt(t, intXGlobal(t, i, "x"), 4)
		list := intXList(t, intXGlobal(t, i, "list"))
		intXInt(t, list[1], 3)
		dict := intXDict(t, intXGlobal(t, i, "dict"))
		intXInt(t, dict["a"], 0)
		if len(i.errors) != 0 {
			t.Fatalf("case_inc_dec 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_chain_call", func(t *testing.T) {
		i, _, ret := intXRunExample(t, "case_chain_call.cbs")
		intXNil(t, ret)
		if len(i.errors) != 0 {
			t.Fatalf("case_chain_call 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_str", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_str.cbs")
		a := intXList(t, intXGlobal(t, i, "a"))
		if len(a) != 2 {
			t.Fatalf("Reg 结果长度应为 2，实际 %d", len(a))
		}
		intXString(t, a[0], "<a>1</a>")
		intXString(t, a[1], "<a>4</a>")
		if len(i.errors) != 0 {
			t.Fatalf("case_str 不应有 error（缺失函数由替身补齐）: %v", i.errors)
		}
	})

	t.Run("case_builtin", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_builtin.cbs")
		intXInt(t, intXGlobal(t, i, "a"), 11)
		intXString(t, intXGlobal(t, i, "b"), "11")
		list := intXList(t, intXGlobal(t, i, "list"))
		if len(list) != 5 {
			t.Fatalf("list 长度应为 5，实际 %d", len(list))
		}
		d1 := intXDict(t, intXGlobal(t, i, "d1"))
		if len(d1) != 2 {
			t.Fatalf("d1 长度应为 2，实际 %d", len(d1))
		}
		if len(i.errors) != 0 {
			t.Fatalf("case_builtin 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_time", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_time.cbs")
		ts, ok := intXGlobal(t, i, "timestampVal").(int64)
		if !ok || ts <= 0 {
			t.Fatalf("timestampVal 应为正整数时间戳，实际 %T(%v)", intXGlobal(t, i, "timestampVal"), intXGlobal(t, i, "timestampVal"))
		}
		if len(i.errors) != 0 {
			t.Fatalf("case_time 不应有 error: %v", i.errors)
		}
	})

	t.Run("case_in", func(t *testing.T) {
		i, _, _ := intXRunExample(t, "case_in.cbs")
		data := intXDict(t, intXGlobal(t, i, "data"))
		if len(data) != 2 {
			t.Fatalf("data 长度应为 2，实际 %d", len(data))
		}
		matrix := intXList(t, intXGlobal(t, i, "matrix"))
		if len(matrix) != 3 {
			t.Fatalf("matrix 长度应为 3，实际 %d", len(matrix))
		}
		nested := intXDict(t, intXGlobal(t, i, "nested"))
		if len(nested) != 2 {
			t.Fatalf("nested 长度应为 2，实际 %d", len(nested))
		}
		list := intXList(t, intXGlobal(t, i, "list"))
		if len(list) != 3 {
			t.Fatalf("list 长度应为 3，实际 %d", len(list))
		}
		intXInt(t, intXGlobal(t, i, "i"), 3)
		key := intXGlobal(t, i, "key")
		if _, ok := data[key]; !ok {
			t.Fatalf("循环结束后的 key=%v 不在 data 中", key)
		}
		if !reflect.DeepEqual(intXGlobal(t, i, "value"), data[key]) {
			t.Fatalf("key/value 不同步: key=%v value=%v data[key]=%v", key, intXGlobal(t, i, "value"), data[key])
		}
		// 修复后 GetVar 沿父链递归，两层 for-in 中嵌套字典取值不再产生作用域错误。
		if len(i.errors) != 0 {
			t.Fatalf("修复后不应再有作用域缺陷 error，实际 %d: %v", len(i.errors), i.errors)
		}
	})

	// 修复后 case_json（反引号内双引号）可以正常解析。
	t.Run("case_json parses", func(t *testing.T) {
		prog, errs := intXParseRaw(intXExampleSource(t, "case_json.cbs"))
		if len(errs) != 0 {
			t.Fatalf("case_json 修复后应能解析，错误: %v", errs)
		}
		if len(prog.Statements) == 0 {
			t.Fatalf("case_json 解析后语句为空")
		}
	})

	t.Run("case_hyphen parses with backslash bug", func(t *testing.T) {
		src := intXExampleSource(t, "case_hyphen.cbs")
		prog, errs := intXParseRaw(src)
		if len(errs) == 0 {
			t.Fatalf("case_hyphen 当前应解析失败（换行续行符 \\ 被当成 ILLEGAL）")
		}
		i := NewInterpreter()
		fs := intXRegisterScriptFakes(i)
		ret, err := i.Interpret(prog)
		if err != nil {
			t.Fatalf("部分 AST 执行不应返回 error: %v", err)
		}
		intXNil(t, ret)
		if len(fs.httpCalls) != 1 {
			t.Fatalf("应解析出并执行 1 个 http 语句，实际 %d", len(fs.httpCalls))
		}
		if fs.httpCalls[0]["method"] != "post" {
			t.Fatalf("http method 错误: %v", fs.httpCalls[0])
		}
		if _, ok := fs.httpCalls[0]["url"]; !ok {
			t.Fatalf("http url 缺失: %v", fs.httpCalls[0])
		}
		if _, ok := i.global.variables["rse"]; ok {
			t.Fatalf("续行符导致 to=rse 丢失，rse 不应被定义")
		}
		t.Logf("case_hyphen 解析错误（缺陷证据）: %v", errs)
	})

	t.Run("case_err parse recover no panic", func(t *testing.T) {
		prog, errs := intXParseRaw(intXExampleSource(t, "case_err.cbs"))
		if len(errs) == 0 {
			t.Fatalf("case_err 应产生解析错误")
		}
		// 修复后 evaluateDict 对 nil 节点返回错误而非 panic。
		i := NewInterpreter()
		_, err := i.Interpret(prog)
		if err == nil {
			t.Fatalf("非法 AST 执行应返回 error")
		}
	})
}

// -------------------------------------------------------------------------
// exit() 内置函数仍然按设计退出进程（仅此一条显式退出路径）
// -------------------------------------------------------------------------

func TestIntXExitBuiltinStillExits(t *testing.T) {
	// exit() 是用户显式请求退出，保留 os.Exit(0) 语义；其它错误路径已改为返回 error，
	// 不再终止宿主进程（见 TestIntXErrorsAreExposed）。
	intXRunExitChild(t, "exit_builtin", "")
}
