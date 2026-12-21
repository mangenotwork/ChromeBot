# browser 包 P0/P1 修复报告（browser-fixes）

- 环境：Windows / Go 1.25.0；工作目录 `D:\go\src\github.com\mangenotwork\ChromeBot`。
- 范围：仅 `browser/*.go`（含新增 `browser/cdp_dispatch.go`）与 `browser` 包内测试文件；另按授权更新
  `dsl/builtins/zz_bi_chrome_test.go` 中 `MatchDemoContent` 的期望值（其余 builtins 断言未动）。
- 未改：`browser/local_record.go`（P2/不在本次范围）、`chrome_device.go/xpath.go` 等无关文件、其他包生产代码。
- 批量替换使用一次性 Go 工具 `_coverage/tools/cdpfix/main.go`（`os.ReadFile/WriteFile`，保留 UTF-8 与行尾），未用 PowerShell 改写生产 .go 文件。

## 最终验证

| 命令 | 结果 |
|---|---|
| `go test ./browser -run 'TestBrX\|TestCdX\|TestHp\|TestDemo' -p 1 -parallel 1 -timeout 300s -count=1` | **ok**，连续 5 次全绿（每次约 33.9s）；另 `-coverprofile` 跑一次 **ok 33.965s，coverage 68.7%** |
| `go test ./dsl/builtins -run 'TestBiXChrome' -p 1 -parallel 2 -timeout 180s -count=1` | **ok（exit 0）** |
| `go vet ./browser` | **exit 0，无任何告警**（原先 `chrome_info.go` 的 unsafe 误用与测试里的 sync.Once 拷贝告警均消失） |
| `gofmt` | 所有改动文件已 `gofmt -w`；`gofmt -l` 仅剩未改动的既有 `browser/chrome_device.go`（CRLF 行尾导致的整文件差异） |

覆盖率 profile：`_coverage/profiles/browser_after_fix.cover`，`total: 68.7% of statements`（改造前测试阶段为 69.5%；
本次生产代码新增约 600 条语句，真实 Chrome/进程/弹窗路径仍不可自动化，故整体比例略降）。
新代码覆盖：`cdp_dispatch.go` init/start/loop/evict/reset 100%，`deliver` 90.0%，`cdpMsgQueue` 92.9%，`cdpSweep` 90.9%；
`GetPID` 100%，`GetNowTabSession` 100%，`GetFirstTabWs` 90.2%，`getJSONStringField` 85.7%，`attachToTarget` 78.4%，
`DefaultBrowserWS` 80.0%。

## 逐项修复

### [P1] 全局状态竞态 / nil 解引用 / GetPID 条件写反

- `browser/chrome_process.go:40-90`
  - 保留变量名 `chromeInstance/once/mu/isInitialized`（测试依赖），`mu` 升级为唯一的状态锁：
    `getChromeState()`(:53) 在 `RLock` 下返回实例+初始化标记的一致快照；`setChromeState()`(:60)、`resetChromeState()`(:69)
    在 `Lock` 下一次性更新；新增 `browserWSMu`(:49) 只用于 BrowserWSConn 的复用/重建。
  - `GetChromeInstance()`(:77)、`GetNowTabSession()`(:83) 全部走快照并判 nil（nil 时打印提示返回空串，不再 panic）。
- `browser/chrome_message_queue.go:18-41`
  - 新增 `nextMsgID()`：在 `mu` 下 `NextID++` 并返回新值；`GetNextMsgID()`(:29) 加 nil 检查（未初始化返回 0）。
  - 所有生产请求 ID（461 处 CDP + 手工 chrome_* 12 处 + Input 1 处）都改为 `reqID := nextMsgID()` / `GetNextMsgID()`，不再直接
    读写全局 `NextID`（`chromeInstance.NextID` 生产引用只剩这两个加锁函数内部）。
- `browser/chrome_process.go:285-292` `GetPID`
  - 条件改为 `!initialized || inst == nil`；正常返回真实 PID（测试由“预期恒 0”改为“实例存在返回 4242、nil 不 panic 返回 0”）。
- `once` 的重置与使用统一由 `browser/chrome_init.go:20-47` 的 `onceMu + runInitOnce()/resetOnce()` 串行化，避免与 `mu` 嵌套造成死锁；
  初始化失败时 `chromeInitOnce` 返回 false，`runInitOnce` 在释放 `onceMu` 后重置 once，上层重试（`DefaultNowTab` 的 4 次循环）才真正有效。
- 锁顺序固定为 `onceMu -> mu`，且任何持锁区都不再调用会加锁的函数（无 RWMutex 重入）。

