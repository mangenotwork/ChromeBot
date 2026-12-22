# browser 包可自动化修复报告（browser-automatable）

- 环境：Windows 11 / Go 1.25.0（`go.mod` 声明 1.22.2）；工作目录 `D:\go\src\github.com\mangenotwork\ChromeBot`。
- 范围：仅 `browser/*.go` 与 browser 包测试；新增一次性工具 `_coverage/tools/fieldfix/main.go`、本报告。
  未改动其他包生产代码（`internal/host` 的改动为上游任务既有，未触碰），未改 `browser/chrome_device.go`。
- 约束：`GOMEMLIMIT=768MiB`、`GOGC=50`；未启动真实 Chrome、未调用真实 WMI/PowerShell、未访问外网；
  测试只用 `127.0.0.1` 的 fake CDP（`zz_harness_probe_test.go` 的 `hpXStartFakeCDP` / `brXStartFake`）。
- 新增测试：`browser/zz_browser_automatable_test.go`（前缀 `brX`，串行、无 `t.Parallel`）。

## 最终验证

| 命令 | 结果 |
|---|---|
| `go test ./browser -run 'TestBrX\|TestCdX\|TestHp\|TestLrX\|TestDemo' -p 1 -parallel 1 -timeout 360s -count=1` | **ok 39.244s**（exit 0），日志 `_coverage/profiles/browser_regression3.log` |
| 新增 7 个测试 `-count=3`（`TestBrXBinFindSeams`…`TestBrXRaceStress`） | **ok 15.513s**，7 个用例 ×3 轮全部 PASS（21 条 `--- PASS`），日志 `_coverage/profiles/automatable_test3.log` |
| `go vet ./browser` | **exit 0，无告警** |
| `gofmt -l`（全部改动文件） | **无输出**（`chrome_device.go` 未改动） |
| `go build ./browser ./dsl/builtins` | **exit 0**（导出 API 未破坏；`dsl/builtins` 仅构建、未跑测试） |

## 逐项修复

### 1. chrome_bin_find：外部命令可注入 + 统一超时

- `browser/chrome_bin_find.go:18-63`
  - 新增 seam `runExternalCommand = func(ctx, name, args...) ([]byte, error)`（:25），默认 `exec.CommandContext + CombinedOutput`；
  - `wmiQueryOutput`(:31)、`wmicSafeQueryOutput`(:37)、`powershellQueryOutput`(:42) 三个解析入口全部走
    `runExternalCommandWithTimeout`(:49)，WMI/WMIC 默认 **5s**、PowerShell 默认 **8s**（变量 `wmiCommandTimeout`/
    `powershellCommandTimeout`，测试可缩短）；超时返回 `... 外部命令执行超时(5s): context deadline exceeded`，
    可 `errors.Is(err, context.DeadlineExceeded)` 判定；非超时错误保留原错误。
- `browser/chrome_bin_find.go:131` `executeWMIQuery` 改用 `wmiQueryOutput`；`:234` `findChromeByWMIReliable`
  改用 `powershellQueryOutput`；`:300` `findChromeByWMICSafe` 改用 `wmicSafeQueryOutput`。
- `browser/chrome_bin_find.go:159` `decodeWMIOutput`：UTF-16LE BOM → `utf16.Decode`；合法 UTF-8 直出；否则
  用既有 `gbkToUtf8` 做 GBK 回退，含 `utf8.RuneError` 的伪解码原样返回。
