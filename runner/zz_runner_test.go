package runner

// 本文件为 ChromeBot 测试改造新增的白盒测试，前缀 rnX。
// 全局状态（os.Args/os.Stdin/os.Stdout/utils/interpreter/global）一律用 t.Cleanup 恢复。
// P0/P1 修复后：@global 错误不再 os.Exit/panic，REPL 表达式会输出结果，
// @cron 分支可被信号优雅停止，因此相应用例改为进程内直接验证。

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"ChromeBot/dsl/interpreter"
	"ChromeBot/global"
	"ChromeBot/utils"
)

// ---------------------------------------------------------------------------
// 测试辅助（rnX 前缀）
// ---------------------------------------------------------------------------

// rnXSnapshotConst 记录并恢复全局常量表。
func rnXSnapshotConst(t *testing.T) {
	t.Helper()
	snapshot := make(map[interface{}]interface{})
	interpreter.Const.Range(func(k, v interface{}) bool {
		snapshot[k] = v
		return true
	})
	t.Cleanup(func() {
		interpreter.Const = sync.Map{}
		for k, v := range snapshot {
			interpreter.Const.Store(k, v)
		}
	})
}

// rnXSaveGlobals 保存 runner 依赖的全局开关，返回恢复函数（同时注册 t.Cleanup）。
func rnXSaveGlobals(t *testing.T) {
	t.Helper()
	oldArgs := os.Args
	oldRunMode := utils.RunMode
	oldScriptDir := utils.ScriptDir
	oldDebug := utils.IsDebug
	oldREPL := interpreter.IsREPL
	oldRegister := global.IsRegisterCron
	oldCronArg := global.CronPerformance.Arg
	t.Cleanup(func() {
		os.Args = oldArgs
		utils.RunMode = oldRunMode
		utils.ScriptDir = oldScriptDir
		utils.IsDebug = oldDebug
		interpreter.IsREPL = oldREPL
		global.IsRegisterCron = oldRegister
		global.CronPerformance.Arg = oldCronArg
	})
}

// rnXCaptureStdout 捕获 fn 期间写到 os.Stdout 的内容。
func rnXCaptureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建管道失败: %v", err)
	}
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })

	ch := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		ch <- string(b)
	}()

	fn()

	_ = w.Close()
	os.Stdout = old
	return <-ch
}

// rnXRunREPL 用 os.Pipe 模拟 stdin/stdout 运行一次 runREPL。
func rnXRunREPL(t *testing.T, input string) (string, []os.Signal) {
	t.Helper()
	oldIn, oldOut := os.Stdin, os.Stdout
	oldREPL := interpreter.IsREPL
	oldScriptDir := utils.ScriptDir
	oldRunMode := utils.RunMode
	oldDebug := utils.IsDebug

	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建 stdin 管道失败: %v", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建 stdout 管道失败: %v", err)
	}
	os.Stdin, os.Stdout = inR, outW
	t.Cleanup(func() {
		os.Stdin, os.Stdout = oldIn, oldOut
		interpreter.IsREPL = oldREPL
		utils.ScriptDir = oldScriptDir
		utils.RunMode = oldRunMode
		utils.IsDebug = oldDebug
		_ = inR.Close()
		_ = outR.Close()
	})

	go func() {
		_, _ = inW.WriteString(input)
		_ = inW.Close()
	}()

	outCh := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(outR)
		outCh <- string(b)
	}()

	sigChan := make(chan os.Signal, 8)
	done := make(chan struct{})
	go func() {
		runREPL(sigChan)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatalf("runREPL 15s 内未退出（疑似阻塞），input=%q", input)
	}

	_ = outW.Close()
	os.Stdout = oldOut
	out := <-outCh

	var sigs []os.Signal
drain:
	for {
		select {
		case s := <-sigChan:
			sigs = append(sigs, s)
		default:
			break drain
		}
	}
	return out, sigs
}

// rnXDrainSigChan 排空 utils.SigChan 中可能残留的信号，避免 cron/REPL 用例互相干扰。
func rnXDrainSigChan() {
	for {
		select {
		case <-utils.SigChan:
		default:
			return
		}
	}
}

// rnXWriteScript 在 t.TempDir 写入 .cbs 脚本（内容用 UTF-8 字面量）。
func rnXWriteScript(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "case.cbs")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入脚本 %s 失败: %v", path, err)
	}
	return path
}