### [P1] 无保护类型断言 panic（全部改逗号-ok + 明确 error/空值）

- `browser/chrome_tab.go:41-66` `getAllTabData`：`url/type/id/title` 逐个 ok 断言，异常条目打印并跳过（不再 panic；返回已收集结果）。
- `browser/chrome_tab.go:201-215` `SelectTab`：`id/webSocketDebuggerUrl/title` ok 断言，字段异常跳过该 tab；`ConnTab/GetSession` 失败改为 `continue`。
- `browser/chrome_tab.go:144-149` `NewTab`：`targetId` ok 断言，类型错误返回 error。
- `browser/chrome_tab.go:314` `NowTabClose`：`success` 改 `closeOK, isBool := m["success"].(bool)`。
- `browser/chrome_html.go:67-84` `GetHtml`：`html` 字段 ok 断言（非 string 返回 error）；`error` 提示用 `gt.Any2String`（不再 `.(string)`）。
- `browser/chrome_screenshot.go:186-191` `getPageFullSize`：`result.(map[string]interface{})` 改 ok 断言，非 map 返回 `页面尺寸格式异常`。
- `browser/chrome_tab_conn.go:381-390 / :449-458` `attachToTarget/activateTarget`：`sessionId` ok 断言；类型错误返回 error
  （attach 缺 sessionId 也返回 error；activate 的正常响应无 sessionId，仍回落到原始 content，保持原语义）。
- `browser/chrome_tab_conn.go:252-263` 新增 `getJSONStringField`，`GetFirstTabWs`(:306-322) 用它断言 `id/webSocketDebuggerUrl`（title 缺失只降级为空串）；
  空 target 列表显式返回 `未找到可用的tab`（原缺陷是 `("", "", nil)` 被当成成功）。

### [P1] `GetFirstTabWs` 空列表返回 nil error —— 同上（空列表现在返回明确 error）。

### [P1] chrome_info 版本 API `size=0` 时 `&buf[0]` 越界

- `browser/chrome_info.go:54-61` `GetFileVersionInfoSize`：size==0 返回 error。
- `browser/chrome_info.go:71-76` `GetFileVersionInfo`：size==0 或 `len(buf)==0` 在 `make/&buf[0]` 之前返回 error。
- `browser/chrome_info.go:94-96` `VerQueryValue`：空 buffer 提前返回 error。
- `browser/chrome_info.go:120-123` `GetChromeInfo`：`os.Stat` 改为 `err != nil` 即返回（不再只判断 `IsNotExist`）。
- 顺带修掉 unsafe 误用（P2-9）：`VerQueryValue` 返回值由 `uintptr` 改为 `unsafe.Pointer`(:93)，`parseVersionInfo`(:152-172) 不再做
  `uintptr -> unsafe.Pointer` 转换，`go vet` 的 `possible misuse of unsafe.Pointer` 告警消失。

### [P1] `CDPExtensionsTriggerActionWithCallback` nil 回调杀死进程

- `browser/cdp_Extensions.go:1985-2003`：入口判 `callback == nil` 返回 `error("callback 不能为 nil")`；goroutine 内回调包在
  `defer recover()` 里，避免回调 panic 再次带走进程。
- 签名由 `func(...)` 改为 `func(...) error`（按任务要求“返回 error”）；语句式调用方不受影响，仅以函数值赋旧类型的地方需同步
  （仓库内唯一引用是测试的 `any` 函数表，已随包内编译通过）。

### [P1] 错误路径 `os.Exit` / `log.Fatal` / 阻塞弹窗（库模式可嵌入）

函数签名全部保持不变：

- `browser/chrome_tab_conn.go:19-95` `DefaultNowTab(bool) bool`：失败路径不再 `os.Exit(0)`/`host.ErrorTipBox`，改为打印 + `return false`；
  `ConnTab()` 失败、`GetSession()` 失败、`PageEnable()` 失败都返回 false；重试后重新取单例快照。
- `browser/chrome_tab_conn.go:97-105` `ConnTab() (*websocket.Conn, error)`：`log.Fatal` → `return nil, fmt.Errorf("连接失败: %w", err)`；
  nil 实例/空 URL 先返回 error。
- `browser/chrome_init.go:208-216` `ConnBrowserWS`：`log.Fatal` → 返回 error；读协程内的 `err` 捕获改为 `recover` 日志（不再写外层 err）。
- `browser/chrome_init.go:50-149` `ChromeInit(...)`：端口/未安装 Chrome/工作目录占用/启动进程失败全部改为打印 + 清空单例
  （`resetChromeState`）后 return；成功才 `setChromeState(..., true)`。在 `profiles/default` 被占用时仍保留原有的“确认新工作目录”
  交互确认框（这是需要用户决策的路径，非错误退出）。
