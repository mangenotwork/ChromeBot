# global / runner / cmd P0/P1 修复报告

> 负责人：global-runner-fixes。范围：`global`、`runner`、`cmd` 三个包的生产代码与 `zz_*` 测试，
> 未改动其他包的生产代码。修复依据：`_coverage/findings/global_runner.md`。

## 修复环境与验证命令

- Windows，工作目录 `D:\go\src\github.com\mangenotwork\ChromeBot`。
- 所有命令均带 `$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'`，未执行 `go test ./...`。

```powershell
$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'
go test ./global -p 1 -parallel 2 -timeout 180s   # ok  ChromeBot/global  0.717s
go test ./runner -p 1 -parallel 2 -timeout 180s   # ok  ChromeBot/runner  2.232s
go test ./cmd    -p 1 -parallel 2 -timeout 180s   # ok  ChromeBot/cmd     3.983s
go vet ./global ./runner ./cmd                    # 无输出（无告警）
gofmt -l global/conf.go global/base.go global/zz_global_test.go \
         runner/global_analysis.go runner/runScript.go runner/runREPL.go \
         runner/zz_runner_test.go cmd/zz_main_test.go   # 无输出
```

> 注：`gofmt -l cmd` 仍会列出 `cmd/main.go`，这是仓库原有的 CRLF 换行导致的既有现象，
> 本次未修改该文件，避免产生无关的整文件换行 diff。

## 逐条修复说明

### 1. [P0] `@conf_json foo`（缺 `=`）index out of range panic

- 位置：`runner/global_analysis.go`。
- 修复：新增 `parseConfDirectiveArgs`，对 `@conf_json/@conf_yaml/@conf_ini` 的每个参数做
  `strings.SplitN(arg, "=", 2)` 长度与空键校验；不合法时返回可读错误
  `@conf_json参数格式错误："foo"，应为 key=value（例如 path="conf.json" as=conf）`，
  由 `globalAnalysis` 打印后返回，不再发生数组越界。
- 同时校验 `path`/`as` 缺失或为空、`@cron` 缺参、`@network_check` 缺参/非法参数。
- 测试：
  - `TestRnXGlobalAnalysisConfArgNoEqual`（进程内，直接调用 `globalAnalysis`，断言返回 error、
    输出包含参数格式错误/缺少 path/缺少 as/@cron 缺参，且不 panic）。
  - `TestCmXE2E/@conf_json缺等号不panic`（真实二进制：无 `panic:`/`index out of range`，
    打印可读错误并继续执行后续 `print`，退出码 0）。

### 2. [P1] 配置文件读取/解析失败 `os.Exit(0)` → 返回 error

- 位置：`global/conf.go`。
- 修复：签名改为
  - `func ReadJsonToConf(path, as string) error`
  - `func ReadYamlToConf(path, as string) error`
  - `func ReadINIToConf(path, as string) error`
  读取失败、JSON/YAML 解析失败、INI 加载失败均返回 `fmt.Errorf`（含路径），删除全部
  `os.Exit(0)`；重复 `as` 仍按原 P3 行为打印告警并返回 `nil`（本任务不修 P3）。
- 调用点：`runner/global_analysis.go` 三个分支改为接收 error 并打印
  `[Err]@conf_xxx: <原因>`，随后返回错误继续脚本；该文件外无其他调用点（已全仓 grep 确认）。
- 测试：
  - `TestGlXReadConfErrors`：JSON/YAML 文件不存在、JSON/YAML 语法错误、INI 文件不存在均返回
    error，且不写入全局常量、不退出进程。
  - 原有 `TestGlXReadJsonToConf/TestGlXReadYamlToConf/TestGlXReadINIToConf` 更新为校验 error 返回值为 nil。

### 3. [P1] 未知/缺参 `@global` 指令 `os.Exit(0)` → 打印错误并返回

- 位置：`runner/global_analysis.go`。
- 修复：`globalAnalysis` 签名改为 `func(string) error`；未知指令、缺参、参数非法统一
  “打印 `[Err]...` / `[Wrong]...` + 返回 error”，删除全部 `os.Exit(0)`。
  `globalAnalysisScript` 记录返回的 error（`utils.Debug`），仍把该行改为 `#` 注释，
  因此脚本剩余行继续执行；`globalAnalysisLine`（REPL）保持“只告警不改行为”的原逻辑。