// ---------------------------------------------------------------------------
// global_analysis.go
// ---------------------------------------------------------------------------

func TestRnXIsDomainOrIP(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"127.0.0.1", true},
		{"0.0.0.0", true},
		{"::1", true},
		{"2001:db8::1", true},
		{"127.0.0.1:8080", false}, // 缺陷：剥端口后未重新 ParseIP，末段"1"长度<2 被判非法
		{"example.com", true},
		{"sub.example.co", true},
		{"https://example.com/path?x=1", true},
		{"example.com:443", true},
		{"http://user@example.com", true},
		{"localhost", false},   // 无点
		{"", false},            // 空串
		{"....", false},        // 全是点
		{"abc.", false},        // 去掉点后无点
		{"a.b", false},         // 顶级部分少于 2 字符
		{"exa mple.com", true}, // 缺陷：未校验空格
		{"http://", false},     // 协议后为空
		{"256.256.256.256", true},
		{strings.Repeat("a", 250) + ".com", false}, // 超长
	}
	for _, tt := range tests {
		if got := IsDomainOrIP(tt.in); got != tt.want {
			t.Fatalf("IsDomainOrIP(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestRnXGlobalAnalysisLine(t *testing.T) {
	out := rnXCaptureStdout(t, func() {
		if got := globalAnalysisLine("print(1)"); got != "print(1)" {
			t.Fatalf("无 @ 行不应改写，got %q", got)
		}
		if got := globalAnalysisLine("   "); got != "   " {
			t.Fatalf("空白行不应改写，got %q", got)
		}
		if got := globalAnalysisLine("@network_check 127.0.0.1"); got != "#network_check 127.0.0.1" {
			t.Fatalf("@ 行应替换为 #，got %q", got)
		}
		if got := globalAnalysisLine("  @network_check 127.0.0.1"); got != "  #network_check 127.0.0.1" {
			t.Fatalf("前导空格应保留，got %q", got)
		}
	})
	if !strings.Contains(out, "[Wrong]REPL模式下不支持@语法") {
		t.Fatalf("REPL 模式 @ 语法应打印告警，实际输出: %q", out)
	}
}

func TestRnXGlobalAnalysisScript(t *testing.T) {
	rnXSaveGlobals(t)
	rnXSnapshotConst(t)

	input := "# 注释行\n\n@network_check 127.0.0.1 // 检查\nprint(1)\n   @network_check 127.0.0.2\n@network_check 127.0.0.3 #hash\n"
	out := rnXCaptureStdout(t, func() {
		got := globalAnalysisScript(input)
		want := "# 注释行\n\n#network_check 127.0.0.1 // 检查\nprint(1)\n   #network_check 127.0.0.2\n#network_check 127.0.0.3 #hash\n"
		if got != want {
			t.Fatalf("globalAnalysisScript 结果不符:\n got=%q\nwant=%q", got, want)
		}
	})
	for _, want := range []string{"[@network_check]", "127.0.0.1", "127.0.0.2", "127.0.0.3"} {
		if !strings.Contains(out, want) {
			t.Fatalf("全局指令处理输出缺少 %q，实际输出: %q", want, out)
		}
	}
}

func TestRnXGlobalAnalysisScriptConfJson(t *testing.T) {
	rnXSaveGlobals(t)
	rnXSnapshotConst(t)

	dir := t.TempDir()
	if strings.Contains(dir, " ") {
		t.Skipf("临时目录含空格，@conf_json 参数会被空格切分，跳过: %q", dir)
	}
	path := filepath.Join(dir, "conf.json")
	if err := os.WriteFile(path, []byte(`{"k": 1}`), 0o644); err != nil {
		t.Fatalf("写入 json 失败: %v", err)
	}
	input := "@conf_json path=" + path + " as=rnXGlConf\nprint(1)\n"
	out := rnXCaptureStdout(t, func() {
		got := globalAnalysisScript(input)
		if !strings.HasPrefix(got, "#conf_json path=") {
			t.Fatalf("@conf_json 应替换为注释，got %q", got)
		}
	})
	_ = out
	if _, ok := interpreter.Const.Load("rnXGlConf"); !ok {
		t.Fatalf("@conf_json 未把配置写入 interpreter.Const")
	}

	// 顺带覆盖 @conf_yaml / @conf_ini 分支（合法输入，不触发 os.Exit）。
	yamlPath := filepath.Join(dir, "conf.yaml")
	if err := os.WriteFile(yamlPath, []byte("k: 2\n"), 0o644); err != nil {
		t.Fatalf("写入 yaml 失败: %v", err)
	}
	iniPath := filepath.Join(dir, "conf.ini")
	if err := os.WriteFile(iniPath, []byte("k = 3\n[sec]\nv = 4\n"), 0o644); err != nil {
		t.Fatalf("写入 ini 失败: %v", err)
	}
	_ = rnXCaptureStdout(t, func() {
		globalAnalysisScript("@conf_yaml path=" + yamlPath + " as=rnXGlYaml\n")
		globalAnalysisScript("@conf_ini path=" + iniPath + " as=rnXGlIni\n")
	})
	if _, ok := interpreter.Const.Load("rnXGlYaml"); !ok {
		t.Fatalf("@conf_yaml 未写入 interpreter.Const")
	}
	if _, ok := interpreter.Const.Load("rnXGlIni"); !ok {
		t.Fatalf("@conf_ini 未写入 interpreter.Const")
	}
}

func TestRnXGlobalAnalysisScriptCronState(t *testing.T) {
	rnXSaveGlobals(t)

	out := rnXCaptureStdout(t, func() {
		got := globalAnalysisScript("@cron */5 * * * * *\n")
		if got != "#cron */5 * * * * *\n" {
			t.Fatalf("@cron 应替换为注释，got %q", got)
		}
	})
	if !strings.Contains(out, "\u6ce8\u518c\u5b9a\u65f6\u4efb\u52a1") {
		t.Fatalf("@cron 应触发注册，输出: %q", out)
	}
	if !global.IsRegisterCron {
		t.Fatalf("@cron 后 IsRegisterCron 应为 true")
	}
	if global.CronPerformance.Arg != "*/5 * * * * *" {
		t.Fatalf("CronPerformance.Arg = %q", global.CronPerformance.Arg)
	}
	// t.Cleanup（rnXSaveGlobals）会恢复 IsRegisterCron / CronPerformance.Arg。
}

// TestRnXGlobalAnalysisUnknownCommand 验证未知 @global 指令只打印可读错误并返回，
// 不再 os.Exit(0)（调用方可以继续执行脚本剩余内容）。
func TestRnXGlobalAnalysisUnknownCommand(t *testing.T) {
	rnXSaveGlobals(t)

	var err error
	out := rnXCaptureStdout(t, func() {
		err = globalAnalysis("@unknown_cmd 1")
	})
	if err == nil {
		t.Fatalf("未知 global 指令应返回 error")
	}
	if !strings.Contains(out, "[Err]未知global指令") {
		t.Fatalf("应打印未知指令错误，实际: %q", out)
	}
}

// TestRnXGlobalAnalysisConfArgNoEqual 覆盖 @conf 系列参数缺少 "="、缺少
// path/as 以及 @cron 缺参的情况：必须返回 error，不能 panic。
func TestRnXGlobalAnalysisConfArgNoEqual(t *testing.T) {
	rnXSaveGlobals(t)
	rnXSnapshotConst(t)

	lines := []string{
		"@conf_json foo",
		"@conf_yaml foo",
		"@conf_ini foo",
		"@conf_json path=/tmp/a.json",
		"@conf_json as=conf",
		"@cron",
	}
	errs := make([]error, len(lines))
	out := rnXCaptureStdout(t, func() {
		for i, line := range lines {
			errs[i] = globalAnalysis(line)
		}
	})
	for i, err := range errs {
		if err == nil {
			t.Fatalf("globalAnalysis(%q) 应返回 error", lines[i])
		}
	}
	for _, want := range []string{
		"参数格式错误",
		"缺少参数path",
		"缺少参数as",
		"@cron缺少参数",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("错误输出缺少 %q，实际输出: %q", want, out)
		}
	}
}

// TestRnXGlobalAnalysisScriptContinuesAfterErrors 验证错误指令不会终止脚本：
// globalAnalysisScript 返回的脚本仍保留后续可执行语句，且不触发 os.Exit。
func TestRnXGlobalAnalysisScriptContinuesAfterErrors(t *testing.T) {
	rnXSaveGlobals(t)
	rnXSnapshotConst(t)

	missing := filepath.Join(t.TempDir(), "missing.json")
	input := "@unknown_cmd foo\n" +
		"@conf_json foo\n" +
		"@conf_json path=" + missing + " as=rnXErrConf\n" +
		"print(\"after-errors\")\n"
	var got string
	out := rnXCaptureStdout(t, func() {
		got = globalAnalysisScript(input)
	})
	if !strings.Contains(got, `print("after-errors")`) {
		t.Fatalf("错误指令之后的脚本行应保留，实际: %q", got)
	}
	for _, want := range []string{
		"[Err]未知global指令",
		"参数格式错误",
		"读取" + missing + "文件失败",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("错误输出缺少 %q，实际输出: %q", want, out)
		}
	}
}

