package host

// 本文件由 host UI 测试 Agent 新增（前缀 uiX），只测试 ui.go 提供的可注入 DialogUI seam，
// 不改生产代码，也不删除既有测试。
//
// 规则：
//   - 任何测试都不得调用默认 Win32 实现（会弹出模态窗口并阻塞），全部通过 SetDialogUI(fake) 注入。
//   - CHROMEBOT_HEADLESS 只在 headless 相关测试内用 t.Setenv 设置，测试结束由 testing 自动恢复。
//   - 每次注入都用 defer restore() 或 t.Cleanup 恢复，避免污染同包其它测试。

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// uiXCall 记录一次 DialogUI 调用的全部入参。
type uiXCall struct {
	Method  string
	Title   string
	Message string
	Flags   uint
	Icon    uint
	Buttons map[int]string
	Window  int32
	Height  int32
}

// uiXFakeUI 可配置返回值的 fake DialogUI，线程安全地记录调用轨迹。
type uiXFakeUI struct {
	mu    sync.Mutex
	calls []uiXCall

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

func uiXCloneButtons(src map[int]string) map[int]string {
	if src == nil {
		return nil
	}
	dst := make(map[int]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func (f *uiXFakeUI) record(c uiXCall) {
	// 拷贝 buttons，避免调用方后续修改 map 影响断言。
	c.Buttons = uiXCloneButtons(c.Buttons)
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
}

func (f *uiXFakeUI) Confirm(title, message string) (bool, error) {
	f.record(uiXCall{Method: "Confirm", Title: title, Message: message})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.confirmRet, f.confirmErr
}

func (f *uiXFakeUI) Exit() error {
	f.record(uiXCall{Method: "Exit"})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.exitErr
}

func (f *uiXFakeUI) MessageBox(title, message string, flags uint) (int, error) {
	f.record(uiXCall{Method: "MessageBox", Title: title, Message: message, Flags: flags})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.messageRet, f.messageErr
}

func (f *uiXFakeUI) Tip(title, message string, icon uint) (bool, error) {
	f.record(uiXCall{Method: "Tip", Title: title, Message: message, Icon: icon})
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tipRet, f.tipErr
}

func (f *uiXFakeUI) ShowCustom(title, message string, buttons map[int]string, window, height int32) (int, error) {
	f.record(uiXCall{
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

// snapshot 返回调用记录的深拷贝。
func (f *uiXFakeUI) snapshot() []uiXCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]uiXCall, len(f.calls))
	copy(out, f.calls)
	for i := range out {
		out[i].Buttons = uiXCloneButtons(out[i].Buttons)
	}
	return out
}

func (f *uiXFakeUI) count() int { return len(f.snapshot()) }

// uiXInstall 注入 fake，并在测试结束时恢复原实现。
func uiXInstall(t *testing.T, f *uiXFakeUI) {
	t.Helper()
	restore := SetDialogUI(f)
	t.Cleanup(restore)
}

// uiXLastCall 返回最后一次指定方法的调用记录；不存在则失败。
func uiXLastCall(t *testing.T, f *uiXFakeUI, method string) uiXCall {
	t.Helper()
	calls := f.snapshot()
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Method == method {
			return calls[i]
		}
	}
	t.Fatalf("fake DialogUI 未收到 %s 调用，实际轨迹=%v", method, uiXMethods(calls))
	return uiXCall{}
}

func uiXMethods(calls []uiXCall) []string {
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, c.Method)
	}
	return out
}

// uiXDefaultButtonFlag 复刻 Show() 里 DefaultButton 到 MB_DEFBUTTONx 的映射。
func uiXDefaultButtonFlag(button int) uint {
	switch button {
	case 1:
		return 0x00000000
	case 2:
		return 0x00000100
	case 3:
		return 0x00000200
	}
	return 0
}

