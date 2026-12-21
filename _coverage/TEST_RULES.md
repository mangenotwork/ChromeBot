# ChromeBot 全量测试改造规则（所有测试 Agent 必读）

## 0. 总目标
为 ChromeBot（Go 1.22 模块，GOOS=windows）补齐白盒单元测试，把核心业务代码的语句覆盖率尽可能逼近 100%，并记录发现的缺陷。**只测试，不修产品代码。**

## 1. 绝对禁止（违反即视为失败）
1. **禁止修改任何非测试的 `.go` 生产文件**（包括 `cmd/`、`browser/`、`dsl/`、`global/`、`helper/`、`internal/`、`runner/`、`utils/` 下的源码）。
2. **禁止修改 `go.mod`、`go.sum`**；不要引入新依赖。
3. 禁止修改仓库里**已存在的** `*_test.go`（`dsl/ast/ast_test.go`、`dsl/lexer/lexer_test.go`、`dsl/parser/parser_test.go`、`dsl/interpreter/interpreter_test.go`、`utils/*_test.go`、`browser/chrome_demo_test.go`）。已存在的测试里有已确认失败/会 `os.Exit` 的用例，保留原样并在缺陷报告中说明；你新增的测试文件必须全部通过。
4. 禁止真实启动 Chrome、禁止访问真实互联网（只能用 `net/http/httptest`、`127.0.0.1`、临时目录、进程内 fake server）。
5. 禁止调用会弹窗/阻塞的 UI：`host.SystemConfirmBox`、`host.MessageBox`、`host.TipBox`、`host.ThreeButtonDialog.Show`、`host.SystemExitBox`、`dsl/builtins` 的 `sys*`（`sys_box_test` 等）。只能测它们的参数校验/纯逻辑分支，或直接跳过并在缺陷报告中写明「无法自动化」。
6. 禁止在测试里触发已知会杀进程的路径（除非用安全方式隔离，见 §4）：`os.Exit`、`log.Fatal`。
7. 禁止 `t.Parallel()` 修改包级全局状态的用例；禁止跨包并发写全局单例。
8. 禁止把测试数据写到仓库根目录/`profiles/` 等真实路径；一律 `t.TempDir()`。
9. 禁止 `time.Sleep` 超过 200ms 的等待（超时用例可用可控 fake 缩短等待）。
10. 禁止伪造「通过」：不得用 `t.Skip` 掩盖本可测试的代码；不得写空断言、`if true`、只 `Print` 不断言。

## 2. 测试文件命名与符号隔离（同包多 Agent 关键）
- 文件名：`<前缀>_<主题>_test.go`，前缀见任务分派（避免与他人重名）。
- 同包内**所有新增包级变量/函数/类型必须带你的唯一前缀**（如 `lexXxx`、`bxcdpXxx`），否则会与别人的测试文件符号冲突导致编译失败。
- 不要定义 `TestMain`（已有/多人共享），除非任务明确要求且你独占该包。
- 测试函数名建议 `Test<前缀><主题>`。

## 3. 测试写法要求
- 表驱动优先；每个导出函数至少：正常路径 + 至少 2 个边界/错误路径（能触发的分支）。
- 断言必须真实：`want != got` 时报 `t.Fatalf`，并打印输入、期望、实际。
- 对返回 `(value, error)` 的函数，分别覆盖 `err == nil` 与 `err != nil`（含空参数、类型错误、非法值）。
- 对写文件/写 Excel/写日志的测试，用 `t.TempDir()`，并在 `t.Cleanup` 恢复全局变量（`utils.IsDebug`、`utils.RunMode`、`utils.SigChan`、`global` 配置、`interpreter.IsREPL`、`interpreter.Const`、`browser` 包全局等）。
- 对依赖当前时间的断言，使用宽松上下界（±N 秒），不要断言精确秒级相等。
- 编码/本地化断言选择稳定值（如 MD5 固定串、base64 固定串）。
- 每个测试文件 `gofmt -w` 通过；`go vet` 新增文件不得引入新的 vet 错误。