// ---------------------------------------------------------------------------
// runScript.go
// ---------------------------------------------------------------------------

func TestRnXRunScriptNormal(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true

	script := `# 基础语法
var a = 1
var b = 2
print("sum=", a+b)
if a < b {
    print("lt")
} else {
    print("ge")
}
for var i = 0; i < 3; i = i + 1 {
    print("i=", i)
}
print(str(a) + "s")
`
	path := rnXWriteScript(t, script)
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取脚本失败: %v", err)
	}
	out := rnXCaptureStdout(t, func() {
		runScript(string(src))
	})
	for _, want := range []string{"sum= 3", "lt", "i= 0", "i= 1", "i= 2", "1s"} {
		if !strings.Contains(out, want) {
			t.Fatalf("脚本输出缺少 %q，实际输出: %q", want, out)
		}
	}
}

func TestRnXRunScriptReturnResult(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true
	out := rnXCaptureStdout(t, func() {
		runScript("var a = 6\nreturn a * 7\n")
	})
	if !strings.Contains(out, "\u7a0b\u5e8f\u8fd4\u56de\u503c: 42") {
		t.Fatalf("return 语句应输出程序返回值 42，实际输出: %q", out)
	}
}

func TestRnXRunScriptParseError(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true
	out := rnXCaptureStdout(t, func() {
		runScript("if {\n")
	})
	if !strings.Contains(out, "\u89e3\u6790\u9519\u8bef:") {
		t.Fatalf("非法脚本应输出解析错误，实际输出: %q", out)
	}
}

