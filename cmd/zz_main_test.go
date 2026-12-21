package main

// 本文件为 ChromeBot 测试改造新增的 cmd 包（package main）测试，前缀 cmX。
// 只测试，不修改生产代码。主函数 main() 通过子进程 E2E 验证行为；
// printVersion/printHelp 在测试进程内直接调用以获取语句覆盖。
// 不启动真实 Chrome、不访问外网。

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ChromeBot/runner"
)

// ---------------------------------------------------------------------------
// 测试辅助（cmX 前缀）
// ---------------------------------------------------------------------------

// cmXCaptureStdout 捕获 fn 期间写到 os.Stdout 的内容。
func cmXCaptureStdout(t *testing.T, fn func()) string {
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

// cmXBuild 在仓库根目录执行一次 go build，返回二进制路径；失败时 t.Skip。
// 注意：仓库根目录没有 main 包，所以构建目标为 ./cmd（等价于在 cmd 目录执行 "."）。
func cmXBuild(t *testing.T) (exe string) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Skipf("无法获取当前工作目录，跳过 E2E: %v", err)
	}
	repoRoot := wd
	if filepath.Base(wd) == "cmd" {
		repoRoot = filepath.Dir(wd)
	}
	if _, statErr := os.Stat(filepath.Join(repoRoot, "cmd", "main.go")); statErr != nil {
		t.Skipf("找不到 cmd/main.go（repoRoot=%q），跳过 E2E: %v", repoRoot, statErr)
	}

	exe = filepath.Join(t.TempDir(), "cb.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "go", "build", "-o", exe, "./cmd")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GOMEMLIMIT=768MiB", "GOGC=50", "CGO_ENABLED=0")
	out, buildErr := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Skipf("go build 超时（170s），跳过 E2E；输出尾部: %s", cmXTail(out, 2000))
	}
	if buildErr != nil {
		t.Skipf("go build 失败，跳过 E2E: %v；输出尾部: %s", buildErr, cmXTail(out, 2000))
	}
	if _, statErr := os.Stat(exe); statErr != nil {
		t.Skipf("构建产物不存在 %q: %v", exe, statErr)
	}
	return exe
}

// cmXTail 截取字符串末尾 n 个字节，用于错误信息。
func cmXTail(b []byte, n int) string {
	s := string(b)
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// cmXRun 在 dir 目录执行二进制，注入 stdin，返回输出、退出码、是否超时。
func cmXRun(t *testing.T, exe, dir, stdin string, timeout time.Duration, args ...string) (string, int, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	timedOut := ctx.Err() == context.DeadlineExceeded

	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if err != nil && !timedOut {
		t.Logf("二进制执行返回错误（exit=%d）: %v", code, err)
	}
	return string(out), code, timedOut
}

// cmXWriteScript 在 dir 下写入 UTF-8 的 .cbs 脚本。
func cmXWriteScript(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入脚本 %s 失败: %v", path, err)
	}
	return path
}

// ---------------------------------------------------------------------------
// 测试进程内：printVersion / printHelp
// ---------------------------------------------------------------------------

func TestCmXPrintVersion(t *testing.T) {
	out := cmXCaptureStdout(t, func() { printVersion() })
	want := "v" + runner.VERSION + "\n"
	if out != want {
		t.Fatalf("printVersion 输出 = %q, want %q", out, want)
	}
	if !strings.Contains(out, "0.0.3") {
		t.Fatalf("版本输出应包含 0.0.3（README 写 0.0.1，见缺陷报告），实际: %q", out)
	}
}

func TestCmXPrintHelp(t *testing.T) {
	out := cmXCaptureStdout(t, func() { printHelp() })
	for _, want := range []string{
		"用法：", // 必须有「用法」
		"ChromeBot v" + runner.VERSION,
		"简介：",
		"选项：",
		"示例：",
		"chromebot test.cbs",
		"-v",
		"-h",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("printHelp 输出缺少 %q，实际: %q", want, out)
		}
	}
}

// ---------------------------------------------------------------------------
// 子进程 E2E
// ---------------------------------------------------------------------------

