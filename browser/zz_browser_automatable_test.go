package browser

// zz_browser_automatable_test.go: 针对本次可自动化修复项的测试（前缀 brX）。
//   - chrome_bin_find 的外部命令 seam / 超时 / 编码 / 查询回退
//   - NewTab 有界重试
//   - CheckTab 弹窗（可注入 host.DialogUI + headless）
//   - ChromeInit 的 finder/starter seam（真实 temp 可执行文件 + fake 进程 PID）
//   - ChromeProcess 字段访问器并发压力
//
// 全程不启动真实 Chrome/WMI/PowerShell，不访问外网（仅 127.0.0.1 的 httptest/fake CDP）。

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ChromeBot/internal/host"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// brXSwap 临时把包级 seam/变量替换为测试实现，cleanup 时恢复。
func brXSwap[T any](t *testing.T, target *T, repl T) {
	t.Helper()
	old := *target
	*target = repl
	t.Cleanup(func() { *target = old })
}

// brXDialogCall 记录一次对话框调用。
type brXDialogCall struct {
	kind    string
	title   string
	message string
}

// brXDialogUI 实现 host.DialogUI，用于断言弹窗调用次数与不阻塞。
type brXDialogUI struct {
	mu            sync.Mutex
	confirmResult bool
	calls         []brXDialogCall
}

func (f *brXDialogUI) record(kind, title, message string) {
	f.mu.Lock()
	f.calls = append(f.calls, brXDialogCall{kind: kind, title: title, message: message})
	f.mu.Unlock()
}

func (f *brXDialogUI) Confirm(title, message string) (bool, error) {
	f.record("confirm", title, message)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.confirmResult, nil
}

func (f *brXDialogUI) Exit() error {
	f.record("exit", "", "")
	return nil
}

func (f *brXDialogUI) MessageBox(title, message string, flags uint) (int, error) {
	f.record("messagebox", title, message)
	return host.IDOK, nil
}

func (f *brXDialogUI) Tip(title, message string, icon uint) (bool, error) {
	f.record("tip", title, message)
	return true, nil
}

func (f *brXDialogUI) ShowCustom(title, message string, buttons map[int]string, window, height int32) (int, error) {
	f.record("custom", title, message)
	return 0, nil
}

func (f *brXDialogUI) install(t *testing.T) {
	t.Helper()
	restore := host.SetDialogUI(f)
	t.Cleanup(restore)
}

func (f *brXDialogUI) count(kind string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if kind == "" || c.kind == kind {
			n++
		}
	}
	return n
}

func (f *brXDialogUI) last(kind string) (brXDialogCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if kind == "" || f.calls[i].kind == kind {
			return f.calls[i], true
		}
	}
	return brXDialogCall{}, false
}

// ---------------------------------------------------------------------------
// 任务1：chrome_bin_find 的可注入外部命令 / 超时 / 编码 / 回退
// ---------------------------------------------------------------------------