func TestUiXSystemConfirmBox(t *testing.T) {
	t.Run("yes", func(t *testing.T) {
		fake := &uiXFakeUI{confirmRet: true}
		uiXInstall(t, fake)

		ok, err := SystemConfirmBox("确认标题", "确认内容")
		if err != nil {
			t.Fatalf("SystemConfirmBox err=%v", err)
		}
		if !ok {
			t.Fatalf("SystemConfirmBox=%v, 期望 true（模拟点击“是”）", ok)
		}
		if fake.count() != 1 {
			t.Fatalf("fake Confirm 调用次数=%d, 期望 1", fake.count())
		}
		call := uiXLastCall(t, fake, "Confirm")
		if call.Title != "确认标题" || call.Message != "确认内容" {
			t.Fatalf("Confirm 透传参数=%q/%q", call.Title, call.Message)
		}
	})

	t.Run("no", func(t *testing.T) {
		fake := &uiXFakeUI{confirmRet: false}
		uiXInstall(t, fake)

		ok, err := SystemConfirmBox("标题", "内容")
		if err != nil {
			t.Fatalf("SystemConfirmBox err=%v", err)
		}
		if ok {
			t.Fatalf("SystemConfirmBox=%v, 期望 false（模拟点击“否”）", ok)
		}
		uiXLastCall(t, fake, "Confirm")
	})

	t.Run("error", func(t *testing.T) {
		sentinel := errors.New("uiX confirm 失败")
		fake := &uiXFakeUI{confirmRet: true, confirmErr: sentinel}
		uiXInstall(t, fake)

		// SystemConfirmBox 只做透传：返回值与 error 都来自 DialogUI。
		ok, err := SystemConfirmBox("标题", "内容")
		if !errors.Is(err, sentinel) {
			t.Fatalf("SystemConfirmBox err=%v, 期望 %v", err, sentinel)
		}
		if !ok {
			t.Fatalf("SystemConfirmBox=%v, 期望跟随 fake 返回值 true", ok)
		}
	})
}

func TestUiXSystemExitBox(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		fake := &uiXFakeUI{}
		uiXInstall(t, fake)

		if err := SystemExitBox(); err != nil {
			t.Fatalf("SystemExitBox err=%v", err)
		}
		if fake.count() != 1 {
			t.Fatalf("fake Exit 调用次数=%d, 期望 1", fake.count())
		}
		uiXLastCall(t, fake, "Exit")
		// 到这里说明 fake Exit 没有真的终止测试进程。
	})

	t.Run("error", func(t *testing.T) {
		sentinel := errors.New("uiX exit 失败")
		fake := &uiXFakeUI{exitErr: sentinel}
		uiXInstall(t, fake)

		err := SystemExitBox()
		if !errors.Is(err, sentinel) {
			t.Fatalf("SystemExitBox err=%v, 期望 %v", err, sentinel)
		}
	})
}

func TestUiXMessageBox(t *testing.T) {
	t.Run("return IDYES", func(t *testing.T) {
		fake := &uiXFakeUI{messageRet: IDYES}
		uiXInstall(t, fake)

		id, err := MessageBox("消息标题", "消息内容", MB_YESNO|MB_ICONQUESTION)
		if err != nil {
			t.Fatalf("MessageBox err=%v", err)
		}
		if id != IDYES {
			t.Fatalf("MessageBox=%d, 期望 %d", id, IDYES)
		}
		call := uiXLastCall(t, fake, "MessageBox")
		if call.Flags != MB_YESNO|MB_ICONQUESTION {
			t.Fatalf("MessageBox flags=%#x, 期望 %#x", call.Flags, uint(MB_YESNO|MB_ICONQUESTION))
		}
		if call.Title != "消息标题" || call.Message != "消息内容" {
			t.Fatalf("MessageBox 透传的参数=%q/%q", call.Title, call.Message)
		}
	})

	t.Run("error", func(t *testing.T) {
		sentinel := errors.New("uiX messagebox 失败")
		fake := &uiXFakeUI{messageRet: IDOK, messageErr: sentinel}
		uiXInstall(t, fake)

		id, err := MessageBox("t", "m", MB_OK)
		if !errors.Is(err, sentinel) {
			t.Fatalf("MessageBox err=%v, 期望 %v", err, sentinel)
		}
		if id != IDOK {
			t.Fatalf("MessageBox=%d, 期望 fake 返回值 %d", id, IDOK)
		}
	})
}