## 4. 特殊：会 `os.Exit` / 阻塞的代码怎么测
- 本项目大量库函数在错误分支直接 `os.Exit(0)`（`dsl/interpreter`、`browser`、`internal`）。测试进程里调用会让 `go test` 直接 panic 退出。
  - 优先方案：调用前设置可规避的全局开关（如 `interpreter.IsREPL = true`），测完恢复。
  - 次选：用「子进程辅助模式」：`if os.Getenv("CHROMEBOT_TEST_SUBPROCESS") == "1" { <触发 os.Exit 的调用>; return }`，父测试用 `exec.Command(os.Args[0], "-test.run=TestXxx")` 断言退出码。仅对关键缺陷路径使用，且必须设置超时。
  - 兜底：跳过并记录缺陷，写明「该分支会终止进程，无法在当前测试框架内覆盖」。
- 会阻塞等待 UI/键盘/网络的函数同理：用子进程 + 超时，或跳过并记录。

## 5. 覆盖率采集（powershell）
单包：
```
go test ./<pkg> -count=1 -covermode=count -coverprofile=$env:TEMP\cb_<pkg>.cover
go tool cover -func=$env:TEMP\cb_<pkg>.cover | Select-Object -Last 5
```
查看未覆盖语句：
```
go tool cover -html=$env:TEMP\cb_<pkg>.cover -o $env:TEMP\cb_<pkg>.html
```
（也可写脚本解析 coverprofile：每行格式 `file:startLine.startCol,endLine.endCol numStmts count`，按文件汇总 `numStmts`。）

要求：
- 目标包语句覆盖率 ≥ 90%（若包内存在无法自动化的 UI/网络/进程代码，先尽量测，剩下的在报告中逐条说明原因）。
- 交付前必须 `go test ./<pkg> -count=1` 全绿（既有测试文件造成的失败除外，需在报告里注明是既有用例）。
- 报告新增测试的覆盖率：改造前 vs 改造后（数字来自 `go test -cover` 输出）。

## 5.1 内存与稳定性硬性要求（已发生一次 OOM，必须遵守）
- 所有 `go test` 命令前先设置：`$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'`；并始终加 `-p 1 -parallel 2 -timeout 180s`。
- **禁止**：`-race`、`-coverpkg=./...`、`go test ./...`、同时跑多个包、并发启动多个 `go test` 进程、生成超大测试数据（单用例内存 < 100MB）。
- 浏览器包编译很重：同一时间只允许一个进程执行 `go test ./browser`，不要反复全量编译。
- 测试里禁止无限循环/无界增长切片/深递归（如 1000 层嵌套）；解析器/解释器的异常输入用例必须用 `-run` 单测 + 超时。
- 发现进程卡住立即终止，缩小用例范围，不要等待。

## 5.2 文件编码（已发生一次乱码事故，必须遵守）
- 写测试文件**必须使用 `write` 工具**（UTF-8），禁止用 PowerShell `Set-Content`/`Out-File`/`>` 改写含中文的文件（会变 GBK 乱码，导致断言数据错误）。
- 测试数据里的中文若无法确认编码，改用 `"\u4e2d\u6587"` 形式的转义字面量。

## 6. 缺陷记录（重要交付物）
每个 Agent 在 `_coverage/findings/<前缀>.md` 追加条目，格式：

```markdown
## [P1] 标题一句话
- 位置: `dsl/interpreter/interpreter.go:337-340`
- 现象: 未定义变量时打印错误后直接 os.Exit(0)，退出码 0，调用方无法感知失败
- 证据: `TestXxx` 复现；或 `go test` 输出片段
- 影响: 库模式无法被嵌入；脚本错误被当成成功；测试进程被杀
- 建议: （只写建议，不改代码）
```

等级：P0=崩溃/数据损坏/安全问题；P1=主要功能错误或进程被杀；P2=边界错误/错误处理缺失/资源泄漏；P3=文档与实现不符/可维护性。
每条必须能定位到 `文件:行`，并给出可复现输入或测试名。

## 7. 最终汇报（发给 lead 的文本，简短）
1. 新增/修改了哪些测试文件（相对路径列表）；
2. 覆盖率：包名 前→后（语句 %），未覆盖文件与原因（逐条）；
3. 发现缺陷：按 P0/P1/P2/P3 计数 + 每条一行摘要（完整内容写入 findings 文件）；
4. 未能覆盖的区域与原因（如真实 Chrome、弹窗、真实网络）；
5. 是否存在既有测试失败（保留未改）。