- `browser/chrome_bin_find.go:39-44` `FindChrome()`：未找到 Chrome 时不再阻塞式 `host.ErrorTipBox`，改为打印提示并返回错误。
  （其余 `log.Fatalf` 仅存在于 `cdp_*.go` 的 `/* 示例 */` 注释块中，非可执行代码。）

### [P1] 全局 `messageQueue` 单通道广播导致互相吞消息（核心）

- 新增 `browser/cdp_dispatch.go`：
  - `messageQueue` 仍只作为 WS 读协程入口（`chrome_init.go:345` / `chrome_tab_conn.go:228`）。
  - 单例分发协程 `cdpDispatchLoop()`(:67) 是唯一消费者：`deliver()`(:73) 先查 `boxes[msg.ID]`，命中则定向投递到该请求的 mailbox
    （缓冲 4，`select+default` 非阻塞，满则丢弃并 debug 日志）；没有等待者则带时间戳写入 `pending[msg.ID]`。
  - `cdpMsgQueue(reqID) <-chan mess`(:113)：先注册/取回 mailbox，再检查 `pending` 中是否已有该 ID 的响应并补投，随后返回专属 channel
    —— 覆盖“fake/真实 CDP 回包比等待者注册更快”的时序。
  - `pending` 有硬上限 `cdpPendingMax=4096`（超限淘汰最旧，`evictOldestPending()`:95）+ TTL 2 分钟；janitor 每 1 分钟
    （`cdpJanitorLoop()`:138）执行 `cdpSweep()`(:147)：清理超时 pending 与空闲（空且 2 分钟未访问）的 mailbox，避免 map 无界增长。
  - `cdpResetDispatch()`(:168) 仅供测试隔离（生产 ID 单调递增，无需重置）。
- 生产读取点全部替换为 `cdpMsgQueue(reqID)`（共 **472 处**）：
  - `cdp_*.go` 中 `case respMsg, ok := <-messageQueue:` **459 处**由 Go 工具批量替换；
  - `chrome_check.go`、`chrome_click.go`、`chrome_html.go`、`chrome_page.go`、`chrome_scroll.go`、`chrome_screenshot.go(2)` 等
    **9 处 respMsg** 一并替换；
  - 4 处 `case msg, ok := <-messageQueue:` 人工确认并改造：`chrome_req.go:39`、`chrome_tab_conn.go:308/372`（attachToTarget/activateTarget）、
    `chrome_tab.go:254`（NowTabClose）。这 4 个函数原本没有 `reqID`，已在发送前新增 `reqID := nextMsgID()` 并把比较统一改为 `reqID == msg.ID`。
  - 替换后生产代码不再有 `<-messageQueue`（仅保留读协程的 `messageQueue <- mess{...}` 写入）。
- 测试侧：`browser/zz_browser_dispatch_test.go` 新增 `TestBrXCDPDispatch`（5 个子用例：定向投递不串台、pending 早到响应补投、
  经 `messageQueue` 入口的真实链路、TTL/空闲回收、pending 硬上限）；`zz_harness_probe_test.go` 的全局重置 cleanup 增加
  `cdpResetDispatch()`；测试的 `NextID` 起点改为进程内单调递增的 `brXUniqueIDBase()`，避免上一用例超时后迟到响应残留在 pending
  而被下一用例同名 ID 取走（原来每个用例都从 1 开始，属测试隔离缺陷）。

### [P1/P2] `DefaultBrowserWS` 重复建连泄漏 + `CloseNowTabConn` 空闲阻塞

- `browser/chrome_init.go:150-205` `DefaultBrowserWS`：已有 `BrowserWSConn` 直接复用（不再每个 CDP 封装函数都 Dial 新连接、覆盖旧连接并泄漏读协程）；
  新建路径由 `browserWSMu` 串行化，若发现已有别的连接先 `Close()` 再覆盖；`webSocketDebuggerUrl` 为空返回 false；读 body 错误不再忽略。
- `browser/chrome_tab_conn.go:242-250` `CloseNowTabConn`：`ConnTabDone` 改为缓冲 1（`chrome_message_queue.go:15`）+ 非阻塞发送，
  读协程停在 `ReadMessage` 时也不再阻塞调用方（超时 100ms 兜底 + debug 日志）。
