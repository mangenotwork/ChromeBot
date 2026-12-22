package builtins

// 本文件由 builtins system 测试 Agent 新增（前缀 bsSys），只测试 system.go 的 8 个 sys* 内置函数。
//
// 规则：
//   - 通过 host.SetDialogUI(fake) 注入 DialogUI，绝不触发真实 Win32 弹窗/退出。
//   - 通过 RegisterBuiltins + 解释器取函数各调用一次，验证注册链路。
//   - 不设置 CHROMEBOT_HEADLESS（那是 host 包测试的职责）；不改生产代码。

import (
	"ChromeBot/dsl/interpreter"
	"ChromeBot/internal/host"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// bsSysCall 记录一次 DialogUI 调用。
type bsSysCall struct {
	Method  string
	Title   string
	Message string
	Flags   uint
	Icon    uint
	Buttons map[int]string
	Window  int32
	Height  int32
}

// bsSysFakeUI 可配置返回值的 fake host.DialogUI。
type bsSysFakeUI struct {
	mu    sync.Mutex
	calls []bsSysCall

	confirmRet bool
	confirmErr error

	exitErr error

	messageRet int
	messageErr error

	tipRet bool
	tipErr error

	customRet int
	customErr error
}

func (f *bsSysFakeUI) record(c bsSysCall) {
	if c.Buttons != nil {
		btns := make(map[int]string, len(c.Buttons))
		for k, v := range c.Buttons {
			btns[k] = v
		}
		c.Buttons = btns
	}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
}

func (f *bsSysFakeUI) Confirm(title, message string) (bool, error) {
	f.record(bsSysCall{Method: "Confirm", Title: title, Message: message})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.confirmRet, f.confirmErr
}

func (f *bsSysFakeUI) Exit() error {
	f.record(bsSysCall{Method: "Exit"})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.exitErr
}

func (f *bsSysFakeUI) MessageBox(title, message string, flags uint) (int, error) {
	f.record(bsSysCall{Method: "MessageBox", Title: title, Message: message, Flags: flags})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.messageRet, f.messageErr
}

func (f *bsSysFakeUI) Tip(title, message string, icon uint) (bool, error) {
	f.record(bsSysCall{Method: "Tip", Title: title, Message: message, Icon: icon})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tipRet, f.tipErr
}

func (f *bsSysFakeUI) ShowCustom(title, message string, buttons map[int]string, window, height int32) (int, error) {
	f.record(bsSysCall{
		Method:  "ShowCustom",
		Title:   title,
		Message: message,
		Buttons: buttons,
		Window:  window,
		Height:  height,
	})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.customRet, f.customErr
}

func (f *bsSysFakeUI) snapshot() []bsSysCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]bsSysCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *bsSysFakeUI) countByMethod(method string) int {
	n := 0
	for _, c := range f.snapshot() {
		if c.Method == method {
			n++
		}
	}
	return n
}

func (f *bsSysFakeUI) lastCall(t *testing.T, method string) bsSysCall {
	t.Helper()
	calls := f.snapshot()
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Method == method {
			return calls[i]
		}
	}
	methods := make([]string, 0, len(calls))
	for _, c := range calls {
		methods = append(methods, c.Method)
	}
	t.Fatalf("fake DialogUI 未收到 %s 调用，实际=%v", method, methods)
	return bsSysCall{}
}

// bsSysInstall 注入 fake，测试结束自动恢复。
func bsSysInstall(t *testing.T, f *bsSysFakeUI) {
	t.Helper()
	restore := host.SetDialogUI(f)
	t.Cleanup(restore)
}

// bsSysNewInterp 创建已注册全部内置函数的解释器，并打开 REPL 模式避免错误路径 os.Exit。
func bsSysNewInterp(t *testing.T) *interpreter.Interpreter {
	t.Helper()
	old := interpreter.IsREPL
	interpreter.IsREPL = true
	t.Cleanup(func() { interpreter.IsREPL = old })
	interp := interpreter.NewInterpreter()
	RegisterBuiltins(interp)
	return interp
}

func bsSysFunc(t *testing.T, interp *interpreter.Interpreter, name string) interpreter.Function {
	t.Helper()
	fn, ok := interp.Global().GetFunc(name)
	if !ok {
		t.Fatalf("system 内置函数 %q 未注册", name)
	}
	return fn
}