func TestUiXTipBox(t *testing.T) {
	t.Run("默认信息图标且不 panic", func(t *testing.T) {
		fake := &uiXFakeUI{tipRet: true}
		uiXInstall(t, fake)

		// 省略 iconType：修复前这里会因下标越界 panic。
		ok, err := TipBox("提示标题", "提示内容")
		if err != nil {
			t.Fatalf("TipBox err=%v", err)
		}
		if !ok {
			t.Fatalf("TipBox=%v, 期望 true", ok)
		}
		call := uiXLastCall(t, fake, "Tip")
		if call.Icon != uint(MB_ICONINFORMATION) {
			t.Fatalf("省略 iconType 时 icon=%#x, 期望 MB_ICONINFORMATION(%#x)", call.Icon, uint(MB_ICONINFORMATION))
		}
		if call.Title != "提示标题" || call.Message != "提示内容" {
			t.Fatalf("TipBox 透传的参数=%q/%q", call.Title, call.Message)
		}
	})

	t.Run("显式 iconType", func(t *testing.T) {
		fake := &uiXFakeUI{tipRet: false}
		uiXInstall(t, fake)

		ok, err := TipBox("t", "m", MB_ICONWARNING)
		if err != nil {
			t.Fatalf("TipBox err=%v", err)
		}
		if ok {
			t.Fatalf("TipBox=%v, 期望跟随 fake 返回 false", ok)
		}
		if call := uiXLastCall(t, fake, "Tip"); call.Icon != uint(MB_ICONWARNING) {
			t.Fatalf("icon=%#x, 期望 %#x", call.Icon, uint(MB_ICONWARNING))
		}
	})

	t.Run("显式 icon=0", func(t *testing.T) {
		fake := &uiXFakeUI{tipRet: true}
		uiXInstall(t, fake)

		if _, err := TipBox("t", "m", 0); err != nil {
			t.Fatalf("TipBox err=%v", err)
		}
		if call := uiXLastCall(t, fake, "Tip"); call.Icon != 0 {
			t.Fatalf("显式 icon=0 时 icon=%#x, 期望 0", call.Icon)
		}
	})

	t.Run("error", func(t *testing.T) {
		sentinel := errors.New("uiX tip 失败")
		fake := &uiXFakeUI{tipRet: true, tipErr: sentinel}
		uiXInstall(t, fake)

		ok, err := TipBox("t", "m", MB_ICONERROR)
		if !errors.Is(err, sentinel) {
			t.Fatalf("TipBox err=%v, 期望 %v", err, sentinel)
		}
		if !ok {
			t.Fatalf("TipBox=%v, 期望跟随 fake 返回 true", ok)
		}
	})
}

func TestUiXPredefinedTipBoxes(t *testing.T) {
	cases := []struct {
		name    string
		fn      func(string) (bool, error)
		wantTit string
		wantIco uint
	}{
		{"InfoTipBox", InfoTipBox, "信息提示", uint(MB_ICONINFORMATION)},
		{"WarningTipBox", WarningTipBox, "警告提示", uint(MB_ICONWARNING)},
		{"ErrorTipBox", ErrorTipBox, "错误提示", uint(MB_ICONERROR)},
		{"SuccessTipBox", SuccessTipBox, "成功提示", uint(MB_ICONINFORMATION)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &uiXFakeUI{tipRet: true}
			uiXInstall(t, fake)

			ok, err := tc.fn("提示内容")
			if err != nil {
				t.Fatalf("%s err=%v", tc.name, err)
			}
			if !ok {
				t.Fatalf("%s=%v, 期望 true", tc.name, ok)
			}
			call := uiXLastCall(t, fake, "Tip")
			if call.Title != tc.wantTit {
				t.Fatalf("%s title=%q, 期望 %q", tc.name, call.Title, tc.wantTit)
			}
			if call.Icon != tc.wantIco {
				t.Fatalf("%s icon=%#x, 期望 %#x", tc.name, call.Icon, tc.wantIco)
			}
			if call.Message != "提示内容" {
				t.Fatalf("%s message=%q", tc.name, call.Message)
			}
		})
	}

	// 返回 false 时也要如实透传（调用方可能据此判断用户是否确认）。
	fake := &uiXFakeUI{tipRet: false}
	uiXInstall(t, fake)
	if ok, err := InfoTipBox("m"); err != nil || ok {
		t.Fatalf("InfoTipBox=%v err=%v, 期望 false,nil", ok, err)
	}
}