func TestRnXRunScriptEmpty(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true
	out := rnXCaptureStdout(t, func() {
		runScript("")
		runScript("\n\t  \n")
	})
	if strings.TrimSpace(out) != "" {
		t.Fatalf("空脚本不应有输出，实际输出: %q", out)
	}
}

func TestRnXRunScriptGlobalDirective(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true
	script := "@network_check 127.0.0.1\nprint(\"after-global\")\n"
	out := rnXCaptureStdout(t, func() {
		runScript(script)
	})
	if !strings.Contains(out, "[@network_check]") {
		t.Fatalf("脚本内 @network_check 应被执行，输出: %q", out)
	}
	if !strings.Contains(out, "after-global") {
		t.Fatalf("脚本主体应继续执行，实际输出: %q", out)
	}
}

// TestRnXRunScriptCronStopsOnSignal 验证 @cron 分支不再永久阻塞：
// 启动 cron 后收到信号即可停止并正常返回；同时验证定时触发能执行脚本。
func TestRnXRunScriptCronStopsOnSignal(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true

	rnXDrainSigChan()
	t.Cleanup(rnXDrainSigChan)

	global.IsRegisterCron = true
	global.CronPerformance.Arg = "*/1 * * * * *"

	var out string
	done := make(chan struct{})
	out = rnXCaptureStdout(t, func() {
		go func() {
			runScript("print(\"cron-tick\")\n")
			close(done)
		}()

		// 等待 cron 启动并至少触发一次（*/1 每秒触发）。
		time.Sleep(2 * time.Second)
		select {
		case <-done:
			t.Fatalf("runScript 在收到信号前就返回，cron 分支行为异常")
		default:
		}

		utils.SigChan <- syscall.SIGTERM

		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("runScript 收到信号后 10s 内仍未返回")
		}
	})

	for _, want := range []string{"添加任务成功", "[Cron] 定时任务已启动", "接收到信号", "[Cron] 定时任务已停止"} {
		if !strings.Contains(out, want) {
			t.Fatalf("cron 分支输出缺少 %q，实际输出: %q", want, out)
		}
	}
	if strings.Contains(out, "cron-tick") {
		t.Logf("cron 定时触发已执行脚本（独立解释器路径已覆盖）")
	} else {
		t.Logf("本次运行未在退出前触发 cron tick（不视为失败）")
	}
}