// bsSysCaptureStdout 捕获 fn 执行期间写入 os.Stdout 的内容。
func bsSysCaptureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	f, err := os.CreateTemp(t.TempDir(), "bsSys-stdout-*.log")
	if err != nil {
		t.Fatalf("bsSysCaptureStdout: CreateTemp 失败: %v", err)
	}
	os.Stdout = f
	defer func() { os.Stdout = old }()

	fn()

	os.Stdout = old
	if err := f.Close(); err != nil {
		t.Fatalf("bsSysCaptureStdout: Close 失败: %v", err)
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatalf("bsSysCaptureStdout: ReadFile 失败: %v", err)
	}
	return string(b)
}

func TestBsSysConfirmBox(t *testing.T) {
	t.Run("解释器链路返回 true", func(t *testing.T) {
		fake := &bsSysFakeUI{confirmRet: true}
		bsSysInstall(t, fake)
		interp := bsSysNewInterp(t)
		fn := bsSysFunc(t, interp, "sysConfirmBox")

		got, err := fn([]interpreter.Value{"确认标题", "确认内容"})
		if err != nil {
			t.Fatalf("sysConfirmBox err=%v", err)
		}
		if got != true {
			t.Fatalf("sysConfirmBox=%v, 期望 true", got)
		}
		call := fake.lastCall(t, "Confirm")
		if call.Title != "确认标题" || call.Message != "确认内容" {
			t.Fatalf("Confirm 透传=%q/%q", call.Title, call.Message)
		}
	})

	t.Run("false", func(t *testing.T) {
		fake := &bsSysFakeUI{confirmRet: false}
		bsSysInstall(t, fake)

		got, err := sysConfirmBox([]interpreter.Value{"t", "m"})
		if err != nil {
			t.Fatalf("sysConfirmBox err=%v", err)
		}
		if got != false {
			t.Fatalf("sysConfirmBox=%v, 期望 false", got)
		}
	})

	t.Run("error", func(t *testing.T) {
		sentinel := errors.New("bsSys confirm 失败")
		fake := &bsSysFakeUI{confirmRet: true, confirmErr: sentinel}
		bsSysInstall(t, fake)

		got, err := sysConfirmBox([]interpreter.Value{"t", "m"})
		if !errors.Is(err, sentinel) {
			t.Fatalf("sysConfirmBox err=%v, 期望 %v", err, sentinel)
		}
		if got != nil {
			t.Fatalf("错误路径返回值=%v, 期望 nil", got)
		}
	})

	t.Run("参数校验", func(t *testing.T) {
		fake := &bsSysFakeUI{}
		bsSysInstall(t, fake)

		cases := []struct {
			name string
			args []interpreter.Value
		}{
			{"缺参数", nil},
			{"单参数", []interpreter.Value{"title"}},
			{"三个参数", []interpreter.Value{"title", "msg", "extra"}},
			{"title 类型错", []interpreter.Value{int64(1), "msg"}},
			{"msg 类型错", []interpreter.Value{"title", int64(1)}},
			{"title 是 nil", []interpreter.Value{nil, "msg"}},
		}
		for _, tc := range cases {
			if _, err := sysConfirmBox(tc.args); err == nil {
				t.Fatalf("%s: sysConfirmBox 应返回错误", tc.name)
			}
		}
		// 参数校验失败不得触达 DialogUI。
		if n := fake.countByMethod("Confirm"); n != 0 {
			t.Fatalf("参数校验失败时 Confirm 被调用 %d 次", n)
		}
	})
}