func TestUiXShowCustomDialog(t *testing.T) {
	t.Run("buttons/window/height 透传并返回 key", func(t *testing.T) {
		fake := &uiXFakeUI{customRet: 2}
		uiXInstall(t, fake)

		buttons := map[int]string{1: "按钮A", 2: "按钮B", 3: "按钮C"}
		id, err := ShowCustomDialog("自定义标题", "自定义内容", buttons, 640, 480)
		if err != nil {
			t.Fatalf("ShowCustomDialog err=%v", err)
		}
		if id != 2 {
			t.Fatalf("ShowCustomDialog=%d, 期望 2", id)
		}
		call := uiXLastCall(t, fake, "ShowCustom")
		if call.Title != "自定义标题" || call.Message != "自定义内容" {
			t.Fatalf("ShowCustom 透传 title/message=%q/%q", call.Title, call.Message)
		}
		if call.Window != 640 || call.Height != 480 {
			t.Fatalf("ShowCustom 透传 window/height=%d/%d, 期望 640/480", call.Window, call.Height)
		}
		if !reflect.DeepEqual(call.Buttons, buttons) {
			t.Fatalf("ShowCustom 透传 buttons=%v, 期望 %v", call.Buttons, buttons)
		}

		// 生产代码不修改调用方传入的 map。
		if !reflect.DeepEqual(buttons, map[int]string{1: "按钮A", 2: "按钮B", 3: "按钮C"}) {
			t.Fatalf("ShowCustomDialog 修改了调用方的 buttons=%v", buttons)
		}
	})

	t.Run("返回 0 表示关闭", func(t *testing.T) {
		fake := &uiXFakeUI{customRet: 0}
		uiXInstall(t, fake)

		id, err := ShowCustomDialog("t", "m", map[int]string{9: "关闭"}, 0, 0)
		if err != nil {
			t.Fatalf("ShowCustomDialog err=%v", err)
		}
		if id != 0 {
			t.Fatalf("ShowCustomDialog=%d, 期望 0", id)
		}
		if call := uiXLastCall(t, fake, "ShowCustom"); call.Window != 0 || call.Height != 0 {
			t.Fatalf("window/height=%d/%d, 期望透传 0/0", call.Window, call.Height)
		}
	})

	t.Run("nil buttons 不 panic", func(t *testing.T) {
		fake := &uiXFakeUI{customRet: 1}
		uiXInstall(t, fake)

		id, err := ShowCustomDialog("t", "m", nil, 320, 200)
		if err != nil {
			t.Fatalf("ShowCustomDialog err=%v", err)
		}
		if id != 1 {
			t.Fatalf("ShowCustomDialog=%d, 期望 1", id)
		}
	})

	t.Run("error 分支", func(t *testing.T) {
		sentinel := errors.New("uiX custom 失败")
		fake := &uiXFakeUI{customRet: 3, customErr: sentinel}
		uiXInstall(t, fake)

		id, err := ShowCustomDialog("t", "m", map[int]string{1: "A"}, 100, 100)
		if !errors.Is(err, sentinel) {
			t.Fatalf("ShowCustomDialog err=%v, 期望 %v", err, sentinel)
		}
		if id != 3 {
			t.Fatalf("ShowCustomDialog=%d, 期望跟随 fake 返回值 3", id)
		}
	})
}

