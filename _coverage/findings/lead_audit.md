# ChromeBot 缺陷清单（Lead 独立审计，已复现/已读证据）

> 本文件只记录问题，不含修复代码。所有行号以当前工作区版本为准。

## P0 — 崩溃 / 内存耗尽 / 数据错误

### [P0-1] 解释器上下文 ID 大量重复，全局作用域映射被污染，作用域行为不确定
- 位置: `dsl/interpreter/interpreter.go:117-131`（`NewContext` 用 `gt.IDMd5()` 生成 ctx id）、`interpreter.go:179`（`childrenParentMapValue.Store(c.id, c.parent.id)`）、`interpreter.go:157-159`（`SetVar` 依据该全局 map 把子上下文的赋值写回父上下文）
- 现象: `gt.IDMd5()` 内部每次 `InitIdWorker(1000,2)` 后取雪花 ID，同一毫秒内连续调用返回**完全相同**的 ID。实测连续 3 次调用结果均为 `71e37d11b18e74d9`。
- 证据:
  - 独立探针（已清理）输出：`collision(a==b)=true collision(b==c)=true`
  - 既有 `TestVariableScope/block_variable_shadows_outer` 期望 10、实得 20；而独立进程内单跑同一输入得到 10 → 结果依赖此前测试留下的全局映射
- 影响: 变量作用域/写回行为随执行历史变化，脚本间互相污染；同一进程内先跑的脚本会影响后跑的脚本；并发/重跑结果不可复现。
- 建议: 上下文 ID 改为进程内原子计数器或 UUID；`childrenParentMapValue` 改为上下文自身字段并随上下文销毁；禁止用全局 map 模拟作用域。只写建议，不修。

### [P0-2] 循环每轮新建子上下文且永不释放，长循环内存持续增长（OOM 隐患）
- 位置: `dsl/interpreter/interpreter.go:556`（`evaluateWhileStmt` 每次迭代 `loopCtx := NewContext(ctx)`）、`interpreter.go:126-130`（`NewContext` 把子上下文 append 到 `parent.children`，没有任何移除/清理逻辑）
- 现象: `while` 循环 N 次会创建并保留 N 个 Context，每个 Context 含 map、children 切片、RWMutex；父上下文永久持有子上下文引用。
- 证据: 代码路径确定；结合 P0-1 的 ID 重复，问题会被进一步放大（每轮还会写全局映射）。
- 影响: 循环次数大时内存线性增长直至 OOM（本次测试期间已出现一次系统内存被打满，与此类无界结构高度相关）；长驻 REPL/定时任务场景必然泄漏。
- 建议: 循环体复用同一作用域，或迭代结束显式从 `children` 移除并释放。

### [P0-3] 嵌套块中的 break/continue 触发 nil pointer panic
- 位置: `dsl/interpreter/interpreter.go:504-521`（`evaluateBlockStmt` 内 `if newCtx.hasReturn || newCtx.hasBreak || newCtx.hasContinue { ctx.hasReturn = true; ctx.returnVal = newCtx.returnVal; return *ctx.returnVal }`）
- 现象: 当 break/continue 来自更深一层块时，`newCtx.returnVal` 为 nil，随后 `*ctx.returnVal` 解引用空指针。
- 证据: 独立探针（已清理）：
  ```
  for var i = 0; i < 3; i = i + 1 { if (true) { { break; } } ... }   → PANIC: runtime error: invalid memory address or nil pointer dereference
  同上把 break 换成 continue                                              → PANIC
  ```
- 影响: 脚本运行期直接崩溃；`go test` 中会带走整个测试进程。
- 建议: 区分 return 与 break/continue 的传播，不要用 `returnVal` 传递控制流。

## P1 — 主要功能错误 / 进程被杀 / 数据丢失

### [P1-1] 库代码在错误分支直接 `os.Exit(0)`，退出码为 0
- 位置:
  - `dsl/interpreter/interpreter.go:292,301,308,339,377`
  - `dsl/interpreter/builtin_fn.go:368`
  - `global/conf.go:21,27,46,53,74`
  - `global/base.go:38`
  - `browser/chrome_init.go:44,85`、`browser/chrome_tab_conn.go:60`、`browser/cdp_*`（多处在示例注释内，不逐一列）