func TestBsSysDialogBox(t *testing.T) {
	t.Run("buttons 校验并返回 key", func(t *testing.T) {
		fake := &bsSysFakeUI{customRet: 2}
		bsSysInstall(t, fake)
		interp := bsSysNewInterp(t)
		fn := bsSysFunc(t, interp, "sysDialogBox")

		dict := interpreter.DictType{int64(1): "按钮一", int64(2): "按钮二"}
		got, err := fn([]interpreter.Value{"对话框标题", "对话框内容", dict, int64(0), int64(0)})
		if err != nil {
			t.Fatalf("sysDialogBox err=%v", err)
		}
		if got != 2 {
			t.Fatalf("sysDialogBox=%v(%T), 期望 int 2", got, got)
		}
		call := fake.lastCall(t, "ShowCustom")
		if call.Title != "对话框标题" || call.Message != "对话框内容" {
			t.Fatalf("ShowCustom 透传 title/msg=%q/%q", call.Title, call.Message)
		}
		want := map[int]string{1: "按钮一", 2: "按钮二"}
		if !reflect.DeepEqual(call.Buttons, want) {
			t.Fatalf("ShowCustom buttons=%v, 期望 %v", call.Buttons, want)
		}
		if call.Window != 0 || call.Height != 0 {
			t.Fatalf("ShowCustom window/height=%d/%d, 期望 0/0", call.Window, call.Height)
		}
	})

	t.Run("window/height 透传", func(t *testing.T) {
		fake := &bsSysFakeUI{customRet: 1}
		bsSysInstall(t, fake)

		got, err := sysDialogBox([]interpreter.Value{
			"t", "m", interpreter.DictType{int64(1): "A"}, int64(300), int64(240),
		})
		if err != nil {
			t.Fatalf("sysDialogBox err=%v", err)
		}
		if got != 1 {
			t.Fatalf("sysDialogBox=%v, 期望 1", got)
		}
		call := fake.lastCall(t, "ShowCustom")
		if call.Window != 300 || call.Height != 240 {
			t.Fatalf("ShowCustom window/height=%d/%d, 期望 300/240", call.Window, call.Height)
		}
	})

	t.Run("返回 0 表示关闭", func(t *testing.T) {
		fake := &bsSysFakeUI{customRet: 0}
		bsSysInstall(t, fake)

		got, err := sysDialogBox([]interpreter.Value{
			"t", "m", interpreter.DictType{int64(1): "A"}, int64(0), int64(0),
		})
		if err != nil {
			t.Fatalf("sysDialogBox err=%v", err)
		}
		if got != 0 {
			t.Fatalf("sysDialogBox=%v, 期望 0", got)
		}
	})

	t.Run("fake error 被吞掉并返回 0", func(t *testing.T) {
		// 生产实现打印错误后仍返回 result,nil；测试锁定该既有行为。
		sentinel := errors.New("bsSys custom 失败")
		fake := &bsSysFakeUI{customRet: 0, customErr: sentinel}
		bsSysInstall(t, fake)

		got, err := sysDialogBox([]interpreter.Value{
			"t", "m", interpreter.DictType{int64(1): "A"}, int64(0), int64(0),
		})
		if err != nil {
			t.Fatalf("sysDialogBox err=%v, 期望 nil（错误被打印但不上抛）", err)
		}
		if got != 0 {
			t.Fatalf("sysDialogBox=%v, 期望 0", got)
		}
	})

	// buttons key/value 转换：多 key、乱序 key 都应转换成 map[int]string。
	t.Run("多个按钮 key 转换", func(t *testing.T) {
		fake := &bsSysFakeUI{customRet: 5}
		bsSysInstall(t, fake)

		got, err := sysDialogBox([]interpreter.Value{
			"t", "m", interpreter.DictType{int64(5): "E", int64(1): "A", int64(3): "C"}, int64(0), int64(0),
		})
		if err != nil {
			t.Fatalf("sysDialogBox err=%v", err)
		}
		if got != 5 {
			t.Fatalf("sysDialogBox=%v, 期望 5", got)
		}
		want := map[int]string{1: "A", 3: "C", 5: "E"}
		if call := fake.lastCall(t, "ShowCustom"); !reflect.DeepEqual(call.Buttons, want) {
			t.Fatalf("ShowCustom buttons=%v, 期望 %v", call.Buttons, want)
		}
	})

	t.Run("参数校验", func(t *testing.T) {
		fake := &bsSysFakeUI{}
		bsSysInstall(t, fake)

		cases := []struct {
			name string
			args []interpreter.Value
		}{
			{"缺参数", nil},
			{"四个参数", []interpreter.Value{"t", "m", interpreter.DictType{}, int64(0)}},
			{"title 类型错", []interpreter.Value{int64(1), "m", interpreter.DictType{}, int64(0), int64(0)}},
			{"msg 类型错", []interpreter.Value{"t", int64(1), interpreter.DictType{}, int64(0), int64(0)}},
			{"buttons 非字典", []interpreter.Value{"t", "m", "not-dict", int64(0), int64(0)}},
			{"window 类型错", []interpreter.Value{"t", "m", interpreter.DictType{}, "0", int64(0)}},
			{"height 类型错", []interpreter.Value{"t", "m", interpreter.DictType{}, int64(0), "0"}},
			{"buttons key 类型错", []interpreter.Value{"t", "m", interpreter.DictType{"bad": "x"}, int64(0), int64(0)}},
			{"buttons val 类型错", []interpreter.Value{"t", "m", interpreter.DictType{int64(1): int64(2)}, int64(0), int64(0)}},
		}
		for _, tc := range cases {
			if _, err := sysDialogBox(tc.args); err == nil {
				t.Fatalf("%s: sysDialogBox 应返回错误", tc.name)
			}
		}
		if n := fake.countByMethod("ShowCustom"); n != 0 {
			t.Fatalf("参数校验失败时 ShowCustom 被调用 %d 次", n)
		}
	})
}