func TestUiXThreeButtonDialogShow(t *testing.T) {
	cases := []struct {
		name    string
		boxType uint
		ret     int
		button  int
		want    ThreeButtonResult
	}{
		{"YESNOCANCEL IDYES", MB_YESNOCANCEL, IDYES, 1, ButtonFirst},
		{"YESNOCANCEL IDNO", MB_YESNOCANCEL, IDNO, 2, ButtonSecond},
		{"YESNOCANCEL IDCANCEL", MB_YESNOCANCEL, IDCANCEL, 3, ButtonThird},
		{"ABORTRETRYIGNORE IDABORT", MB_ABORTRETRYIGNORE, IDABORT, 1, ButtonFirst},
		{"ABORTRETRYIGNORE IDRETRY", MB_ABORTRETRYIGNORE, IDRETRY, 2, ButtonSecond},
		{"ABORTRETRYIGNORE IDIGNORE", MB_ABORTRETRYIGNORE, IDIGNORE, 3, ButtonThird},
		{"CANCELTRYCONTINUE IDCANCEL", MB_CANCELTRYCONTINUE, IDCANCEL, 1, ButtonFirst},
		{"CANCELTRYCONTINUE IDTRYAGAIN", MB_CANCELTRYCONTINUE, IDTRYAGAIN, 2, ButtonSecond},
		{"CANCELTRYCONTINUE IDCONTINUE", MB_CANCELTRYCONTINUE, IDCONTINUE, 3, ButtonThird},
		{"未知返回值映射取消", MB_YESNOCANCEL, IDOK, 1, ButtonCancel},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &uiXFakeUI{messageRet: tc.ret}
			uiXInstall(t, fake)

			d := NewThreeButtonDialog("备份选项", "请选择备份方式:").
				SetButtons("完全备份", "增量备份", "差异备份").
				SetBoxType(tc.boxType).
				SetIcon(MB_ICONQUESTION).
				SetDefaultButton(tc.button)

			got, err := d.Show()
			if err != nil {
				t.Fatalf("ThreeButtonDialog.Show err=%v", err)
			}
			if got != tc.want {
				t.Fatalf("Show()=%v, 期望 %v（MessageBox 返回 %d）", got, tc.want, tc.ret)
			}

			call := uiXLastCall(t, fake, "MessageBox")
			wantFlags := uint(d.BoxType) | uint(d.IconType) | uiXDefaultButtonFlag(d.DefaultButton)
			if call.Flags != wantFlags {
				t.Fatalf("Show() flags=%#x, 期望 %#x", call.Flags, wantFlags)
			}
			if call.Title != "备份选项" {
				t.Fatalf("Show() title=%q", call.Title)
			}
			for _, part := range []string{"请选择备份方式:", "1. 完全备份", "2. 增量备份", "3. 差异备份"} {
				if !strings.Contains(call.Message, part) {
					t.Fatalf("Show() message=%q, 缺少 %q", call.Message, part)
				}
			}
		})
	}

	t.Run("MessageBox error 返回 ButtonCancel", func(t *testing.T) {
		sentinel := errors.New("uiX threebutton 失败")
		fake := &uiXFakeUI{messageErr: sentinel}
		uiXInstall(t, fake)

		d := NewThreeButtonDialog("t", "m").SetBoxType(MB_YESNOCANCEL)
		got, err := d.Show()
		if !errors.Is(err, sentinel) {
			t.Fatalf("Show() err=%v, 期望 %v", err, sentinel)
		}
		if got != ButtonCancel {
			t.Fatalf("Show()=%v, 期望 ButtonCancel(0)", got)
		}
	})

	t.Run("DefaultButton 非法时按 0 处理", func(t *testing.T) {
		fake := &uiXFakeUI{messageRet: IDNO}
		uiXInstall(t, fake)

		// 直接构造 DefaultButton=0（SetDefaultButton 会忽略非法值），覆盖 Show 的 default 分支。
		custom := &ThreeButtonDialog{
			Title:         "t2",
			Message:       "m2",
			BoxType:       MB_YESNOCANCEL,
			IconType:      MB_ICONINFORMATION,
			DefaultButton: 0,
		}
		got, err := custom.Show()
		if err != nil {
			t.Fatalf("Show() err=%v", err)
		}
		if got != ButtonSecond {
			t.Fatalf("Show()=%v, 期望 ButtonSecond", got)
		}
		call := uiXLastCall(t, fake, "MessageBox")
		wantFlags := uint(MB_YESNOCANCEL) | uint(MB_ICONINFORMATION)
		if call.Flags != wantFlags {
			t.Fatalf("DefaultButton=0 时 flags=%#x, 期望 %#x", call.Flags, wantFlags)
		}
	})
}