- 现象: 未定义变量、语法不支持、配置文件缺失/解析失败、Chrome 未安装等都会打印错误后 `os.Exit(0)`；错误被伪装成成功（exit code 0），且调用方（库/测试/嵌入方）无法处理。
- 证据: 既有 `interpreter_test.go` 在 `go test` 中因 `unexpected call to os.Exit(0)` 直接 panic 退出；`go run` 探针在 `IsREPL=false` 时进程立即结束。
- 影响: CLI/CI 无法判定失败；无法作为库嵌入；测试进程被杀。
- 建议: 返回 error，由 `cmd` 层统一决定输出与退出码（非 0）。

### [P1-2] WebSocket 连接失败使用 `log.Fatal`，测试/宿主进程被直接终止
- 位置: `browser/chrome_tab_conn.go:94-97`、`browser/chrome_init.go:153-156`
- 现象: `websocket.DefaultDialer.Dial` 返回 err 时 `log.Fatal("连接失败:", err)`，进程立即退出，错误无法恢复，重连逻辑永远不会执行。
- 影响: Chrome 端口未就绪/被占用/临时不可达时整个自动化进程崩溃；无法编写覆盖该分支的单元测试（只能记录）。
- 建议: 返回 error 并交由上层重试/提示。

### [P1-3] 全局消息队列广播 + 无锁 NextID，导致响应丢失与竞态
- 位置:
  - `browser/chrome_message_queue.go:9`（单一全局 `messageQueue`）
  - 读取方：`browser/chrome_tab_conn.go:214-218`（读 goroutine 推入）、各 CDP 封装从同一 channel 读
  - 丢弃非本请求响应：`browser/chrome_check.go:66-68`、`browser/chrome_screenshot.go:120-122` 等
  - `chromeInstance.NextID++` 无锁：`browser/chrome_req.go:17,45`、`browser/chrome_check.go:26,57`、各 `cdp_*.go`
- 现象: 所有请求共享一个 channel；等待方只取走自己 ID 的消息，其它消息被直接丢弃。并发/交错执行时（如截图与导航、事件监听与命令）会互相吞掉响应，表现为随机超时或错误结果。`NextID` 在多个 goroutine 中自增，存在数据竞争（`go test -race` 可检出）。
- 影响: 自动化脚本在高并发或长流程中随机失败；已观测到原有测试因消息错配进入 6 秒超时路径。
- 建议: 按请求 ID 做 pending map + 每连接独立读循环分发；NextID 用原子操作。

### [P1-4] 定时任务模式永久阻塞且共享同一解释器，无法退出/存在数据竞争
- 位置: `runner/runScript.go:49-87`（`select {}` 在 86 行；闭包内复用同一个 `interp`）
- 现象: 注册 cron 后主 goroutine 永久阻塞，没有信号处理，Ctrl+C 也无法走清理流程；多个 cron 触发之间共享同一 `interp`/全局 Context，robfig/cron 每次执行起独立 goroutine，存在并发读写。
- 影响: 脚本无法正常退出；定时任务重入时变量互相覆盖/崩溃。
- 建议: 使用 `signal.NotifyContext` + 独立解释器实例（或加锁）。

### [P1-5] 截图尺寸解析使用未检查的类型断言，CDP 异常响应会 panic
- 位置: `browser/chrome_screenshot.go:186`（`return result.(map[string]interface{}), nil`）
- 现象: `gt.JsonFind` 返回 nil/非 map（CDP 报错、字段结构变化）时，类型断言直接 panic。
- 影响: 截图流程崩溃；异常响应无法优雅报错。
- 建议: 用 ok 形式断言并返回错误。

### [P1-6] 读取 `/json/list` 结果时对字段做无保护断言，畸形响应会 panic
- 位置: `browser/chrome_tab_conn.go:260-268`（`dataMap["id"].(string)`、`dataMap["title"].(string)`、数组元素类型假设）
- 现象: Chrome 返回缺少字段/类型变化（或端口返回了错误 JSON）时 panic。
- 影响: 浏览器连接初始化不稳定。
- 建议: 断言 + 明确错误返回。

### [P1-7] `GetPID` 条件写反，永远返回 0
- 位置: `browser/chrome_process.go:258-264`
- 现象: `if !isInitialized || chromeInstance != nil { return 0 }` —— 已初始化且实例存在时反而返回 0；未初始化时又会解引用 nil 发生 panic（短路后第二个条件才判断）。
- 影响: 任何依赖 GetPID 的调用拿到错误 PID；可能掩盖进程泄漏。
- 建议: `if !isInitialized || chromeInstance == nil { return 0 }`。