- 测试：
  - `TestRnXGlobalAnalysisUnknownCommand`（进程内，断言 error + 输出，不再需要子进程断言 exit）。
  - `TestRnXGlobalAnalysisScriptContinuesAfterErrors`（未知指令/缺等号/配置文件不存在后，
    返回脚本仍保留 `print("after-errors")`，输出含三类错误）。
  - `TestCmXE2E/未知global指令不终止脚本`（真实二进制输出错误后继续执行 `after-unknown`，退出码 0）。

### 4. [P1] `runScript` 的 `@cron` 分支 `select{}` 永久阻塞 + 闭包共享 interp

- 位置：`runner/runScript.go`。
- 修复：
  - `c.Start()` 前 `signal.Notify(utils.SigChan, SIGINT, SIGTERM)`，启动后打印提示；
    阻塞改为 `sig := <-utils.SigChan`，收到后 `c.Stop()` 并等待 `stopCtx.Done()`
    （最多等 5s，避免任务卡死时无法退出），之后正常返回；`defer signal.Stop(...)`。
  - cron 闭包不再复用外层 `interp`：每次触发新建 `interpreter.NewInterpreter()` +
    `builtins.RegisterBuiltins(interp)`，消除并发共享解释器上下文的风险；同时 `c.Entries()`
    取值前判空，去掉 `entries[0]` 越界隐患。
  - 非 cron 分支保持原样（未改动逻辑）。
- 测试：`TestRnXRunScriptCronStopsOnSignal`：goroutine 内执行 `@cron` 脚本，等待 2s 确认仍在
  运行，向 `utils.SigChan` 发送 `SIGTERM`，断言 10s 内返回且输出包含“添加任务成功 /
  已启动 / 接收到信号 / 已停止”；若期间 cron 触发，会执行脚本并输出 `cron-tick`（独立解释器路径）。
  用例不使用永久等待，整体约 2s。

### 5. [P1] REPL 顶层表达式（`1+1`）不显示结果

- 位置：`runner/runREPL.go`。
- 修复：
  - `executeCode`：若输入判定为表达式且 AST 最后一条是 `*ast.ExpressionStmt`，把该语句改写为
    `__chromebot_repl_last_result__ = <expr>` 的赋值语句后调用 `Interpret`，再从
    `interp.Global().GetVar(...)` 读回值并 `printResult`。这样既拿到真实值，又不会像
    `return` 那样污染解释器的 `hasReturn` 状态，且沿用同一个解释器上下文（变量可延续）。
  - `isExpression`：语句关键字表去掉尾空格，改为“关键字 + 边界字符（空白/`(`/`;`）”判断；
    赋值判定改为跳过 `==`/`!=`/`<=`/`>=` 且忽略引号内 `=`，修复 `a != 1` 被误判为赋值的问题。
  - `printResult` 保持原有格式化；`executeCode` 对 `Interpret` 返回的 error 只打印
    “执行错误: ...”，不退出；解析错误只打印并不退出。
  - `exit`/`quit`/`:q` 与 Ctrl+C 路径未改动（仍由 `shouldExit` 与 `sigChan` 处理）。
- 测试：
  - `TestRnXExecuteCode`：`1+1 → 2`、`"abc" → "abc"`、列表/字典/浮点/布尔表达式均输出；
    新增“表达式沿用已有变量”（`var a = 5` 后 `a * 3 → 15`）。
  - `TestRnXIsExpression`：`break/continue/while/func`（含尾空格）判为非表达式；
    `x != 1`/`x >= 1`/`"a=b"` 判为表达式；`x += 1` 判为赋值。
  - `TestRnXRunREPLBasic`（`1+1` 输出 2、2 个提示符、BayBay.、发送 SIGTERM）与
    `TestRnXRunREPLExpressionKeepsVariables`（`var x = 6` 后 `x * 7 → 42`）。
  - `TestCmXE2E/REPL输入表达式`：真实二进制输出 2。

### 6. [P1] `NetworkCheckImplement` 空实现 → 最小真实 TCP 探测

- 位置：`global/base.go`。
- 修复：新增 `networkCheckAddr` 解析参数（支持空参默认 `127.0.0.1:80`、host、host:port、
  URL/协议前缀、IPv6 字面量与 `[::1]:port`，缺省端口 80，去除引号）；
  `net.DialTimeout("tcp", addr, 2*time.Second)`，成功打印“网络连接正常 addr”，
  失败打印“网络连接异常 addr：err”，均只打印并返回、不退出进程；仅对用户给定的地址探测，
  不做外网扫描（测试全部使用 loopback 地址）。