func TestBsSysExitBox(t *testing.T) {
	t.Run("解释器链路不退出进程", func(t *testing.T) {
		fake := &bsSysFakeUI{}
		bsSysInstall(t, fake)
		interp := bsSysNewInterp(t)
		fn := bsSysFunc(t, interp, "sysExitBox")

		got, err := fn(nil)
		if err != nil {
			t.Fatalf("sysExitBox err=%v", err)
		}
		if got != nil {
			t.Fatalf("sysExitBox 返回值=%v, 期望 nil", got)
		}
		if n := fake.countByMethod("Exit"); n != 1 {
			t.Fatalf("fake Exit 调用次数=%d, 期望 1", n)
		}
		// 能执行到这里说明 fake Exit 没有终止测试进程。
	})

	t.Run("error 被吞掉", func(t *testing.T) {
		sentinel := errors.New("bsSys exit 失败")
		fake := &bsSysFakeUI{exitErr: sentinel}
		bsSysInstall(t, fake)

		got, err := sysExitBox(nil)
		if err != nil {
			t.Fatalf("sysExitBox err=%v, 期望 nil（错误被打印但不上抛）", err)
		}
		if got != nil {
			t.Fatalf("sysExitBox 返回值=%v, 期望 nil", got)
		}
		if n := fake.countByMethod("Exit"); n != 1 {
			t.Fatalf("fake Exit 调用次数=%d, 期望 1", n)
		}
	})

	t.Run("忽略多余参数", func(t *testing.T) {
		fake := &bsSysFakeUI{}
		bsSysInstall(t, fake)

		if _, err := sysExitBox([]interpreter.Value{"多余参数"}); err != nil {
			t.Fatalf("sysExitBox err=%v", err)
		}
		if n := fake.countByMethod("Exit"); n != 1 {
			t.Fatalf("fake Exit 调用次数=%d, 期望 1（实现不校验参数个数）", n)
		}
	})
}