### [P1-8] 关闭进程时对同一个 `exec.Cmd` 连续 `Run` 与 `CombinedOutput`
- 位置: `browser/chrome_process.go:158-199`（169 行 `cmd.Run()` 后 174 行 `cmd.CombinedOutput()`）
- 现象: `exec.Cmd` 只能启动一次，第二次调用返回 `exec: already started`，真正的 taskkill 输出/错误码永远拿不到；且每轮重复执行 kill（API + taskkill）。
- 影响: 关闭失败时无有效诊断；重试逻辑失效。
- 建议: 只调用一次并复用输出。

### [P1-9] 导入 browser 包即在当前工作目录创建 `profiles/record`
- 位置: `browser/local_record.go:19-27`（`init()` 里 `os.MkdirAll`，路径来自 `os.Getwd()`）
- 现象: 纯导入产生磁盘写入副作用；作为库/测试使用时污染工作目录；`Getwd` 失败被忽略。
- 影响: 只读环境/容器中运行失败；测试相互干扰。
- 建议: 惰性初始化 + 可注入路径。

### [P1-10] 记录文件读-改-写非原子，并发会丢失 PID 记录
- 位置: `browser/local_record.go:78-105`（`openLocalRecord` 与 `saveLocalRecord` 分别加/解锁，中间存在窗口）
- 现象: 两个 Chrome 同时启动时，后写覆盖先写；`HasLocalRecord` 的“清理失效记录”也会覆盖并发新增。
- 影响: 多实例场景记录错误，可能误判工作目录占用/空置。
- 建议: 单个临界区内完成读改写，或使用独立文件 per key。

## P2 — 边界错误 / 错误处理缺失 / 资源泄漏 / 安全

### [P2-1] HTTP 客户端 HEAD/PATCH 实际执行 GET，未知方法静默失败
- 位置: `internal/httpclient/rest.go:63-88`
- 现象: `head`/`patch` 分支调用 `gt.Get`；方法大小写不匹配（如 "GET"）会穿过 switch，ctx 为 nil，最终返回“没有请求成功”；`HttpResult.Cookie`、`Save`、`Stress` 结果未使用。
- 影响: 接口测试语义错误（HEAD 拿到 body、PATCH 不发送 body）；错误信息误导。
- 建议: 严格匹配方法（含大写规范化）并区分“不支持的方法”。

### [P2-2] 压缩/解压在循环中使用 defer，文件句柄泄漏；ZipSlip 仅静默跳过
- 位置: `internal/host/zip.go:61,122,129`（循环内 defer）、`zip.go:101-104`（越界条目 `continue` 静默忽略）、`zip.go:31-36`（basePath 的 if/else 完全相同）
- 现象: 大压缩包会积累文件句柄直到函数返回，Windows 下可能触发“文件被占用”；恶意路径条目被跳过但不报错，调用方误以为解压完整；解压不还原权限/时间。
- 影响: 资源泄漏；解压结果不完整且不可感知。
- 建议: 每个循环体内显式 Close；越界条目返回错误或计数上报。

### [P2-3] Chrome 查找失败弹出模态提示框并阻塞
- 位置: `browser/chrome_bin_find.go:41`（`host.ErrorTipBox`）、`global/base.go:34-41`
- 现象: 找不到 Chrome 时弹窗等待用户点击；无头/CI 环境永久阻塞。查找依赖 wmic/PowerShell（Windows 11 已移除 wmic），且每次启动执行多条重命令。
- 影响: 自动化不可用；启动慢。
- 建议: CLI 环境下只输出错误并退出非 0；保留显式 `--tip` 开关。

### [P2-4] 网络检查是空实现，永远报告“正常”
- 位置: `global/base.go:43-51`（真实检查被注释）
- 现象: `network_check` 命令不做任何探测，硬编码打印“网络连接正常”。
- 影响: 误判导致后续脚本失败难以定位。
- 建议: 实现最小探测（如 TCP 连接/HTTP HEAD）并返回真实结果。

### [P2-5] 除零/类型错误返回 nil 且不暴露错误
- 位置: `dsl/interpreter/interpreter.go:414-450` 及 `div/mod` 实现；`Interpreter.errors` 仅在内部 append，`Interpret` 永远返回 `(nil, nil)`
- 现象: `1/0` 得到 `<nil>`，无错误输出；`print` 后流程继续。
- 影响: 计算结果静默错误，调试困难。
- 建议: 返回 error 或至少把 errors 透出到 Interpret 返回值。

### [P2-6] GetVar 扫描子上下文，变量作用域泄漏
- 位置: `dsl/interpreter/interpreter.go:184-191`
- 现象: 父上下文读不到变量时会遍历 `children` 取值，导致块外能读到块内变量（独立探针已验证：`{ var y = 1; } print(y)` 输出 1）。
- 影响: 作用域失效，变量互相污染。
- 建议: 只允许子查父，禁止父查子。