func TestUiXSetDialogUIRestore(t *testing.T) {
	// 只断言默认实现的类型，绝不调用它，避免弹出真实窗口。
	if IsHeadless() {
		t.Skip("外部环境已设置 CHROMEBOT_HEADLESS=1，默认实现断言不适用")
	}
	orig := CurrentDialogUI()
	if _, ok := orig.(win32DialogUI); !ok {
		t.Fatalf("默认 DialogUI 类型=%T, 期望 win32DialogUI", orig)
	}

	fakeA := &uiXFakeUI{}
	restoreA := SetDialogUI(fakeA)
	if CurrentDialogUI() != fakeA {
		t.Fatalf("SetDialogUI 后 CurrentDialogUI()=%T, 期望注入的 fakeA", CurrentDialogUI())
	}

	fakeB := &uiXFakeUI{}
	restoreB := SetDialogUI(fakeB)
	if CurrentDialogUI() != fakeB {
		t.Fatalf("嵌套 SetDialogUI 后 CurrentDialogUI()=%T, 期望 fakeB", CurrentDialogUI())
	}
	restoreB()
	if CurrentDialogUI() != fakeA {
		t.Fatalf("restoreB 后 CurrentDialogUI()=%T, 期望恢复 fakeA", CurrentDialogUI())
	}
	restoreA()
	if CurrentDialogUI() != orig {
		t.Fatalf("restoreA 后 CurrentDialogUI()=%T, 期望恢复默认实现", CurrentDialogUI())
	}

	// SetDialogUI(nil) 显式恢复默认实现。
	restoreNil := SetDialogUI(nil)
	if _, ok := CurrentDialogUI().(win32DialogUI); !ok {
		t.Fatalf("SetDialogUI(nil) 后类型=%T, 期望 win32DialogUI", CurrentDialogUI())
	}
	restoreNil()
	if CurrentDialogUI() != orig {
		t.Fatalf("restoreNil 后 CurrentDialogUI()=%T, 期望恢复默认实现", CurrentDialogUI())
	}

	// restore 可重复调用，不应 panic 或改变状态。
	restoreA()
	if CurrentDialogUI() != orig {
		t.Fatalf("重复 restoreA 后 CurrentDialogUI()=%T", CurrentDialogUI())
	}
}

func TestUiXCurrentDialogUIConcurrentRead(t *testing.T) {
	fakeA := &uiXFakeUI{}
	fakeB := &uiXFakeUI{}
	restore := SetDialogUI(fakeA)
	defer restore()

	const readers = 16
	const iterations = 200

	var nilSeen atomic.Int64
	var badType atomic.Int64
	var wg sync.WaitGroup

	// 读并发：CurrentDialogUI 只读共享状态，必须始终返回非 nil 的实现。
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				ui := CurrentDialogUI()
				if ui == nil {
					nilSeen.Add(1)
					continue
				}
				switch ui.(type) {
				case *uiXFakeUI, win32DialogUI, headlessDialogUI:
				default:
					badType.Add(1)
				}
			}
		}()
	}

	// 单个写者交替注入/恢复，验证读写互斥下不出现 nil。
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < iterations/4; j++ {
			r := SetDialogUI(fakeB)
			r()
			r2 := SetDialogUI(fakeA)
			r2()
		}
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("并发 CurrentDialogUI 读写超时，可能死锁")
	}

	if n := nilSeen.Load(); n != 0 {
		t.Fatalf("并发读取 CurrentDialogUI 出现 %d 次 nil", n)
	}
	if n := badType.Load(); n != 0 {
		t.Fatalf("并发读取到 %d 次未知实现类型", n)
	}

	// 写者是“注入后立即恢复”的成对操作，收尾状态应仍是最初注入的 fakeA。
	if CurrentDialogUI() != fakeA {
		t.Fatalf("并发测试后 CurrentDialogUI()=%T, 期望 fakeA", CurrentDialogUI())
	}
}