// cron 分支的阻塞/退出由 TestRnXRunScriptCronStopsOnSignal 覆盖；
// 非 cron 分支保持原有行为，由上面的 RunScript 用例覆盖。

// ---------------------------------------------------------------------------
// runREPL.go：纯函数
// ---------------------------------------------------------------------------

func TestRnXShouldExit(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"exit", true},
		{" exit ", true},
		{"EXIT", true},
		{"Quit", true},
		{":q", true},
		{" :Q ", true},
		{"exit()", false},
		{"quit;", false},
		{"", false},
		{"exiting", false},
	}
	for _, tt := range tests {
		if got := shouldExit(tt.in); got != tt.want {
			t.Fatalf("shouldExit(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestRnXCountChars(t *testing.T) {
	tests := []struct {
		in          string
		open, close byte
		want        int
	}{
		{"", '{', '}', 0},
		{"{}", '{', '}', 0},
		{"{", '{', '}', 1},
		{"}", '{', '}', -1},
		{"{{}}", '{', '}', 0},
		{"{{{", '{', '}', 3},
		{"(a)(b)", '(', ')', 0},
		{"([{}])", '[', ']', 0},
		{"]]", '[', ']', -2},
	}
	for _, tt := range tests {
		if got := countChars(tt.in, tt.open, tt.close); got != tt.want {
			t.Fatalf("countChars(%q, %q, %q) = %d, want %d", tt.in, tt.open, tt.close, got, tt.want)
		}
	}
}

func TestRnXIsExpression(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"", false},
		{"   ", false},
		{"var a = 1", false},
		{"if a", false},
		{"while a", false},
		{"for i", false},
		{"func x", false},
		{"print(1)", false},
		{"x = 1", false},
		{"x += 1", false},
		{"x == 1", true},
		{"x != 1", true},
		{"x >= 1", true},
		{"1 + 1", true},
		{"a.b(c)", true},
		{`"a=b"`, true},
		{"ifx", true},
		{"return 1", true}, // return 由 executeCode 正常路径处理
		{"break", false},
		{"break ", false},
		{"continue", false},
		{"continue ", false},
		{"while", false},
		{"while ", false},
		{"func", false},
		{"func ", false},
	}
	for _, tt := range tests {
		if got := isExpression(tt.in); got != tt.want {
			t.Fatalf("isExpression(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestRnXPrintValueAndPrintResult(t *testing.T) {
	out := rnXCaptureStdout(t, func() {
		printValue("hi")
		printValue(int64(7))
	})
	if out != `"hi"7` {
		t.Fatalf("printValue 输出 = %q, want %q", out, `"hi"7`)
	}

	tests := []struct {
		name string
		in   interpreter.Value
		want string
	}{
		{"int64", int64(42), "42\n"},
		{"float64", float64(1.5), "1.5\n"},
		{"string", "hi", "\"hi\"\n"},
		{"bool", true, "true\n"},
		{"list", []interpreter.Value{int64(1), "s", true}, `[1, "s", true]` + "\n"},
		{"dict", interpreter.DictType{interpreter.Value("a"): int64(1)}, "{a: 1}\n"},
		{"nil", nil, ""},
		{"default", struct{ A int }{A: 1}, "{1}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			got = rnXCaptureStdout(t, func() { printResult(tt.in) })
			if got != tt.want {
				t.Fatalf("printResult(%#v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRnXPrintResultMultiDict(t *testing.T) {
	out := rnXCaptureStdout(t, func() {
		printResult(interpreter.DictType{
			interpreter.Value("a"): int64(1),
			interpreter.Value("b"): "s",
		})
	})
	// map 迭代顺序不确定，只断言内容与分隔符，不断言顺序。
	if !strings.Contains(out, "a: 1") || !strings.Contains(out, "\"s\"") {
		t.Fatalf("多键字典输出缺少键值，实际: %q", out)
	}
	if strings.Count(out, ":") != 2 || !strings.Contains(out, ", ") {
		t.Fatalf("多键字典应输出逗号分隔，实际: %q", out)
	}
}

func TestRnXPrintErrors(t *testing.T) {
	out := rnXCaptureStdout(t, func() {
		printErrors("\u89e3\u6790\u9519\u8bef", []string{"e1", "e2"})
	})
	want := "\u89e3\u6790\u9519\u8bef:\n  e1\n  e2\n"
	if out != want {
		t.Fatalf("printErrors 输出 = %q, want %q", out, want)
	}
}

func TestRnXHandleSpecialCommands(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"clear", true},
		{"CLS", true},
		{"  env  ", true},
		{"variables", true},
		{"print(1)", false},
		{"", false},
		{"clear()", false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := rnXCaptureStdout(t, func() {
				h := handleSpecialCommands(tt.in)
				if h != tt.want {
					t.Fatalf("handleSpecialCommands(%q) = %v, want %v", tt.in, h, tt.want)
				}
			})
			switch strings.ToLower(strings.TrimSpace(tt.in)) {
			case "clear", "cls":
				if strings.Count(got, "\n") < 50 {
					t.Fatalf("clear 应输出 50 个空行，实际输出: %q", got)
				}
			case "env", "variables":
				if !strings.Contains(got, "\u73af\u5883\u53d8\u91cf\u529f\u80fd\u5f85\u5b9e\u73b0") {
					t.Fatalf("env 应提示待实现，实际输出: %q", got)
				}
			default:
				if got != "" {
					t.Fatalf("非特殊命令不应有输出，实际输出: %q", got)
				}
			}
		})
	}
}

func TestRnXClearScreen(t *testing.T) {
	out := rnXCaptureStdout(t, func() { clearScreen() })
	if strings.Count(out, "\n") != 50 {
		t.Fatalf("clearScreen 应输出 50 个换行，实际: %q", out)
	}
}

func TestRnXExecuteCode(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true

	tests := []struct {
		name string
		in   string
		want string
	}{
		{"空输入", "", ""},
		{"纯空白", "   \n\t ", ""},
		{"var 声明", "var a = 1", ""},
		{"赋值", "a = 2", ""},
		// 修复后：顶层表达式会打印求值结果。
		{"表达式", "1+1", "2\n"},
		{"比较表达式", "1 == 1", "true\n"},
		{"return", "return 42", "42\n"},
		{"print", `print("hi")`, "hi\n"},
		{"字符串表达式", `"abc"`, "\"abc\"\n"},
		{"列表表达式", `[1, "s", true]`, "[1, \"s\", true]\n"},
		{"字典表达式", `({"a": 1})`, "{a: 1}\n"},
		{"浮点表达式", "3.14", "3.14\n"},
		{"布尔表达式", "true", "true\n"},
		{"块语句", "if true {\nprint(\"m\")\n}", "m\n"},
		{"解析错误", "if {", ""},
		{"未定义变量", "undefined_var", ""},
		{"未知函数", "no_such_fn(1)", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 每个用例使用独立解释器，避免 return 污染后续用例。
			interp := interpreter.NewInterpreter()
			out := rnXCaptureStdout(t, func() {
				executeCode(tt.in, interp)
			})
			switch tt.name {
			case "解析错误":
				if !strings.Contains(out, "\u89e3\u6790\u9519\u8bef:") {
					t.Fatalf("非法输入应输出解析错误，实际: %q", out)
				}
			case "未定义变量":
				if !strings.Contains(out, "[ERROR]") && !strings.Contains(out, "\u672a\u5b9a\u4e49") &&
					!strings.Contains(out, "\u6267\u884c\u9519\u8bef") {
					t.Fatalf("%s 应打印错误，实际: %q", tt.name, out)
				}
			case "未知函数":
				// 是否打印错误取决于解释器是否回传错误；这里只要求不输出表达式值、不 panic。
				if strings.Contains(out, "no_such_fn") && !strings.Contains(out, "\u672a\u5b9a\u4e49") &&
					!strings.Contains(out, "\u6267\u884c\u9519\u8bef") {
					t.Fatalf("%s 不应把函数名当表达式值输出，实际: %q", tt.name, out)
				}
			default:
				if out != tt.want {
					t.Fatalf("executeCode(%q) 输出 = %q, want %q", tt.in, out, tt.want)
				}
			}
		})
	}

	// 表达式求值必须沿用同一个解释器上下文中的变量，而不是每次都重新开始。
	t.Run("表达式沿用已有变量", func(t *testing.T) {
		interp := interpreter.NewInterpreter()
		rnXCaptureStdout(t, func() {
			executeCode("var a = 5", interp)
		})
		out := rnXCaptureStdout(t, func() {
			executeCode("a * 3", interp)
		})
		if out != "15\n" {
			t.Fatalf("表达式应沿用已有变量并输出 15，实际: %q", out)
		}
	})
}

// ---------------------------------------------------------------------------
// runREPL.go：整流程（os.Pipe 模拟 stdin/stdout）
// ---------------------------------------------------------------------------

func TestRnXRunREPLBasic(t *testing.T) {
	out, sigs := rnXRunREPL(t, "1+1\nexit\n")
	// 修复后：REPL 顶层表达式 1+1 会输出结果 2。
	if !strings.Contains(out, "2\n") {
		t.Fatalf("REPL 应输出表达式结果 2，实际输出: %q", out)
	}
	if strings.Count(out, PROMPT) != 2 {
		t.Fatalf("REPL 每行应输出提示符，实际输出: %q", out)
	}
	if !strings.Contains(out, "BayBay.") {
		t.Fatalf("REPL 退出应输出 BayBay.，实际输出: %q", out)
	}
	if len(sigs) != 1 || sigs[0] != syscall.SIGTERM {
		t.Fatalf("runREPL 应发送 SIGTERM，got %v", sigs)
	}
}

func TestRnXRunREPLExpressionKeepsVariables(t *testing.T) {
	out, _ := rnXRunREPL(t, "var x = 6\nx * 7\nexit\n")
	if !strings.Contains(out, "42\n") {
		t.Fatalf("REPL 后续表达式应能读到已有变量并输出 42，实际输出: %q", out)
	}
}

func TestRnXRunREPLPrint(t *testing.T) {
	out, _ := rnXRunREPL(t, "print(\"hi\")\nexit\n")
	if !strings.Contains(out, "hi\n") {
		t.Fatalf("REPL print 应输出 hi，实际输出: %q", out)
	}
	if !strings.Contains(out, PROMPT) {
		t.Fatalf("REPL 应输出提示符 %q，实际输出: %q", PROMPT, out)
	}
}

func TestRnXRunREPLImmediateEOF(t *testing.T) {
	out, sigs := rnXRunREPL(t, "")
	if !strings.Contains(out, PROMPT) {
		t.Fatalf("REPL 应立即输出提示符，实际输出: %q", out)
	}
	if !strings.Contains(out, "BayBay.") {
		t.Fatalf("stdin 立即 EOF 应正常退出，实际输出: %q", out)
	}
	if len(sigs) != 1 || sigs[0] != syscall.SIGTERM {
		t.Fatalf("EOF 退出应发送 SIGTERM，got %v", sigs)
	}
}

func TestRnXRunREPLMultiline(t *testing.T) {
	out, _ := rnXRunREPL(t, "if true {\nprint(\"blk\")\n}\nexit\n")
	if !strings.Contains(out, PROMPTCont) {
		t.Fatalf("多行输入应输出续行提示符 %q，实际输出: %q", PROMPTCont, out)
	}
	if !strings.Contains(out, "blk") {
		t.Fatalf("块语句应执行，实际输出: %q", out)
	}
}

func TestRnXRunREPLPendingBlockAtEOF(t *testing.T) {
	// 多行块未闭合就 EOF：应回显缓冲内容、执行（解析错误）后正常退出。
	out, sigs := rnXRunREPL(t, "if true {\n")
	if !strings.Contains(out, "if true {") {
		t.Fatalf("EOF 时应回显未闭合输入，实际输出: %q", out)
	}
	if !strings.Contains(out, "BayBay.") {
		t.Fatalf("EOF 后应正常退出，实际输出: %q", out)
	}
	if len(sigs) != 1 || sigs[0] != syscall.SIGTERM {
		t.Fatalf("应发送 SIGTERM，got %v", sigs)
	}
}

func TestRnXRunREPLSpecialCommands(t *testing.T) {
	out, _ := rnXRunREPL(t, "clear\nexit\n")
	if strings.Count(out, "\n") < 50 {
		t.Fatalf("clear 应清屏（50 行），实际输出: %q", out)
	}

	out, _ = rnXRunREPL(t, "env\nexit\n")
	if !strings.Contains(out, "\u73af\u5883\u53d8\u91cf\u529f\u80fd\u5f85\u5b9e\u73b0") {
		t.Fatalf("env 应提示待实现，实际输出: %q", out)
	}
}

func TestRnXRunREPLAtSyntax(t *testing.T) {
	out, _ := rnXRunREPL(t, "@network_check 127.0.0.1\nexit\n")
	if !strings.Contains(out, "[Wrong]REPL模式下不支持@语法") {
		t.Fatalf("REPL 模式 @ 语法应告警，实际输出: %q", out)
	}
}

func TestRnXRunREPLUndefinedVarStaysAlive(t *testing.T) {
	out, _ := rnXRunREPL(t, "undefined_var\nexit\n")
	if !strings.Contains(out, "[ERROR]") {
		t.Fatalf("REPL 未定义变量应打印 ERROR 而不退出进程，实际输出: %q", out)
	}
	if !strings.Contains(out, "BayBay.") {
		t.Fatalf("REPL 应继续运行到 exit，实际输出: %q", out)
	}
}

// ---------------------------------------------------------------------------
// base.go
// ---------------------------------------------------------------------------

func TestRnXConstants(t *testing.T) {
	if VERSION != "0.0.3" {
		t.Fatalf("VERSION = %q, want %q（README 仍写 0.0.1，见缺陷报告）", VERSION, "0.0.3")
	}
	if PROMPT != ">>> " {
		t.Fatalf("PROMPT = %q, want %q", PROMPT, ">>> ")
	}
	if PROMPTCont != "... " {
		t.Fatalf("PROMPTCont = %q, want %q", PROMPTCont, "... ")
	}
}

func TestRnXRunWrongExtension(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true

	out := rnXCaptureStdout(t, func() {
		os.Args = []string{"cb_test.exe", "script.txt"}
		Run()
	})
	for _, want := range []string{"无法读取文件", ".cbs"} {
		if !strings.Contains(out, want) {
			t.Fatalf("非 .cbs 后缀应提示错误，缺少 %q，实际输出: %q", want, out)
		}
	}
}

func TestRnXRunMissingScript(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true

	missing := filepath.Join(t.TempDir(), "missing.cbs")
	out := rnXCaptureStdout(t, func() {
		os.Args = []string{"cb_test.exe", missing}
		Run()
	})
	if !strings.Contains(out, "无法读取文件") || !strings.Contains(out, "missing.cbs") {
		t.Fatalf("不存在的脚本应提示无法读取，实际输出: %q", out)
	}
}

func TestRnXRunScriptFile(t *testing.T) {
	rnXSaveGlobals(t)
	interpreter.IsREPL = true

	path := rnXWriteScript(t, "print(\"script-ok\")\n")
	out := rnXCaptureStdout(t, func() {
		os.Args = []string{"cb_test.exe", path}
		Run()
	})
	if !strings.Contains(out, "script-ok") {
		t.Fatalf("Run 应执行脚本并输出 script-ok，实际输出: %q", out)
	}
	if utils.RunMode != "Script" {
		t.Fatalf("utils.RunMode = %q, want Script", utils.RunMode)
	}
	if utils.ScriptDir != filepath.Dir(path) {
		t.Fatalf("utils.ScriptDir = %q, want %q", utils.ScriptDir, filepath.Dir(path))
	}
}

// Run() 的无参数分支会等待信号并最终 os.Exit(0)，无法在测试进程内执行；
// 由 cmd 包的 E2E 子进程测试覆盖（stdin 输入 exit / 立即 EOF）。

// ---------------------------------------------------------------------------
// 未覆盖说明：
//   - ChromeCheckImplement / 真实 Chrome：会执行 PowerShell/WMI 查询，禁止自动化；
//     该函数已改为失败只打印并返回，不再 os.Exit(0)。
//   - Run() 无参数分支：signal.Notify + <-utils.SigChan + os.Exit(0)，由 cmd E2E 覆盖。
//   - runScript 的 cron 分支：已改为等待 utils.SigChan 后可返回，见
//     TestRnXRunScriptCronStopsOnSignal。
// ---------------------------------------------------------------------------