- `browser/chrome_bin_find.go:185` `extractPathFromLine` 先经 `cleanWMIPath`，统一处理引号、
  `\??\` / `\\?\` 前缀；目录会补 `chrome.exe`、`Application\chrome.exe`、`Google\Chrome\Application\chrome.exe`。
- `FindChrome`(:65) 保持回退顺序“常见路径 → PowerShell → 安全 WMIC → 原始 WMI”，每一步失败才继续。
- 测试：`TestBrXBinFindSeams`（`browser/zz_browser_automatable_test.go:116`）
  - `decode-utf16-bom-and-gbk`：UTF-16 BOM、UTF-8、真实 GBK 编码中文路径、非法字节回退；
  - `extract-path-forms`：目录补 exe、带引号、`\??\`、`\\?\`、真实临时 `chrome.exe`/`msedge.exe`/错误名的 `validateChromePath`；
  - `query-order-and-fallback`：5 条 WMI 查询逐条 fake，断言前两条失败后第 3 条 `datafile` 命中、调用顺序正确且成功后不再继续；
  - `FindChrome-fallback-order`：常见路径全部置空 → PowerShell 命中（后续不再调用）；PowerShell 失败 → 安全 WMIC 命中（原始 WMI 不被调用）；
  - `timeout-error`：把 `runExternalCommand` 注入为“等 ctx 到期再返回”，缩短超时到 120ms，断言 WMI 与 PowerShell 均返回“超时”且 `DeadlineExceeded`、耗时受控；另验证普通失败不误报超时。

### 2. NewTab 无界重试 → 有界重试

- `browser/chrome_tab.go:104-157`
  - `newTabWriteMaxAttempts = 3`、`newTabWriteBackoff = 200ms`；
  - seam `ensureNowTabForWrite`(:111)（默认 `DefaultNowTab(false)`）；
  - `newTabSendCreateTarget`(:115)：每轮先确保连接，写失败即 `setNowTabWS(nil)` 并退避，最多 3 次；
    耗尽返回 `新建标签页失败: 发送消息重试 3 次仍失败: <err>`，不再 `goto` 无限循环；
  - 写入前用 `nowTabWS()` 取连接快照，锁外 `WriteMessage`（不持 `stateMu` 做 IO）。
- 测试：`TestBrXNewTabBoundedRetry`（`:325`）
  - `closed-conn`：关闭 fake tab 连接后每轮塞回已关闭连接，断言 `ensureNowTabForWrite` **恰好 3 次**、
    有限时间（<2s）内返回 error 且错误含“重试/失败”；
  - `nil-conn`：连接为 nil 时同样 3 次、有限时间返回错误；
  - `success-still-works`：正常 fake CDP 下 `Target.createTarget` 成功并切到 t2，证明修复未破坏契约。

### 3. CheckTab 弹窗改为可注入 UI

- `browser/chrome_tab.go:81-102` `CheckTab`：
  - 用 `getChromeState()` + `nowTabTargetID()` 取当前 tab；
  - tab 丢失分支改为 `host.CurrentDialogUI().Tip("错误提示", "...已丢失...", host.MB_ICONERROR)`（:97），
    与 `host.ErrorTipBox` 同一条注入链路；fake/headless 下立即返回，真实环境仍是 Win32 模态框。
- 测试：`TestBrXCheckTabDialog`（`:412`）
  - `tab-lost-pops-once-and-non-blocking`：fake `host.DialogUI` 记录调用，断言 `Tip` **恰好 1 次**、消息含“已丢失”、耗时 <3s；
  - `tab-present-no-popup`：tab 存在时 0 次调用；
  - `headless-no-popup`：`t.Setenv("CHROMEBOT_HEADLESS","1")` 下注入 fake 也 **0 次调用**，函数立即返回（流程继续）；
  - `nil-instance-no-popup`：未初始化时 0 次调用、不阻塞。

### 4. ChromeInit 可测试（finder/starter seam + fake UI + fake CDP）

- `browser/chrome_init.go:24-28`：新增 `findChromeFunc = FindChrome`、`startChromeProcessFunc = startChromeProcess`；
  `chromeInitOnce` 内分别改用（:88 finder、:125 starter）；`getAvailablePort()` 保持真实回环（未注入）。
  `DefaultBrowserWS`(:158) 的连接复用/替换改为“先快照、再锁外 Close/写”（:169、:207）。
- `browser/chrome_tab_conn.go:16-18` 新增 `getFirstTabWsFunc = GetFirstTabWs` seam，`DefaultNowTab` 两处调用改用（:48、:55）。
- 测试：`TestBrXChromeInitSeams`（`:500`），每个子用例都把 `ChromeLocalRecordFilePath` 指向 `t.TempDir()`、
  `findChromeFunc` 返回临时 `chrome.exe`、`startChromeProcessFunc` 记录参数并返回 `os.Getpid()`：
  - `success-args-and-idempotent`：断言初始化成功、PID/UserPath/Port 正确、starter 收到 chromePath/windowSize/proxy/
    userPath/device/port（windowSize 原始值由真实 starter 内部转换）；第二次 `ChromeInit` 因当前 PID 存活而幂等（starter 仍 1 次、实例不变）；
    随后把实例 Port 指向 `hpXStartFakeCDP`，`DefaultNowTab(false)` 成功、session=`sess1`；
  - `start-failure-returns-and-retries`：starter 返回错误时 **不退出进程**、状态清空；`runInitOnce` 已重置 once，
    再次 `ChromeInit`（starter 成功）可成功；
  - `workdir-conflict-confirm-no`：`profiles/default` 记录在当前 PID 上（`AddLocalRecord(defaultPath, os.Getpid())`），
    fake UI `Confirm` 返回 false → 恰好 1 次 Confirm、状态未初始化；
  - `workdir-conflict-confirm-yes`：fake UI 返回 true → 1 次 Confirm、生成新的 `profiles/<n>` 且初始化成功；
  - `headless-confirm-defaults-no`：`CHROMEBOT_HEADLESS=1` 时即使 fake Confirm 配置 true，注入 UI **0 次调用**，
    headless 默认“否”导致初始化中止（不阻塞）。
- 附加：`TestBrXDefaultNowTabRetry`（`:723`）fake `getFirstTabWsFunc` 首次失败、重试（经 fake finder/starter 的 ChromeInit）
  后返回 fake CDP 的 t1 URL，断言 `DefaultNowTab(false)` 成功、调用 2 次、target=`t1`、session=`sess1`。

### 5. ChromeProcess 字段级 data race

- `browser/chrome_process.go:21-47`：`ChromeProcess` 增加 `stateMu sync.RWMutex`(:45)，字段名与导出性保持不变
  （外部包仍可编译，`go build ./dsl/builtins` 已验证）；注释明确“写入点少、暂未纳入”的字段。
- 新增 `browser/chrome_process_state.go:15-96` 一致命名访问器：
  `browserWS/setBrowserWS`(:15/:22)、`nowTabWS/setNowTabWS`(:29/:36)、`nowTabSession/setNowTabSession`(:43/:50)、
  `nowTabTargetID/setNowTabTargetID`(:57/:64)、`nowTab/setNowTab`(:71/:78)、`closeState/setCloseState`(:85/:92)。
  每个访问器只在锁内拷贝，返回/写入后立刻释放；约定锁顺序 `browserWSMu -> stateMu`，禁止持 `stateMu` 做 WS IO。
- 迁移：一次性工具 `_coverage/tools/fieldfix/main.go`（`os.ReadFile/WriteFile`，保留 UTF-8），对 58 个 browser
  `*.go` 做“读取→getter()、赋值→setter()”，迁移 **968 处读取 + 19 处赋值**；工具因把测试源码字符串里的 `/*`
  误判为块注释而漏掉的 22 处测试读取，随后用 AST 级 `gofmt -r`（6 条规则逐条执行）补齐。
  最终在非 accessor 文件中，可执行代码的直接字段选择器为 **0**（剩余匹配仅为 `chrome_click.go` 块注释、
  `chrome_init.go:247` 行注释、`chrome_process_state.go` 访问器内部、`cdp_Page.go:1860` 示例块注释）。
- 关键点人工复核：`DefaultBrowserWS` 先取 `existing`/`old` 快照再 Close/覆盖（`chrome_init.go:169/207`）；
  `attachToTarget`/`activateTarget` 改为 `conn := inst.nowTabWS()` 后锁外 Write（`chrome_tab_conn.go:344/414`）；
  写失败清空连接均走 `setNowTabWS(nil)`。
- 测试：`TestBrXStateAccessors`(:783) 验证访问器零值与读写回环；`TestBrXRaceStress`(:809) 用 6 个 goroutine 并发调用
  `GetAllTab`(8 轮)/`SelectTab`(6 轮)/`CDPSystemInfoGetInfo`(8 轮)/`GetNowTabSession`+`GetPID`(40 轮)/
  `NowTabInfo`/`CheckTab`，fake CDP + fake UI，60s 看门狗；断言无 panic（recover 收集）、无错误返回、无死锁、
  `GetPID()==os.Getpid()`、`GetAllTab()` 恒 2 个 tab、SystemInfo 内容含 `result`。

## `-race` 不可用证据

- 本机无 C 编译器（`Get-Command gcc` 无结果）。执行任务指定命令：

  ```
  $env:CGO_ENABLED='1'; go test -race ./browser -run 'TestBrXStateAccessors|TestBrXRaceStress' -p 1 -parallel 1 -timeout 120s -count=1
  ```

  输出（完整日志 `_coverage/profiles/race_unavailable.log`）：

  ```
  # runtime/cgo
  cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in %PATH%
  FAIL	ChromeBot/browser [build failed]
  ```

  → **-race 在本机不可用，未伪造竞态结果**；改用并发压力测试 + 静态审查（无直接字段选择器残留 + 锁内不做 IO 复核）作为替代证据。

## 仍未解决项

1. **真实 Win32 窗口消息循环本身仍不可自动化**：`internal/host` 的 fake/headless 只覆盖“弹窗决策逻辑”，
   真实模态窗口的创建/消息泵/用户点击无法在测试进程内驱动；本报告只证明 browser 侧调用可注入且不阻塞。
2. `ChromeProcess` 的 `NowTabWSUrl`、`WebSocketDebuggerUrl`、`IsNew` 未纳入 `stateMu`（任务限定只迁移 6 个字段）；
   这些字段的并发读写仍有理论竞态（`NowTabWSUrl` 在 SelectTab/DefaultNowTab 写、`ConnTab` 读）。
3. 真实 Chrome 的可执行文件行为仍未自动化：fake starter 验证参数构造与 PID/状态流转，但不验证真实 Chrome 的启动、
   端口监听、`--user-data-dir` 隔离与进程存活判定（`isProcessRunning` 只用了当前测试进程的真实 PID）。
4. `FindChrome` 的默认 `runExternalCommand` 超时只终止直接子进程（`cmd.exe`/`powershell.exe`），
   极端情况下其派生的 WMI/子进程树是否残留未验证；未调用真实命令做端到端验证。
5. 既有 P2 未动：`local_record.go` 的 init IO/读改写策略、`getAvailablePort` 探测后未 Close listener
   （按任务要求保持 real、未改）。
6. `NewTab` 重试路径的 `ensureNowTabForWrite()==false` 分支（连接不可用直接重试耗尽）未单独构造用例，
   目前由 `nil-conn` 与 `closed-conn` 覆盖写失败/耗尽路径。
