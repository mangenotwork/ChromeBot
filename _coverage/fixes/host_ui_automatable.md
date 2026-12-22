# host / builtins(system) 弹窗路径自动化测试报告

日期：2026-12-22
范围：`internal/host`（`ui.go` DialogUI seam、`system_box.go`、`dialog_box.go` 的 `ShowCustomDialog`）、`dsl/builtins/system.go`
原则：只新增/修改测试文件，不改生产代码；任何测试都不调用真实 Win32 弹窗。

## 1. 新增/修改的文件

| 文件 | 说明 |
| --- | --- |
| `internal/host/zz_host_ui_test.go`（新增） | 前缀 `uiX`。fake `DialogUI` + 全部 host 侧弹窗封装测试 |
| `dsl/builtins/zz_bi_system_test.go`（新增） | 前缀 `bsSys`。8 个 `sys*` 内置函数测试 |
| `internal/host/zz_host_test.go`（仅改顶部注释） | 把“已知不可自动化区域”改为“可通过 DialogUI 注入测试”，既有测试未删除/未修改 |

fake 实现：记录每次调用（方法、title、message、flags、icon、buttons、window、height），
并可按方法配置返回值/error；`SetDialogUI(fake)` 注入，`defer restore()`（host）或
`t.Cleanup(restore)`（builtins）恢复，测试间互不污染。

## 2. 新增测试覆盖（原先“不可自动化”的路径）

### internal/host（`zz_host_ui_test.go`）

- `TestUiXSystemConfirmBox`：yes / no / error 三路；确认参数透传、调用次数。
- `TestUiXSystemExitBox`：`Exit` 被调用且不终止进程；error 透传。
- `TestUiXMessageBox`：返回值 + flags 透传（`MB_YESNO|MB_ICONQUESTION`）；error 分支。
- `TestUiXTipBox`：省略 `iconType` 时默认 `MB_ICONINFORMATION` 且不再 panic（原下标越界 bug）；
  显式 icon、显式 icon=0、error 分支。
- `TestUiXPredefinedTipBoxes`：`InfoTipBox/WarningTipBox/ErrorTipBox/SuccessTipBox`
  的标题与图标（信息 0x40 / 警告 0x30 / 错误 0x10 / 成功 0x40）以及返回值透传。
- `TestUiXShowCustomDialog`：buttons/window/height 透传、返回 key、返回 0（关闭）、
  nil buttons 不 panic、error 分支、不修改调用方 map。
- `TestUiXThreeButtonDialogShow`：`MB_YESNOCANCEL`（IDYES/IDNO/IDCANCEL）、
  `MB_ABORTRETRYIGNORE`（IDABORT/IDRETRY/IDIGNORE）、`MB_CANCELTRYCONTINUE`
  （IDCANCEL/IDTRYAGAIN/IDCONTINUE）→ ButtonFirst/Second/Third；未知按钮 ID → ButtonCancel；
  MessageBox error → ButtonCancel + error；DefaultButton 1/2/3 与非法 0 的 flags 映射；
  `Show()` 消息体包含三个按钮文本。
- `TestUiXSetDialogUIRestore`：默认实现类型断言（不调用）；嵌套 Set/restore；`SetDialogUI(nil)`
  恢复默认；restore 可重复调用。
- `TestUiXCurrentDialogUIConcurrentRead`：16 读 goroutine × 200 次 + 单写者交替注入/恢复，
  断言不出现 nil、不出现未知实现、30s 内完成（RWMutex 逻辑安全）。
- `TestUiXHeadlessDefaults`：`t.Setenv("CHROMEBOT_HEADLESS","1")`；fake 故意配置相反值，
  断言 Confirm=false、Exit=nil、MessageBox=IDOK、Tip=true（含四种预定义 Tip）、
  ShowCustom=0，且 fake 调用次数为 0、不阻塞。
- `TestUiXHeadlessEnvGating`：只有精确 `"1"` 才 headless；`""`/`"0"`/`"true"`/`"2"`/`" 1"`
  仍使用注入 fake；清空后立即回到注入实现（不残留 headless 状态）。
- `TestUiXDialogUITypesImplementInterface`：`win32DialogUI`/`headlessDialogUI`/fake 均满足 `DialogUI`。

### dsl/builtins（`zz_bi_system_test.go`）

- `TestBsSysConfirmBox`：true/false/error；参数校验（缺参/单参/三参/title 类型/msg 类型/nil），
  且校验失败不触达 DialogUI。
- `TestBsSysDialogBox`：buttons 校验与 map[int]string 转换（含乱序多 key）、window/height 透传、
  返回 key、返回 0、fake error 被吞掉（既有行为：打印错误但仍返回 `result, nil`）、
  全部 9 类参数校验分支。
- `TestBsSysExitBox`：fake Exit 被调用、进程不退出（能走到后续断言即证）、error 被吞掉、
  多余参数被忽略（实现不校验参数个数）。
- `TestBsSysTipFunctions`：4 个 Tip 函数的标题/图标/消息与 fake 调用、Tip 返回值被丢弃、
  每个函数 3 类参数校验。
- `TestBsSysBoxTest`：fake MessageBox 返回 IDABORT/IDRETRY/IDIGNORE → 按钮1/2/3（由捕获的标准输出
  “用户选择了备份方式: 按钮N”验证）、未知 ID → 按钮0；flags =
  `MB_ABORTRETRYIGNORE|MB_ICONQUESTION|MB_DEFBUTTON1`；消息含三个备份按钮；error 分支只打印错误。