func TestBrXBinFindSeams(t *testing.T) {
	t.Run("decode-utf16-bom-and-gbk", func(t *testing.T) {
		u16 := []byte{0xFF, 0xFE, 'C', 0, 'h', 0, 'r', 0, 'o', 0, 'm', 0, 'e', 0}
		if got := decodeWMIOutput(u16); got != "Chrome" {
			t.Fatalf("decodeWMIOutput(utf16) = %q", got)
		}
		if got := decodeWMIOutput([]byte("hello")); got != "hello" {
			t.Fatalf("decodeWMIOutput(utf8) = %q", got)
		}

		const want = `C:\程序\chrome.exe`
		gbkBytes, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(want))
		if err != nil {
			t.Fatalf("GBK encode: %v", err)
		}
		if got := decodeWMIOutput(gbkBytes); got != want {
			t.Fatalf("decodeWMIOutput(gbk) = %q, want %q", got, want)
		}

		bad := []byte{0xC3, 0x28}
		if got := decodeWMIOutput(bad); got != string(bad) {
			t.Fatalf("decodeWMIOutput(invalid) = %q", got)
		}
	})

	t.Run("extract-path-forms", func(t *testing.T) {
		base := t.TempDir()
		chromeExe := filepath.Join(base, "chrome.exe")
		if err := os.WriteFile(chromeExe, []byte("x"), 0644); err != nil {
			t.Fatalf("write chrome.exe: %v", err)
		}

		cases := []struct{ name, in, want string }{
			{"plain", chromeExe, chromeExe},
			{"quoted", `"` + chromeExe + `"`, chromeExe},
			{"prefixed-wmic", `\??\` + chromeExe, chromeExe},
			{"prefixed-win32", `\\?\` + chromeExe, chromeExe},
			{"dir-appends-exe", base, chromeExe},
		}
		for _, c := range cases {
			if got := extractPathFromLine(c.in); got != c.want {
				t.Fatalf("%s: extractPathFromLine(%q) = %q, want %q", c.name, c.in, got, c.want)
			}
		}

		// validateChromePath：真实临时 chrome.exe / msedge.exe / 错误名
		if !validateChromePath(chromeExe) {
			t.Fatalf("validateChromePath(chrome.exe) = false")
		}
		msedge := filepath.Join(base, "msedge.exe")
		if err := os.WriteFile(msedge, []byte("x"), 0644); err != nil {
			t.Fatalf("write msedge.exe: %v", err)
		}
		if !validateChromePath(msedge) {
			t.Fatalf("validateChromePath(msedge.exe) = false")
		}
		txt := filepath.Join(base, "not-chrome.txt")
		if err := os.WriteFile(txt, []byte("x"), 0644); err != nil {
			t.Fatalf("write txt: %v", err)
		}
		if validateChromePath(txt) {
			t.Fatalf("validateChromePath(.txt) = true")
		}
		if validateChromePath(filepath.Join(base, "nope.exe")) {
			t.Fatalf("validateChromePath(nonexistent) = true")
		}
	})

	t.Run("query-order-and-fallback", func(t *testing.T) {
		base := t.TempDir()
		exe := filepath.Join(base, "chrome.exe")
		if err := os.WriteFile(exe, []byte("x"), 0644); err != nil {
			t.Fatalf("write exe: %v", err)
		}

		var mu sync.Mutex
		var calls [][]string
		brXSwap(t, &wmiQueryOutput, func(args []string) ([]byte, error) {
			mu.Lock()
			calls = append(calls, append([]string(nil), args...))
			mu.Unlock()
			// 前两条查询失败，第三条（datafile）返回真实临时 chrome.exe
			if len(args) > 0 && args[0] == "datafile" {
				return []byte(exe + "\r\n"), nil
			}
			return nil, errors.New("fake wmic: no result")
		})

		got, err := findChromeByWMI()
		if err != nil {
			t.Fatalf("findChromeByWMI err = %v", err)
		}
		if got != exe {
			t.Fatalf("findChromeByWMI = %q, want %q", got, exe)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(calls) != 3 {
			t.Fatalf("wmiQueryOutput calls = %d, want 3 (stop after success)", len(calls))
		}
		if calls[0][0] != "product" || calls[1][0] != "process" || calls[2][0] != "datafile" {
			t.Fatalf("query order = %v", calls)
		}
	})

	t.Run("FindChrome-fallback-order", func(t *testing.T) {
		base := t.TempDir()
		exe := filepath.Join(base, "chrome.exe")
		if err := os.WriteFile(exe, []byte("x"), 0644); err != nil {
			t.Fatalf("write exe: %v", err)
		}

		empty := t.TempDir()
		t.Setenv("ProgramFiles", empty)
		t.Setenv("ProgramFiles(x86)", empty)
		t.Setenv("LOCALAPPDATA", empty)
		t.Setenv("ProgramW6432", empty)

		reliableCalls := 0
		safeCalls := 0
		rawWMICalls := 0
		brXSwap(t, &powershellQueryOutput, func(script string) ([]byte, error) {
			reliableCalls++
			return []byte(`"` + exe + `"` + "\r\n"), nil
		})
		brXSwap(t, &wmicSafeQueryOutput, func(query string) ([]byte, error) {
			safeCalls++
			return []byte(exe + "\r\n"), nil
		})
		brXSwap(t, &wmiQueryOutput, func(args []string) ([]byte, error) {
			rawWMICalls++
			return nil, errors.New("fake wmi should not be used")
		})

		got, err := FindChrome()
		if err != nil {
			t.Fatalf("FindChrome err = %v", err)
		}
		if got != exe {
			t.Fatalf("FindChrome = %q, want %q", got, exe)
		}
		if reliableCalls != 1 {
			t.Fatalf("powershell calls = %d, want 1 (second fallback)", reliableCalls)
		}
		if safeCalls != 0 || rawWMICalls != 0 {
			t.Fatalf("later fallbacks must not run: safe=%d raw=%d", safeCalls, rawWMICalls)
		}

		// PowerShell 失败时回退到安全 WMIC；WMIC 成功后不应调用原始 WMI
		reliableCalls, safeCalls, rawWMICalls = 0, 0, 0
		powershellQueryOutput = func(script string) ([]byte, error) {
			reliableCalls++
			return nil, errors.New("fake powershell failure")
		}
		got, err = FindChrome()
		if err != nil {
			t.Fatalf("FindChrome (safe fallback) err = %v", err)
		}
		if got != exe || reliableCalls != 1 || safeCalls != 1 || rawWMICalls != 0 {
			t.Fatalf("fallback: got=%q reliable=%d safe=%d raw=%d", got, reliableCalls, safeCalls, rawWMICalls)
		}
	})

	t.Run("timeout-error", func(t *testing.T) {
		brXSwap(t, &wmiCommandTimeout, 120*time.Millisecond)
		brXSwap(t, &powershellCommandTimeout, 120*time.Millisecond)
		brXSwap(t, &runExternalCommand, func(ctx context.Context, name string, args ...string) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})

		start := time.Now()
		_, err := wmiQueryOutput([]string{"product", "get", "InstallLocation"})
		if err == nil {
			t.Fatalf("wmiQueryOutput(expected timeout) err = nil")
		}
		if !strings.Contains(err.Error(), "超时") || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("wmi timeout err = %v (want 超时 + DeadlineExceeded)", err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("wmi timeout took %v", d)
		}

		start = time.Now()
		_, err = powershellQueryOutput("fake script")
		if err == nil {
			t.Fatalf("powershellQueryOutput(expected timeout) err = nil")
		}
		if !strings.Contains(err.Error(), "超时") || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("powershell timeout err = %v", err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("powershell timeout took %v", d)
		}

		// 命令返回错误但 context 正常时保留原始错误（不误报超时）
		brXSwap(t, &runExternalCommand, func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return nil, errors.New("fake exec failure")
		})
		if _, err := wmiQueryOutput([]string{"x"}); err == nil || strings.Contains(err.Error(), "超时") {
			t.Fatalf("normal exec failure mapped incorrectly: %v", err)
		}
	})
}

// ---------------------------------------------------------------------------
// 任务2：NewTab 有界重试
// ---------------------------------------------------------------------------

func TestBrXNewTabBoundedRetry(t *testing.T) {
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)

		conn := inst.nowTabWS()
		if conn == nil {
			t.Fatalf("setup: NowTabWSConn nil")
		}
		if err := conn.Close(); err != nil {
			t.Fatalf("close tab conn: %v", err)
		}

		calls := 0
		brXSwap(t, &ensureNowTabForWrite, func() bool {
			calls++
			// 每次重试都塞回已关闭连接，保证写必然失败
			inst.setNowTabWS(conn)
			return true
		})

		start := time.Now()
		_, err := NewTab()
		elapsed := time.Since(start)

		if err == nil {
			t.Fatalf("NewTab(closed conn) err = nil, 期望有界重试后返回 error")
		}
		if !strings.Contains(err.Error(), "重试") && !strings.Contains(err.Error(), "失败") {
			t.Fatalf("NewTab err = %v, 期望包含重试/失败说明", err)
		}
		if calls != newTabWriteMaxAttempts {
			t.Fatalf("ensureNowTabForWrite calls = %d, want %d", calls, newTabWriteMaxAttempts)
		}
		if elapsed > 2*time.Second {
			t.Fatalf("NewTab bounded retry took %v (应约 2×200ms)", elapsed)
		}
	})

	t.Run("nil-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		inst.setNowTabWS(nil)

		calls := 0
		brXSwap(t, &ensureNowTabForWrite, func() bool {
			calls++
			return true // 不恢复连接，保持 nil
		})

		start := time.Now()
		_, err := NewTab()
		if err == nil {
			t.Fatalf("NewTab(nil conn) err = nil")
		}
		if calls != newTabWriteMaxAttempts {
			t.Fatalf("ensure calls = %d, want %d", calls, newTabWriteMaxAttempts)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("NewTab(nil conn) took %v", d)
		}
	})

	t.Run("success-still-works", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
		inst := brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			if method == "Target.createTarget" {
				return map[string]any{"targetId": "t2"}
			}
			return nil
		})
		id, err := NewTab()
		if err != nil {
			t.Fatalf("NewTab success err = %v", err)
		}
		if id != "t2" || inst.nowTabTargetID() != "t2" {
			t.Fatalf("NewTab id=%q target=%q", id, inst.nowTabTargetID())
		}
	})
}

// ---------------------------------------------------------------------------
// 任务3：CheckTab 弹窗（可注入 UI / headless）
// ---------------------------------------------------------------------------

func TestBrXCheckTabDialog(t *testing.T) {
	t.Run("tab-lost-pops-once-and-non-blocking", func(t *testing.T) {
		dlg := &brXDialogUI{}
		dlg.install(t)

		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
		inst := brXSetup(t, f, true)
		inst.setNowTabTargetID("missing-target")

		start := time.Now()
		CheckTab()
		elapsed := time.Since(start)

		if elapsed > 3*time.Second {
			t.Fatalf("CheckTab blocked for %v with fake UI", elapsed)
		}
		if got := dlg.count("tip"); got != 1 {
			t.Fatalf("fake UI Tip calls = %d, want 1", got)
		}
		last, ok := dlg.last("tip")
		if !ok || !strings.Contains(last.message, "已丢失") {
			t.Fatalf("Tip message = %q", last.message)
		}
	})

	t.Run("tab-present-no-popup", func(t *testing.T) {
		dlg := &brXDialogUI{}
		dlg.install(t)

		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		inst.setNowTabTargetID("t1")

		CheckTab()
		if got := dlg.count("tip"); got != 0 {
			t.Fatalf("fake UI Tip calls = %d, want 0 when tab exists", got)
		}
	})

	t.Run("headless-no-popup", func(t *testing.T) {
		dlg := &brXDialogUI{}
		dlg.install(t)
		t.Setenv("CHROMEBOT_HEADLESS", "1")

		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one")})
		inst := brXSetup(t, f, true)
		inst.setNowTabTargetID("missing-target")

		start := time.Now()
		CheckTab()
		if d := time.Since(start); d > 3*time.Second {
			t.Fatalf("headless CheckTab blocked for %v", d)
		}
		if got := dlg.count(""); got != 0 {
			t.Fatalf("headless mode called injected UI %d times", got)
		}
	})

	t.Run("nil-instance-no-popup", func(t *testing.T) {
		dlg := &brXDialogUI{}
		dlg.install(t)
		hpXResetGlobals(t)
		chromeInstance = nil
		isInitialized = false
		CheckTab()
		if got := dlg.count("tip"); got != 0 {
			t.Fatalf("nil instance Tip calls = %d, want 0", got)
		}
	})
}

// ---------------------------------------------------------------------------
// 任务4：ChromeInit 可测试（finder/starter seam + fake UI + fake CDP）
// ---------------------------------------------------------------------------

// brXInitStateReset 重置初始化相关全局状态与本地记录文件，避免真实 Chrome/记录污染。
func brXInitStateReset(t *testing.T) {
	t.Helper()
	hpXResetGlobals(t)
	resetChromeState()
	resetOnce()
	oldRecord := ChromeLocalRecordFilePath
	ChromeLocalRecordFilePath = filepath.Join(t.TempDir(), "record")
	t.Cleanup(func() { ChromeLocalRecordFilePath = oldRecord })
}

func TestBrXChromeInitSeams(t *testing.T) {
	t.Run("success-args-and-idempotent", func(t *testing.T) {
		brXInitStateReset(t)
		f := hpXStartFakeCDP(t)
		userPath := t.TempDir()

		fakeExe := filepath.Join(t.TempDir(), "chrome.exe")
		if err := os.WriteFile(fakeExe, []byte("fake"), 0644); err != nil {
			t.Fatalf("write fake exe: %v", err)
		}
		brXSwap(t, &findChromeFunc, func() (string, error) { return fakeExe, nil })

		var starterMu sync.Mutex
		var starterCalls int
		var starterArgs []string
		starterPath := ""
		brXSwap(t, &startChromeProcessFunc, func(chromePath, windowSize, proxy, userPathArg, device string, port int) (int, error) {
			starterMu.Lock()
			starterCalls++
			starterPath = chromePath
			starterArgs = []string{windowSize, proxy, userPathArg, device, fmt.Sprintf("%d", port)}
			starterMu.Unlock()
			return os.Getpid(), nil
		})

		ChromeInit("1280*720", "http://127.0.0.1:8888", userPath, "", true)

		inst, initialized := getChromeState()
		if !initialized || inst == nil {
			t.Fatalf("ChromeInit success: initialized=%v inst=%v", initialized, inst)
		}
		if inst.PID != os.Getpid() {
			t.Fatalf("inst.PID = %d, want current pid %d", inst.PID, os.Getpid())
		}
		if inst.UserPath != userPath {
			t.Fatalf("inst.UserPath = %q, want %q", inst.UserPath, userPath)
		}
		if inst.Port <= 0 {
			t.Fatalf("inst.Port = %d", inst.Port)
		}

		starterMu.Lock()
		gotPath := starterPath
		gotArgs := append([]string(nil), starterArgs...)
		gotCalls := starterCalls
		starterMu.Unlock()

		if gotPath != fakeExe {
			t.Fatalf("starter chromePath = %q, want %q", gotPath, fakeExe)
		}
		if gotCalls != 1 {
			t.Fatalf("starter calls = %d, want 1", gotCalls)
		}
		if len(gotArgs) != 5 || gotArgs[0] != "1280*720" || gotArgs[1] != "http://127.0.0.1:8888" ||
			gotArgs[2] != userPath || gotArgs[3] != "" || gotArgs[4] != fmt.Sprintf("%d", inst.Port) {
			t.Fatalf("starter args = %#v (windowSize 由 startChromeProcess 内部转换, seam 收到原始值)", gotArgs)
		}

		// 重复调用应幂等（当前进程 PID 存活，提前返回，不再启动）
		ChromeInit("1280*720", "http://127.0.0.1:8888", userPath, "", true)
		starterMu.Lock()
		gotCalls = starterCalls
		starterMu.Unlock()
		if gotCalls != 1 {
			t.Fatalf("second ChromeInit starter calls = %d, want 1 (idempotent)", gotCalls)
		}
		inst2, initialized2 := getChromeState()
		if !initialized2 || inst2 != inst {
			t.Fatalf("second ChromeInit changed state: %v -> %v", inst, inst2)
		}

		// 配合 fake CDP：把实例端口指向 fake 服务，验证后续 tab 初始化链路可用
		inst.Port = hpXPort(t, f)
		if !DefaultNowTab(false) {
			t.Fatalf("DefaultNowTab after ChromeInit(fake CDP) = false")
		}
		if inst.nowTabSession() != "sess1" {
			t.Fatalf("session = %q, want sess1", inst.nowTabSession())
		}
	})

	t.Run("start-failure-returns-and-retries", func(t *testing.T) {
		brXInitStateReset(t)
		userPath := t.TempDir()
		fakeExe := filepath.Join(t.TempDir(), "chrome.exe")
		if err := os.WriteFile(fakeExe, []byte("fake"), 0644); err != nil {
			t.Fatalf("write fake exe: %v", err)
		}
		brXSwap(t, &findChromeFunc, func() (string, error) { return fakeExe, nil })

		failStarter := func(chromePath, windowSize, proxy, userPathArg, device string, port int) (int, error) {
			return 0, errors.New("fake start failure")
		}
		oldStarter := startChromeProcessFunc
		startChromeProcessFunc = failStarter
		t.Cleanup(func() { startChromeProcessFunc = oldStarter })

		ChromeInit("", "", userPath, "", false) // 失败路径：不应 os.Exit / 阻塞

		inst, initialized := getChromeState()
		if initialized || inst != nil {
			t.Fatalf("ChromeInit failure left state: initialized=%v inst=%v", initialized, inst)
		}

		// runInitOnce 失败后应重置 once，再次调用可成功
		startChromeProcessFunc = func(chromePath, windowSize, proxy, userPathArg, device string, port int) (int, error) {
			return os.Getpid(), nil
		}
		ChromeInit("", "", userPath, "", false)
		inst, initialized = getChromeState()
		if !initialized || inst == nil || inst.PID != os.Getpid() {
			t.Fatalf("ChromeInit retry after failure: initialized=%v inst=%v", initialized, inst)
		}
	})

	t.Run("workdir-conflict-confirm-no", func(t *testing.T) {
		brXInitStateReset(t)
		dlg := &brXDialogUI{confirmResult: false}
		dlg.install(t)

		fakeExe := filepath.Join(t.TempDir(), "chrome.exe")
		if err := os.WriteFile(fakeExe, []byte("fake"), 0644); err != nil {
			t.Fatalf("write fake exe: %v", err)
		}
		brXSwap(t, &findChromeFunc, func() (string, error) { return fakeExe, nil })

		wd, err := os.Getwd()
		if err != nil {
			t.Fatalf("getwd: %v", err)
		}
		defaultPath := filepath.Join(wd, "profiles", "default")
		AddLocalRecord(defaultPath, os.Getpid()) // 让 HasLocalRecord 判定为占用

		startChromeProcessFunc = func(chromePath, windowSize, proxy, userPathArg, device string, port int) (int, error) {
			return os.Getpid(), nil
		}
		t.Cleanup(func() { startChromeProcessFunc = startChromeProcess })

		ChromeInit("", "", "", "", false)

		if got := dlg.count("confirm"); got != 1 {
			t.Fatalf("fake UI Confirm calls = %d, want 1", got)
		}
		inst, initialized := getChromeState()
		if initialized || inst != nil {
			t.Fatalf("confirm-no left state: initialized=%v inst=%v", initialized, inst)
		}
	})

	t.Run("workdir-conflict-confirm-yes", func(t *testing.T) {
		brXInitStateReset(t)
		dlg := &brXDialogUI{confirmResult: true}
		dlg.install(t)

		fakeExe := filepath.Join(t.TempDir(), "chrome.exe")
		if err := os.WriteFile(fakeExe, []byte("fake"), 0644); err != nil {
			t.Fatalf("write fake exe: %v", err)
		}
		brXSwap(t, &findChromeFunc, func() (string, error) { return fakeExe, nil })

		wd, err := os.Getwd()
		if err != nil {
			t.Fatalf("getwd: %v", err)
		}
		defaultPath := filepath.Join(wd, "profiles", "default")
		AddLocalRecord(defaultPath, os.Getpid())

		startChromeProcessFunc = func(chromePath, windowSize, proxy, userPathArg, device string, port int) (int, error) {
			return os.Getpid(), nil
		}
		t.Cleanup(func() { startChromeProcessFunc = startChromeProcess })

		ChromeInit("", "", "", "", false)

		if got := dlg.count("confirm"); got != 1 {
			t.Fatalf("fake UI Confirm calls = %d, want 1", got)
		}
		inst, initialized := getChromeState()
		if !initialized || inst == nil {
			t.Fatalf("confirm-yes: initialized=%v inst=%v", initialized, inst)
		}
		if !strings.Contains(inst.UserPath, "profiles") || inst.UserPath == defaultPath {
			t.Fatalf("confirm-yes did not create new userPath: %q", inst.UserPath)
		}
	})

	t.Run("headless-confirm-defaults-no", func(t *testing.T) {
		brXInitStateReset(t)
		t.Setenv("CHROMEBOT_HEADLESS", "1")
		dlg := &brXDialogUI{confirmResult: true}
		dlg.install(t) // headless 优先，fake 不应被调用

		fakeExe := filepath.Join(t.TempDir(), "chrome.exe")
		if err := os.WriteFile(fakeExe, []byte("fake"), 0644); err != nil {
			t.Fatalf("write fake exe: %v", err)
		}
		brXSwap(t, &findChromeFunc, func() (string, error) { return fakeExe, nil })
		startChromeProcessFunc = func(chromePath, windowSize, proxy, userPathArg, device string, port int) (int, error) {
			return os.Getpid(), nil
		}
		t.Cleanup(func() { startChromeProcessFunc = startChromeProcess })

		wd, err := os.Getwd()
		if err != nil {
			t.Fatalf("getwd: %v", err)
		}
		AddLocalRecord(filepath.Join(wd, "profiles", "default"), os.Getpid())

		ChromeInit("", "", "", "", false)
		if got := dlg.count(""); got != 0 {
			t.Fatalf("headless called injected UI %d times", got)
		}
		inst, initialized := getChromeState()
		if initialized || inst != nil {
			t.Fatalf("headless confirm(default no) should abort: initialized=%v inst=%v", initialized, inst)
		}
	})
}

// ---------------------------------------------------------------------------
// 任务4（附加）：DefaultNowTab 重试路径（GetFirstTabWs 首次失败、重试成功）
// ---------------------------------------------------------------------------

func TestBrXDefaultNowTabRetry(t *testing.T) {
	brXInitStateReset(t)
	f := brXStartFake(t)

	old := &ChromeProcess{
		Port:     f.port(t),
		NextID:   brXUniqueIDBase(),
		UserPath: t.TempDir(),
	}
	chromeInstance = old
	isInitialized = true

	// 重试路径中的 ChromeInit 走 fake finder/starter（不查找/启动真实 Chrome）
	fakeExe := filepath.Join(t.TempDir(), "chrome.exe")
	if err := os.WriteFile(fakeExe, []byte("fake"), 0644); err != nil {
		t.Fatalf("write fake exe: %v", err)
	}
	brXSwap(t, &findChromeFunc, func() (string, error) { return fakeExe, nil })
	brXSwap(t, &startChromeProcessFunc, func(chromePath, windowSize, proxy, userPathArg, device string, port int) (int, error) {
		return os.Getpid(), nil
	})

	// 首次失败触发 ChromeInit 重试；重试成功后用 fake CDP 的固定 tab 返回。
	wsURL := f.wsBase + "/devtools/page/t1"
	calls := 0
	brXSwap(t, &getFirstTabWsFunc, func() (string, string, error) {
		calls++
		if calls == 1 {
			return "", "", errors.New("fake first-tab failure")
		}
		return "t1", wsURL, nil
	})

	start := time.Now()
	if !DefaultNowTab(false) {
		t.Fatalf("DefaultNowTab retry path = false")
	}
	if calls != 2 {
		t.Fatalf("getFirstTabWsFunc calls = %d, want 2（1 次失败 + 1 次重试成功）", calls)
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Fatalf("DefaultNowTab retry path took %v", d)
	}

	inst, initialized := getChromeState()
	if !initialized || inst == nil {
		t.Fatalf("retry 后实例为空: initialized=%v inst=%v", initialized, inst)
	}
	if inst.nowTabTargetID() != "t1" {
		t.Fatalf("target = %q, want t1", inst.nowTabTargetID())
	}
	if inst.nowTabSession() != "sess1" {
		t.Fatalf("session = %q", inst.nowTabSession())
	}
}

// ---------------------------------------------------------------------------
// 任务5：ChromeProcess 字段访问器 + 并发压力（-race 不可用时的替代验证）
// ---------------------------------------------------------------------------

func TestBrXStateAccessors(t *testing.T) {
	inst := &ChromeProcess{}
	if inst.browserWS() != nil || inst.nowTabWS() != nil {
		t.Fatalf("zero value accessors should be nil")
	}
	if inst.nowTabSession() != "" || inst.nowTabTargetID() != "" || inst.nowTab() != "" {
		t.Fatalf("zero value string accessors should be empty")
	}
	if inst.closeState() {
		t.Fatalf("zero value closeState should be false")
	}

	dlg := &brXDialogUI{}
	dlg.install(t)

	inst.setNowTabTargetID("t9")
	inst.setNowTab("title9")
	inst.setNowTabSession("sess9")
	inst.setCloseState(true)
	if inst.nowTabTargetID() != "t9" || inst.nowTab() != "title9" ||
		inst.nowTabSession() != "sess9" || !inst.closeState() {
		t.Fatalf("accessor roundtrip failed: %q/%q/%q/%v",
			inst.nowTabTargetID(), inst.nowTab(), inst.nowTabSession(), inst.closeState())
	}
}

func TestBrXRaceStress(t *testing.T) {
	f := brXStartFake(t)
	f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
	inst := brXSetup(t, f, true)
	inst.PID = os.Getpid() // brXSetup 默认 PID=0；GetPID 断言需要真实存活 PID

	dlg := &brXDialogUI{}
	dlg.install(t)

	var wg sync.WaitGroup
	panics := make(chan string, 32)
	errs := make(chan string, 128)

	spawn := func(name string, fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					panics <- fmt.Sprintf("%s: %v", name, r)
				}
			}()
			fn()
		}()
	}

	spawn("AllTab", func() {
		for i := 0; i < 8; i++ {
			tabs, err := GetAllTab()
			if err != nil {
				errs <- fmt.Sprintf("GetAllTab err: %v", err)
				return
			}
			if len(tabs) != 2 {
				errs <- fmt.Sprintf("GetAllTab len=%d, want 2", len(tabs))
				return
			}
		}
	})

	spawn("SelectTab", func() {
		for i := 0; i < 6; i++ {
			SelectTab("t2")
			if got := inst.nowTabTargetID(); got != "t2" {
				errs <- fmt.Sprintf("SelectTab target=%q, want t2", got)
				return
			}
		}
	})

	spawn("SystemInfo", func() {
		for i := 0; i < 8; i++ {
			content, err := CDPSystemInfoGetInfo()
			if err != nil {
				errs <- fmt.Sprintf("CDPSystemInfoGetInfo err: %v", err)
				return
			}
			if !strings.Contains(content, "result") {
				errs <- fmt.Sprintf("CDPSystemInfoGetInfo content=%q", content)
				return
			}
		}
	})

	spawn("SessionPID", func() {
		for i := 0; i < 40; i++ {
			if s := GetNowTabSession(); s != "" && s != "sess1" {
				errs <- fmt.Sprintf("GetNowTabSession=%q", s)
				return
			}
			if pid := GetPID(); pid != os.Getpid() {
				errs <- fmt.Sprintf("GetPID=%d, want %d", pid, os.Getpid())
				return
			}
		}
	})

	spawn("TabInfo", func() {
		for i := 0; i < 10; i++ {
			NowTabInfo()
		}
	})

	spawn("CheckTab", func() {
		for i := 0; i < 6; i++ {
			CheckTab()
		}
	})

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatalf("并发压力测试超时（疑似死锁）")
	}
	close(panics)
	close(errs)

	for p := range panics {
		t.Fatalf("goroutine panic: %s", p)
	}
	for e := range errs {
		t.Fatalf("并发调用返回异常: %s", e)
	}
}