### [P2-7] 变量赋值遇全局常量时静默丢弃
- 位置: `dsl/interpreter/interpreter.go:144-151`
- 现象: `SetVar` 发现 `Const` 存在同名时只打印一行错误并 return，不返回错误，脚本继续执行。
- 影响: 配置注入后脚本行为与预期不符且无失败信号。

### [P2-8] 解析/执行错误不改变进程退出码
- 位置: `runner/runScript.go:32-39`（解析错误仅打印后 return）、`runner/base.go:89`（runScript 后正常返回）、`runner/base.go:76-83`（文件不存在/后缀错误仅打印）
- 现象: 脚本不存在、语法错误、执行错误均以 exit code 0 结束。
- 影响: CI/CD 判定失败失效。

### [P2-9] `go vet` 报告 unsafe.Pointer 误用
- 位置: `internal/host/dialog_box.go:385,387`、`browser/chrome_info.go:161,168`（`go vet ./...` 输出 `possible misuse of unsafe.Pointer`）
- 现象: 通过 uintptr 与 unsafe.Pointer 互转后再解引用，GC 可能移动/回收对象，属于未定义行为。
- 影响: 极端情况下崩溃；至少是静态检查不通过。
- 建议: 使用 `runtime/cgo.Handle` 或保持对象可达的规范做法。

### [P2-10] 未捕获的 panic 风险：对 CDP 响应的多处 `.(map[string]any)`/`.(bool)` 直接断言
- 位置: 例如 `browser/cdp_sysinfo.go:64-69`、`browser/chrome_tab_conn.go:321-326`
- 现象: 响应结构不符时 panic（部分模块用 ok 断言，风格不统一）。
- 影响: 单次异常响应导致进程崩溃。

### [P2-11] 高并发/多实例下 messageQueue 容量 100 且阻塞写入
- 位置: `browser/chrome_message_queue.go:9`
- 现象: 读取方不消费或消费错位时，读 goroutine 阻塞在 `messageQueue <- mess{...}`，导致整个连接读循环卡死；事件（Page.loadEventFired 等）也被丢弃/覆盖。
- 影响: 长时间自动化任务卡死。

## P3 — 文档/一致性与可维护性

- `runner/base.go:17` `VERSION = "0.0.3"`，README 与 `_doc` 仍写 v0.0.1。
- `browser/cdp_debugger.go:77,93`、`browser/cdp_css.go` 等多处无条件 `log.Printf("[DEBUG] ...")`，把完整 CDP 请求/响应（可能含 Cookie、token、页面数据）打印到 stderr，且与其它模块的 `utils.Debugf` 开关策略不一致。
- `utils/code_str.go:262-270` `SanitizeFileName` 只替换时间冒号，未清理 `*?"<>|` 等 Windows 非法字符，文件名仍可能非法。
- `utils/code_str.go:34-40` 反引号处理把单引号替换成 `\"`（单引号被改成双引号转义），语义可疑。
- `utils/code_str.go:58-61` `PathExists` 对非“不存在”错误（如权限拒绝）也返回 true。
- `utils/code_str.go:367-379` `IsValidOrigin` 不限制 scheme（任意 `xxx://host` 均通过）。
- `utils/code_str.go:201-260` `ProcessArgs` 只取第一个右括号，嵌套调用/字符串内的括号会被错误合并。
- `utils/debug_logger.go` 使用 `ioutil`/日志级别 map 无锁；`SetLogFile` 后 `std` 全局替换，无并发保护（包级单例）。
- `runner/base.go:27-98` 只处理 `os.Args[1]`，多余参数被忽略；`.CBS` 大写后缀被拒绝；使用已弃用的 `ioutil`。
- `global/conf.go:32,60,104` 提示拼写为 `[Wring]`；重复定义常量仅警告不报错。
- `browser/chrome_process.go:223` 每次进程检查都 `log.Println("exitCode = ...")`，日志噪音。
- `browser/chrome_screenshot.go:134` 截图前硬编码 `time.Sleep(500ms)`，拖慢流程且不可配置。
- `browser/chrome_init.go:113-145` `DefaultBrowserWS` 每次调用都重新 HTTP + 重连，且连接成功后不校验是否已有连接，可能重复建连。
- `internal/host/network.go` `Ping` 依赖系统 ping，失败信息不稳定（待 host 测试确认）。
- `dsl/builtins/http.go` 等网络相关内置函数依赖 gathertool 默认超时，长任务可能长时间阻塞（待 builtins 测试确认）。