- `TestBsSysRegistrationLinks`：`RegisterBuiltins` + `interp.Global().GetFunc` 各调用 8 个 `sys*`
  一次，断言 fake 调用计数 Confirm=1/ShowCustom=1/Exit=1/Tip=4/MessageBox=1。
- `TestBsSysDoesNotCallWin32Default`：断言当前实现是注入 fake（headless 外部环境下 skip）。
- 设置 `interpreter.IsREPL=true`（`bsSysNewInterp`）避免错误路径 `os.Exit` 杀死测试进程。

## 3. 仍无法自动化项

| 项 | 原因 |
| --- | --- |
| `dialog_box.go` 的 `wndProc`（窗口过程） | 处理 `WM_CREATE/WM_COMMAND/WM_CLOSE/WM_DESTROY/WM_DPICHANGED/WM_CTLCOLOR*`，依赖真实 HWND、按钮控件与绘制。只能在有交互式桌面会话的 Windows 上真实验证；在 CI/无桌面会话中创建窗口要么失败要么无人点击。本仓库测试禁止真实弹窗，故保持 0% 覆盖。 |
| `dialog_box.go` 的消息循环（`GetMessageW`/`TranslateMessage`/`DispatchMessageW`） | 阻塞等待窗口消息，必须有人真的点按钮；无法在无桌面会话的自动化测试中推进。 |
| `registerWindowClass` / `showCustomDialogWin32` | 调 `CreateWindowExW`、注册窗口类并跑消息循环，同上，需要桌面会话。 |
| `confirmBoxWin32` / `exitBoxWin32` / `messageBoxWin32` / `tipBoxWin32` 与 `win32DialogUI` 的 5 个方法 | 直接调用 `MessageBoxW`，会弹真实模态框并阻塞；按要求禁止调用，保持 0%。其中 `exitBoxWin32` 的“是”还会 `os.Exit(0)`/发 SIGTERM，不能进入测试进程。 |

结论：`DialogUI` seam 已覆盖所有调用方逻辑（参数、默认值、返回值映射、headless 分支、注入/恢复、
并发读），剩下的是 Win32 内核层窗口生命期，属于“需要桌面会话的集成/E2E”范畴，不能也不应用单元测试覆盖。

## 4. 覆盖率前后对比

命令：

```powershell
$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'; go test ./internal/host ./dsl/builtins -p 1 -parallel 2 -timeout 180s -count=1 -coverprofile=...
```

| 包 | 前 | 后 | 变化 |
| --- | --- | --- | --- |
| `ChromeBot/internal/host` | 50.8% | **61.5%** | +10.7 |
| `ChromeBot/dsl/builtins` | 79.5% | **80.6%** | +1.1 |
| 两包合并（profile total） | 75.1% | **77.9%** | +2.8 |

逐函数（前 → 后）：

| 函数 | 前 | 后 |
| --- | --- | --- |
| `internal/host` `SystemConfirmBox` / `SystemExitBox` / `MessageBox` / `TipBox` | 0% | 100% |
| `InfoTipBox` / `WarningTipBox` / `ErrorTipBox` / `SuccessTipBox` | 0% | 100% |
| `ThreeButtonDialog.Show` | 0% | 100% |
| `ShowCustomDialog`（seam 入口） | 0% | 100% |
| `ui.go` `CurrentDialogUI` / `SetDialogUI` / `IsHeadless` / headless 5 方法 | 0% | 100% |
| `ui.go` `win32DialogUI` 5 方法 | 0% | 0%（禁止调用真实弹窗） |
| `dsl/builtins/system.go` 全部 8 个 `sys*` | 0–80.6% | 100% |

profile：`_coverage/fixes/baseline_host.out`（改前）、`_coverage/fixes/host_ui_after.out`（改后）。

## 5. 验证结果

- 要求命令全绿：

```text
ok  ChromeBot/internal/host    0.809s
ok  ChromeBot/dsl/builtins     4.325s
```

- `go vet ./internal/host ./dsl/builtins`：`dsl/builtins` 干净；`internal/host` 仅 2 条既有告警
  （`dialog_box.go:385/387: possible misuse of unsafe.Pointer`），属允许保留项。
- `gofmt -l`：无输出（三个文件均已格式化）。
- 未运行 `go test ./...`，未修改其它包，未设置持久化 `CHROMEBOT_HEADLESS`（仅测试内 `t.Setenv`，
  由 testing 自动恢复）。

## 6. `-race` 不可用

```
CGO_ENABLED=1 go test -race ./internal/host ...
cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in %PATH%
FAIL ChromeBot/internal/host [build failed]
```

本机 `go env CGO_ENABLED=0` 且 PATH 无 gcc，`-race` 需 cgo 编译器，故无法执行。
并发 `CurrentDialogUI` 用 16×200 读 + 单写者交替注入/恢复做逻辑安全验证（无 nil、无未知类型、无死锁）；
真正的数据竞争仍需在具备 gcc 的机器上补跑 `go test -race ./internal/host -run TestUiX`。

## 7. 附带发现（未改生产代码）

1. `sysDialogBox` 在 `host.ShowCustomDialog` 返回 error 时只打印，仍返回 `(result, nil)`；
   测试按现状锁定该行为，若调用方需要感知失败，建议后续单独修正（未在本次范围内改动）。
2. `sysBoxTest` 同样吞掉 `Show()` 的 error 且丢弃三按钮结果（只打印），属于可改进点。
3. `SetDialogUI` 的 `restore` 捕获的是“设置时”的前值；并发嵌套使用可能恢复出非预期的中间实现，
   但单测/常规 defer 用法下行为正确，且全程持锁、无 nil。未发现 seam 功能缺陷。