- `browser/chrome_init.go:263-272` / `chrome_tab_conn.go:150-176`：读协程断连时只清空“仍是本条连接”的指针（不再把无关 tab 连接置 nil），
  进程已退出时走 `resetChromeState()+resetOnce()`，避免读协程继续解引用已被清空的单例。

### [P1] `SafeKillProcess` 对同一 `exec.Cmd` 连续 Run/CombinedOutput

- `browser/chrome_process.go:191-227`：taskkill 只构造并 `CombinedOutput()` **一次**（复用输出做 GBK 解码与错误日志），
  不再出现 `cmd.Run()` 后 `cmd.CombinedOutput()` 的 `exec: already started`；Windows API kill 也只尝试一次，
  之后仅轮询 3 次（400/800ms 间隔）等待进程退出并返回结果。

### [P1] `MatchContentPrintDOM` 递归丢弃返回值

- `browser/chrome_demo.go:224-230`：递归结果 `xpath := MatchContentPrintDOM(child, text)`，非空即返回（与 `MatchContentDOM` 一致），
  嵌套文本现在能命中。
- `dsl/builtins/zz_bi_chrome_test.go:257-263`：把“MatchDemoContent 恒空”的断言改为“非空且包含 `button` 的 xpath”。

## 测试文件调整（与缺陷断言相关，均属本包/BiX 授权范围）

- `browser/zz_browser_core_test.go`：把原“断言缺陷存在”的用例改为断言修复后行为：
  `TestBrXProcess`（GetPID 返回 4242 / nil 不 panic、GetNowTabSession nil 返回 ""）、`TestBrXInfo`（size=0 与空 buffer 返回 error）、
  `TestBrXMessageQueue`（nil 实例 GetNextMsgID 返回 0）、`TestBrXFirstTabWs`（空列表/缺字段返回 error，并新增 `missing-fields-error`）、
  `TestBrXAttachActivate`（sessionId 非 string 返回 error）、`TestBrXTabOps`（缺字段 tab 跳过不 panic，新增类型不符用例）、
  `TestBrXGetHtml`（缺 html/error 与 html 非 string 返回 error）、`TestBrXScreenshot`（尺寸非 map 返回 error）、
  `TestBrXCloseNowTabConn`（要求 1s 内返回）、`TestBrXDemoDOM/TestBrXDemoMatch`（嵌套 xpath 非空）。
- 新增 `browser/zz_browser_dispatch_test.go`（见上）。
- `browser/zz_harness_probe_test.go` / `zz_browser_cdp_test.go`：新增 `brXUniqueIDBase()` 并用于各用例初始 `NextID`，防止分发层 pending 串台。
- 未删除任何既有测试；`TestDemo`、`TestHp*` 保持通过。

## 仍未修复 / 降级项（及原因）

1. **`local_record.go` 的 init IO 与读-改-写非原子**（lead_audit P1-9/P1-10，browser.md 记为 P2）：本任务明确“init() 副作用属 P2，不在本次范围”，
   且需改动落盘/加锁策略，未触碰。
2. **仍存在阻塞弹窗/无超时外部命令**（P2）：`chrome_tab.go:89` `CheckTab` 的 `host.ErrorTipBox`、`chrome_init.go:99-105` 的
   `SystemConfirmBox`（工作目录被占用时的用户确认）保留；`chrome_bin_find.go` 的 wmic/PowerShell 调用仍无 context 超时。
3. **`getAvailablePort` 探测后未 Close listener**（既有文件描述符泄漏，P2，未在本次清单内），未改。
4. **`NewTab` 的 `goto R` 无界重试**（P2）：只移除了被重试路径上的 `os.Exit/log.Fatal`，重试上限仍未加（避免改契约）。
5. **字段级并发**：本次保证的是“单例指针/初始化标记 + NextID 分配”的一致性；`ChromeProcess` 内部字段（`NowTabWSConn`/`NowTabSession`/
   `CloseState` 等）仍是裸读写（与既有实现一致），未做字段级锁。`go test -race` 未在本次命令范围内运行，可能仍能检出这些字段的竞态。
6. **`attachToTarget` 缺 sessionId 时行为变化**：现在返回 error（原先会把整段 JSON 当 session 返回）；`activateTarget` 因 CDP 正常响应本就没有
   sessionId，保持回落到原始 content。
7. **覆盖率下降**：68.7%（原 69.5%）源于新增代码（分发器、once/状态锁、错误分支）与真实 Chrome 路径无法自动化；核心分支已由新增分发器测试覆盖。