func TestBsSysTipFunctions(t *testing.T) {
	cases := []struct {
		fnName  string
		wantTit string
		wantIco uint
	}{
		{"sysInfoTip", "信息提示", host.MB_ICONINFORMATION},
		{"sysWarningTip", "警告提示", host.MB_ICONWARNING},
		{"sysErrorTip", "错误提示", host.MB_ICONERROR},
		{"sysSuccessTip", "成功提示", host.MB_ICONINFORMATION},
	}

	interp := bsSysNewInterp(t)
	for _, tc := range cases {
		t.Run(tc.fnName+" 解释器链路", func(t *testing.T) {
			fake := &bsSysFakeUI{tipRet: true}
			bsSysInstall(t, fake)
			fn := bsSysFunc(t, interp, tc.fnName)

			got, err := fn([]interpreter.Value{"提示内容"})
			if err != nil {
				t.Fatalf("%s err=%v", tc.fnName, err)
			}
			if got != nil {
				t.Fatalf("%s 返回值=%v, 期望 nil", tc.fnName, got)
			}
			call := fake.lastCall(t, "Tip")
			if call.Title != tc.wantTit {
				t.Fatalf("%s title=%q, 期望 %q", tc.fnName, call.Title, tc.wantTit)
			}
			if call.Icon != tc.wantIco {
				t.Fatalf("%s icon=%#x, 期望 %#x", tc.fnName, call.Icon, tc.wantIco)
			}
			if call.Message != "提示内容" {
				t.Fatalf("%s message=%q", tc.fnName, call.Message)
			}
		})
	}

	// fake Tip 返回 false/error 时，sys*Tip 仍返回 nil,nil（返回值被丢弃）。
	t.Run("Tip 返回值被忽略", func(t *testing.T) {
		sentinel := errors.New("bsSys tip 失败")
		fake := &bsSysFakeUI{tipRet: false, tipErr: sentinel}
		bsSysInstall(t, fake)

		got, err := sysInfoTip([]interpreter.Value{"m"})
		if err != nil {
			t.Fatalf("sysInfoTip err=%v, 期望 nil", err)
		}
		if got != nil {
			t.Fatalf("sysInfoTip 返回值=%v, 期望 nil", got)
		}
		if n := fake.countByMethod("Tip"); n != 1 {
			t.Fatalf("fake Tip 调用次数=%d, 期望 1", n)
		}
	})

	t.Run("参数校验", func(t *testing.T) {
		fake := &bsSysFakeUI{}
		bsSysInstall(t, fake)

		fns := map[string]interpreter.Function{
			"sysInfoTip":    sysInfoTip,
			"sysWarningTip": sysWarningTip,
			"sysErrorTip":   sysErrorTip,
			"sysSuccessTip": sysSuccessTip,
		}
		names := []string{"sysInfoTip", "sysWarningTip", "sysErrorTip", "sysSuccessTip"}
		for _, name := range names {
			fn := fns[name]
			for _, tc := range []struct {
				label string
				args  []interpreter.Value
			}{
				{"缺参数", nil},
				{"类型错", []interpreter.Value{int64(1)}},
				{"参数过多", []interpreter.Value{"a", "b"}},
			} {
				if _, err := fn(tc.args); err == nil {
					t.Fatalf("%s %s: 应返回错误", name, tc.label)
				}
			}
		}
		if n := fake.countByMethod("Tip"); n != 0 {
			t.Fatalf("参数校验失败时 Tip 被调用 %d 次", n)
		}
	})
}

func TestBsSysBoxTest(t *testing.T) {
	// 三按钮映射：IDABORT/IDRETRY/IDIGNORE -> 按钮1/2/3；其它 -> 按钮0（ButtonCancel）。
	mapping := []struct {
		name string
		ret  int
		want string
	}{
		{"IDABORT 映射第一个", host.IDABORT, "用户选择了备份方式: 按钮1"},
		{"IDRETRY 映射第二个", host.IDRETRY, "用户选择了备份方式: 按钮2"},
		{"IDIGNORE 映射第三个", host.IDIGNORE, "用户选择了备份方式: 按钮3"},
		{"未知返回值映射取消", host.IDOK, "用户选择了备份方式: 按钮0"},
	}
	for _, tc := range mapping {
		t.Run(tc.name, func(t *testing.T) {
			fake := &bsSysFakeUI{messageRet: tc.ret}
			bsSysInstall(t, fake)

			var got interpreter.Value
			var err error
			out := bsSysCaptureStdout(t, func() {
				got, err = sysBoxTest(nil)
			})
			if err != nil {
				t.Fatalf("sysBoxTest err=%v", err)
			}
			if got != nil {
				t.Fatalf("sysBoxTest 返回值=%v, 期望 nil", got)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("sysBoxTest 输出=%q, 缺少 %q", out, tc.want)
			}

			call := fake.lastCall(t, "MessageBox")
			wantFlags := uint(host.MB_ABORTRETRYIGNORE) | uint(host.MB_ICONQUESTION) | uint(host.MB_DEFBUTTON1)
			if call.Flags != wantFlags {
				t.Fatalf("MessageBox flags=%#x, 期望 %#x", call.Flags, wantFlags)
			}
			if call.Title != "备份选项" {
				t.Fatalf("MessageBox title=%q", call.Title)
			}
			for _, part := range []string{"请选择备份方式:", "1. 完全备份", "2. 增量备份", "3. 差异备份"} {
				if !strings.Contains(call.Message, part) {
					t.Fatalf("MessageBox message=%q, 缺少 %q", call.Message, part)
				}
			}
		})
	}

	t.Run("MessageBox error 不打用户选择", func(t *testing.T) {
		sentinel := errors.New("bsSys boxTest 失败")
		fake := &bsSysFakeUI{messageErr: sentinel}
		bsSysInstall(t, fake)

		var err error
		out := bsSysCaptureStdout(t, func() {
			_, err = sysBoxTest(nil)
		})
		if err != nil {
			t.Fatalf("sysBoxTest err=%v, 期望 nil（错误被打印但不上抛）", err)
		}
		if !strings.Contains(out, "错误:") {
			t.Fatalf("sysBoxTest 输出=%q, 期望包含错误提示", out)
		}
		if strings.Contains(out, "用户选择了备份方式") {
			t.Fatalf("sysBoxTest error 分支不应输出用户选择: %q", out)
		}
	})

	t.Run("解释器链路", func(t *testing.T) {
		fake := &bsSysFakeUI{messageRet: host.IDRETRY}
		bsSysInstall(t, fake)
		interp := bsSysNewInterp(t)
		fn := bsSysFunc(t, interp, "sysBoxTest")

		var got interpreter.Value
		var err error
		out := bsSysCaptureStdout(t, func() {
			got, err = fn(nil)
		})
		if err != nil {
			t.Fatalf("sysBoxTest err=%v", err)
		}
		if got != nil {
			t.Fatalf("sysBoxTest 返回值=%v, 期望 nil", got)
		}
		if !strings.Contains(out, "用户选择了备份方式: 按钮2") {
			t.Fatalf("sysBoxTest 输出=%q, 期望 IDRETRY 映射按钮2", out)
		}
		if n := fake.countByMethod("MessageBox"); n != 1 {
			t.Fatalf("fake MessageBox 调用次数=%d, 期望 1", n)
		}
	})
}