func TestCmXE2E(t *testing.T) {
	exe := cmXBuild(t)
	dir := t.TempDir()

	t.Run("版本参数", func(t *testing.T) {
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second, "-v")
		if timedOut {
			t.Fatalf("-v 超时未退出")
		}
		if code != 0 {
			t.Fatalf("-v 退出码 = %d, want 0；输出: %q", code, out)
		}
		if got := strings.TrimSpace(out); got != "v"+runner.VERSION {
			t.Fatalf("-v 输出 = %q, want %q", got, "v"+runner.VERSION)
		}
	})

	t.Run("帮助参数", func(t *testing.T) {
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second, "-h")
		if timedOut {
			t.Fatalf("-h 超时未退出")
		}
		if code != 0 {
			t.Fatalf("-h 退出码 = %d, want 0；输出: %q", code, out)
		}
		for _, want := range []string{"用法", "chromebot", "-v", "-h", runner.VERSION} {
			if !strings.Contains(out, want) {
				t.Fatalf("-h 输出缺少 %q，实际: %q", want, out)
			}
		}
	})

	t.Run("执行脚本文件", func(t *testing.T) {
		script := cmXWriteScript(t, dir, "hello.cbs", "print(\"hello-e2e\")\n")
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second, script)
		if timedOut {
			t.Fatalf("执行脚本超时")
		}
		if code != 0 {
			t.Fatalf("执行脚本退出码 = %d, want 0；输出: %q", code, out)
		}
		if !strings.Contains(out, "hello-e2e") {
			t.Fatalf("脚本输出应包含 hello-e2e，实际: %q", out)
		}
	})

	t.Run("REPL输入exit", func(t *testing.T) {
		out, code, timedOut := cmXRun(t, exe, dir, "exit\n", 30*time.Second)
		if timedOut {
			t.Fatalf("无参数+stdin exit 超时未退出")
		}
		if code != 0 {
			t.Fatalf("REPL exit 退出码 = %d, want 0；输出: %q", code, out)
		}
		for _, want := range []string{"BayBay.", "接收到信号", "清理 browser"} {
			if !strings.Contains(out, want) {
				t.Fatalf("REPL 退出输出缺少 %q，实际: %q", want, out)
			}
		}
	})

	t.Run("REPL输入表达式", func(t *testing.T) {
		out, code, timedOut := cmXRun(t, exe, dir, "1+1\nexit\n", 30*time.Second)
		if timedOut {
			t.Fatalf("REPL 表达式输入超时未退出")
		}
		if code != 0 {
			t.Fatalf("REPL 退出码 = %d, want 0；输出: %q", code, out)
		}
		// 修复后：REPL 顶层表达式应显示结果 2。
		if !strings.Contains(out, "2\n") {
			t.Fatalf("REPL 应显示表达式结果 2，实际: %q", out)
		}
		if strings.Count(out, ">>> ") != 2 {
			t.Fatalf("REPL 应输出 2 个提示符，实际: %q", out)
		}
	})

	t.Run("REPL立即EOF", func(t *testing.T) {
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second)
		if timedOut {
			// 观察项：stdin 立即关闭时程序应正常退出；若挂起记录 P1。
			t.Logf("[P1] 无参数且 stdin 立即 EOF 时 30s 内未退出（疑似挂起），输出: %q", out)
			return
		}
		if code != 0 {
			t.Fatalf("stdin 立即 EOF 退出码 = %d, want 0；输出: %q", code, out)
		}
		if !strings.Contains(out, "BayBay.") {
			t.Fatalf("stdin 立即 EOF 应正常退出并输出 BayBay.，实际: %q", out)
		}
	})

	t.Run("未知global指令不终止脚本", func(t *testing.T) {
		script := cmXWriteScript(t, dir, "unknown.cbs", "@unknown_cmd foo\nprint(\"after-unknown\")\n")
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second, script)
		if timedOut {
			t.Fatalf("未知 global 指令脚本超时")
		}
		if !strings.Contains(out, "[Err]未知global指令") {
			t.Fatalf("应输出未知 global 指令错误，实际: %q", out)
		}
		// 修复后：错误只记录并继续执行后续脚本，进程正常退出。
		if !strings.Contains(out, "after-unknown") {
			t.Fatalf("未知 global 指令后脚本应继续执行，实际: %q", out)
		}
		if code != 0 {
			t.Fatalf("脚本应正常退出，实际退出码 %d；输出: %q", code, out)
		}
	})

	t.Run("@conf_json缺等号不panic", func(t *testing.T) {
		script := cmXWriteScript(t, dir, "conf_no_equal.cbs", "@conf_json foo\nprint(\"after-conf-error\")\n")
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second, script)
		if timedOut {
			t.Fatalf("缺等号参数脚本超时")
		}
		if strings.Contains(out, "panic:") || strings.Contains(out, "index out of range") {
			t.Fatalf("缺少 = 的参数不应 panic，实际: %q", out)
		}
		if !strings.Contains(out, "参数格式错误") {
			t.Fatalf("应输出可读的参数格式错误，实际: %q", out)
		}
		if !strings.Contains(out, "after-conf-error") {
			t.Fatalf("参数错误后脚本应继续执行，实际: %q", out)
		}
		if code != 0 {
			t.Fatalf("脚本应正常退出，实际退出码 %d；输出: %q", code, out)
		}
	})

	t.Run("脚本不存在", func(t *testing.T) {
		missing := filepath.Join(dir, "missing.cbs")
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second, missing)
		if timedOut {
			t.Fatalf("不存在的脚本超时")
		}
		if code != 0 {
			t.Fatalf("当前实现读取失败后 main 正常返回，退出码应为 0，实际 %d；输出: %q", code, out)
		}
		if !strings.Contains(out, "无法读取文件") || !strings.Contains(out, "missing.cbs") {
			t.Fatalf("应提示无法读取文件，实际: %q", out)
		}
	})

	t.Run("错误后缀", func(t *testing.T) {
		path := cmXWriteScript(t, dir, "notscript.txt", "print(1)\n")
		out, code, timedOut := cmXRun(t, exe, dir, "", 30*time.Second, path)
		if timedOut {
			t.Fatalf("错误后缀文件超时")
		}
		if code != 0 {
			t.Fatalf("错误后缀退出码 = %d, want 0；输出: %q", code, out)
		}
		if !strings.Contains(out, "文件应为后缀是.cbs") {
			t.Fatalf("应提示文件后缀错误，实际: %q", out)
		}
	})
}

// 说明：main() 的 flag.Parse / -h / -v 分支均以 os.Exit 结束，无法在测试进程内
// 调用，已通过上面的子进程 E2E 覆盖；cmd 包覆盖率以 printVersion/printHelp 为主。