func TestUiXHeadlessDefaults(t *testing.T) {
	// fake 全部配置成与 headless 默认值相反的返回值，用来证明 headless 完全绕过 fake。
	fake := &uiXFakeUI{
		confirmRet: true,
		exitErr:    errors.New("headless 不应调用 fake Exit"),
		messageRet: IDNO,
		tipRet:     false,
		customRet:  7,
	}
	restore := SetDialogUI(fake)
	defer restore()

	t.Setenv("CHROMEBOT_HEADLESS", "1")

	if !IsHeadless() {
		t.Fatalf("IsHeadless()=false, 期望 true")
	}
	if _, ok := CurrentDialogUI().(headlessDialogUI); !ok {
		t.Fatalf("headless 下 CurrentDialogUI()=%T, 期望 headlessDialogUI", CurrentDialogUI())
	}

	if ok, err := SystemConfirmBox("标题", "内容"); ok || err != nil {
		t.Fatalf("headless SystemConfirmBox=%v err=%v, 期望 false,nil", ok, err)
	}
	if err := SystemExitBox(); err != nil {
		t.Fatalf("headless SystemExitBox err=%v, 期望 nil", err)
	}
	if id, err := MessageBox("t", "m", MB_YESNO); id != IDOK || err != nil {
		t.Fatalf("headless MessageBox=%d err=%v, 期望 %d,nil", id, err, IDOK)
	}
	if ok, err := TipBox("t", "m"); !ok || err != nil {
		t.Fatalf("headless TipBox=%v err=%v, 期望 true,nil", ok, err)
	}
	if ok, err := TipBox("t", "m", MB_ICONERROR); !ok || err != nil {
		t.Fatalf("headless TipBox(icon)=%v err=%v, 期望 true,nil", ok, err)
	}
	for _, tc := range []struct {
		name string
		fn   func(string) (bool, error)
	}{
		{"InfoTipBox", InfoTipBox},
		{"WarningTipBox", WarningTipBox},
		{"ErrorTipBox", ErrorTipBox},
		{"SuccessTipBox", SuccessTipBox},
	} {
		if ok, err := tc.fn("m"); !ok || err != nil {
			t.Fatalf("headless %s=%v err=%v, 期望 true,nil", tc.name, ok, err)
		}
	}
	if id, err := ShowCustomDialog("t", "m", map[int]string{1: "A"}, 640, 480); id != 0 || err != nil {
		t.Fatalf("headless ShowCustomDialog=%d err=%v, 期望 0,nil", id, err)
	}

	// 以上调用必须完全绕过 fake。
	if n := fake.count(); n != 0 {
		t.Fatalf("headless 下 fake DialogUI 被调用 %d 次（%v），期望 0 次", n, uiXMethods(fake.snapshot()))
	}
}

func TestUiXHeadlessEnvGating(t *testing.T) {
	fake := &uiXFakeUI{confirmRet: true}
	restore := SetDialogUI(fake)
	defer restore()

	// 只有精确的 "1" 才进入 headless；其它值仍走注入的 fake。
	for _, value := range []string{"", "0", "true", "2", " 1"} {
		t.Setenv("CHROMEBOT_HEADLESS", value)
		if IsHeadless() {
			t.Fatalf("CHROMEBOT_HEADLESS=%q 时 IsHeadless()=true, 期望 false", value)
		}
		if CurrentDialogUI() != fake {
			t.Fatalf("CHROMEBOT_HEADLESS=%q 时 CurrentDialogUI()=%T, 期望 fake", value, CurrentDialogUI())
		}
		if ok, err := SystemConfirmBox("t", "m"); !ok || err != nil {
			t.Fatalf("CHROMEBOT_HEADLESS=%q 时 SystemConfirmBox=%v err=%v, 期望 fake 的 true,nil", value, ok, err)
		}
	}

	t.Setenv("CHROMEBOT_HEADLESS", "1")
	if !IsHeadless() {
		t.Fatal("CHROMEBOT_HEADLESS=1 时 IsHeadless()=false")
	}
	if _, ok := CurrentDialogUI().(headlessDialogUI); !ok {
		t.Fatalf("CHROMEBOT_HEADLESS=1 时 CurrentDialogUI()=%T, 期望 headlessDialogUI", CurrentDialogUI())
	}

	// 回到非 headless 值后立即恢复使用注入实现（不残留 headless 状态）。
	t.Setenv("CHROMEBOT_HEADLESS", "")
	if IsHeadless() {
		t.Fatal("CHROMEBOT_HEADLESS 清空后仍为 headless")
	}
	if CurrentDialogUI() != fake {
		t.Fatalf("CHROMEBOT_HEADLESS 清空后 CurrentDialogUI()=%T, 期望 fake", CurrentDialogUI())
	}
}

func TestUiXDialogUITypesImplementInterface(t *testing.T) {
	// 编译期/运行期双重保证三种实现都满足 DialogUI。
	var _ DialogUI = win32DialogUI{}
	var _ DialogUI = headlessDialogUI{}
	var _ DialogUI = &uiXFakeUI{}

	impls := []DialogUI{win32DialogUI{}, headlessDialogUI{}, &uiXFakeUI{}}
	for _, impl := range impls {
		if impl == nil {
			t.Fatal("DialogUI 实现为 nil")
		}
	}
}