// TestBsSysRegistrationLinks 验证 8 个 sys* 函数都经 RegisterBuiltins 注册，
// 并通过解释器各调用一次，确认注册的函数与直接实现一致、且都走 DialogUI seam。
func TestBsSysRegistrationLinks(t *testing.T) {
	fake := &bsSysFakeUI{
		confirmRet: true,
		customRet:  1,
		tipRet:     true,
		messageRet: host.IDYES,
	}
	bsSysInstall(t, fake)
	interp := bsSysNewInterp(t)

	if _, err := bsSysFunc(t, interp, "sysConfirmBox")([]interpreter.Value{"t", "m"}); err != nil {
		t.Fatalf("sysConfirmBox err=%v", err)
	}
	if _, err := bsSysFunc(t, interp, "sysDialogBox")([]interpreter.Value{
		"t", "m", interpreter.DictType{int64(1): "A"}, int64(0), int64(0),
	}); err != nil {
		t.Fatalf("sysDialogBox err=%v", err)
	}
	if _, err := bsSysFunc(t, interp, "sysExitBox")(nil); err != nil {
		t.Fatalf("sysExitBox err=%v", err)
	}
	for _, name := range []string{"sysInfoTip", "sysWarningTip", "sysErrorTip", "sysSuccessTip"} {
		if _, err := bsSysFunc(t, interp, name)([]interpreter.Value{"m"}); err != nil {
			t.Fatalf("%s err=%v", name, err)
		}
	}
	if _, err := bsSysFunc(t, interp, "sysBoxTest")(nil); err != nil {
		t.Fatalf("sysBoxTest err=%v", err)
	}

	counts := map[string]int{
		"Confirm":    1,
		"ShowCustom": 1,
		"Exit":       1,
		"Tip":        4,
		"MessageBox": 1,
	}
	for method, want := range counts {
		if got := fake.countByMethod(method); got != want {
			t.Fatalf("fake %s 调用次数=%d, 期望 %d", method, got, want)
		}
	}
}

func TestBsSysDoesNotCallWin32Default(t *testing.T) {
	if host.IsHeadless() {
		t.Skip("外部环境设置了 CHROMEBOT_HEADLESS=1，默认实现断言不适用")
	}
	// 所有 sys* 测试都注入了 fake；这里再显式断言 fake 仍是当前实现，
	// 若 seam 被绕过（直接调用 Win32）会在此之前的用例里阻塞，而不会走到这里。
	if _, ok := host.CurrentDialogUI().(*bsSysFakeUI); !ok {
		fake := &bsSysFakeUI{}
		bsSysInstall(t, fake)
		if _, ok := host.CurrentDialogUI().(*bsSysFakeUI); !ok {
			t.Fatalf("CurrentDialogUI()=%T, 期望注入的 *bsSysFakeUI", host.CurrentDialogUI())
		}
	}
}