- 测试：`TestGlXNetworkCheckImplement`（127.0.0.1 探测、断言出现真实探测结论与 `127.0.0.1:80`；
  空参数默认地址）与 `TestGlXNetworkCheckAddr`（地址规范化表驱动）。

### 7. [P1/P3] `ChromeCheckImplement` 失败仍 `os.Exit(0)`

- 位置：`global/base.go`。
- 修复：删除 `os.Exit(0)`，`FindChrome` 失败时打印可读错误（含具体错误）后 `return`；
  函数签名保持不变（无返回值）。调用方 `@chrome_check` 后续脚本可继续执行。
- 覆盖说明：`browser.FindChrome` 在 Windows 会触发 PowerShell/WMI 查询，按约束禁止在测试中
  调用，因此本函数无自动化用例（与 findings 的“无法自动化覆盖”一致）。

### 8. 测试文件更新

- `global/zz_global_test.go`：适配 error 签名；新增 `TestGlXReadConfErrors`、
  `TestGlXNetworkCheckImplement` 真实探测断言、`TestGlXNetworkCheckAddr`；更新注释。
- `runner/zz_runner_test.go`：删除依赖“os.Exit/panic”的子进程断言，改为进程内错误返回断言；
  新增错误不终止脚本、cron 信号退出、REPL 表达式/变量延续、isExpression/executeCode 新期望；
  网络检查参数改用 loopback（`127.0.0.2/127.0.0.3`）避免访问非本机地址。
- `cmd/zz_main_test.go`：`REPL输入表达式` 改为断言显示 2；原“未知指令退出码为 0”改为
  “不终止脚本 + 继续执行”；新增 `@conf_json缺等号不panic` E2E。
- `cmd` E2E 全部通过（版本/帮助/脚本/REPL exit/表达式/立即 EOF/未知指令/缺等号/不存在/错误后缀）。

## 测试结果汇总

| 包 | 命令 | 结果 |
| --- | --- | --- |
| global | `go test ./global -p 1 -parallel 2 -timeout 180s` | ok（0.717s） |
| runner | `go test ./runner -p 1 -parallel 2 -timeout 180s` | ok（2.232s） |
| cmd | `go test ./cmd -p 1 -parallel 2 -timeout 180s` | ok（3.983s） |
| vet | `go vet ./global ./runner ./cmd` | 无输出 |
| gofmt | 上述修改文件 | 无输出 |

## 未修复项及原因（P2/P3 不在本任务范围）

- `IsDomainOrIP` 对 `127.0.0.1:8080` 的误判、空格外域名字符串校验（P2）未改；相关测试仍按
  当前行为断言。
- INI `DEFAULT.*` 重复写入（P2）、cron 范围/周字段校验与中文描述（P2/P3）未改。
- `Wring`/`JOSN` 拼写、提示无换行（P3）：仅在重写错误路径时把 JSON 解析文案改为“JSON”，
  其余未统一修改。
- `cmd` 对不存在/错误后缀脚本仍以退出码 0 结束（P3，`runner.Run` 无 error 返回值）；`REPL`
  结束后 `interpreter.IsREPL` 未恢复、`clearScreen`/`env` 等 P3 项未改。
- `Run()` 无参数分支仍由 `os.Exit(0)` 结束（P3），仅由 cmd E2E 覆盖。

## 依赖与协作说明

- REPL “语句错误打印但不退出”依赖解释器包不再在错误路径 `os.Exit`。本次修复当时工作区中的
  `dsl/interpreter` 已由其他负责人改为汇总错误返回，`runner` 侧只负责打印、不退出；
  `runner` 未修改 `dsl` 任何生产代码。
- REPL 表达式结果通过赋值语句回读，不依赖 `Interpret` 是否返回表达式值，因此与解释器包的
  后续改动解耦；若 `Interpret` 后续改为返回最后表达式值，本实现仍可正常工作（只是打印路径不同）。
- 在本次验证时 `dsl/builtins`、`dsl/interpreter` 等包存在其他负责人的并发修改；上述三包测试
  是在当时工作区可编译状态下跑通的，最终全仓合并后建议由总负责人再跑一遍三包测试。
