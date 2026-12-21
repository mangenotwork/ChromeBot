# browser 包测试与缺陷报告（browser-tests2）

- 测试文件（仅新增）：
  - `browser/zz_browser_core_test.go`（前缀 `brX`，fake CDP 桩 + chrome_*.go 核心测试）
  - `browser/zz_browser_cdp_test.go`（前缀 `cdX`，474 个 `CDP*` 导出函数的反射调用 + 3 个代表函数的精确断言/超时）
- 未改动任何生产代码、`go.mod/go.sum`、`chrome_demo_test.go`、`zz_harness_probe_test.go`。
- 最终命令：`go test ./browser -p 1 -parallel 1 -timeout 300s -count=1` → ok（34.1s，含既有 TestDemo 与 hpX 原型）。
- 覆盖率 profile：`_coverage/profiles/browser.cover`；基线：`_coverage/profiles/browser_before.cover`。

## 覆盖率（语句，改造前 → 改造后）

- 整包：**0.4% → 69.5%**（11010/15849；改造前仅跑既有 TestDemo）。
- 核心 `browser/chrome_*.go`：**0% → 68.3%**（868/1271）；加上 `local_record.go` 为 **69.5%**（936/1346）。

| 文件 | 覆盖 |
|---|---|
| chrome_message_queue.go | 100% (5/5) |
| chrome_demo.go | 92.6% (100/108) |
| local_record.go | 90.7% (68/75) |
| chrome_info.go | 89.8% (53/59) |
| chrome_scroll.go | 86.4% (38/44) |
| chrome_html.go | 83.8% (62/74) |
| chrome_input.go | 82.8% (24/29) |
| chrome_req.go | 80.8% (21/26) |
| chrome_check.go | 80.6% (25/31) |
| chrome_xpath.go | 80.5% (33/41) |
| chrome_screenshot.go / chrome_click.go | 79.5% (66/83、31/39) |
| chrome_page.go | 78.6% (22/28) |
| chrome_tab.go | 76.8% (119/155) |
| chrome_tab_conn.go | 67.4% (145/215) |
| chrome_init.go | 40.7% (55/135) |
| chrome_bin_find.go | 38.8% (38/98) |
| chrome_process.go | 30.7% (31/101) |

## CDP 封装批量统计（`TestCdXBulkInvoke`）

- 范围：用 `go doc ./browser` 枚举出 **474 个 `CDP*` 导出函数**（脚本生成的函数值表，编译期校验存在性）。
- 零值参数（`chromeInstance=nil`）：474 次调用，**成功 25 / 返回错误 449 / panic 0 / 挂起 0**。
- dummy 参数（`string "{}"`、`int 1`、`bool true`、struct 零值、切片 1 元素、map 空、func 空实现）且 fake 实例可用：474 次调用，**成功 458 / 错误 16 / panic 0 / 挂起 0**。
- 每次调用独立 goroutine + 7s 看门狗；全程无挂起、无 panic。
  - 说明：零值阶段的函数参数用零值函数（`reflect.Zero`，nil）会直接杀死测试进程（见缺陷 P1-1），故 func 型参数改用 no-op 函数；这不算伪造通过，函数返回的仍是零值结果。
  - dummy string 选 `"{}"`（合法 JSON 对象）而非 `"d"`：大量包装函数把 `params string` 原样拼进 JSON，`"d"` 会生成非法 JSON，fake 回包 id=0 不匹配，逐个等到 5s 超时（474×5s 不可接受）。用 `"{}"` 后所有请求均为合法 JSON。
- 精确断言（`hpXStartFakeCDP`）：
  - `CDPBrowserClose()`、`CDPEmulationSetDeviceMetricsOverride(...)`、`CDPRuntimeEvaluate("1+1",true,false)` 返回内容均含 `"id"` 与 `"result"`；`CDPBrowserClose` 后 `BrowserWSConn` 置 nil。
  - 静默 fake（不回包）：`CDPBrowserClose` 与 `CDPEmulationSetDeviceMetricsOverride` 均在 ~5s 返回超时错误（4s≤耗时≤9s）。
- dummy 阶段 16 个“错误”均为参数校验分支（提前返回，属预期），例如：
  `CDPBrowserGetWindowBounds`(响应缺 bounds)、`CDPBrowserGetWindowForTarget`、`CDPBrowserResetPermissions`、`CDPBrowserSetContentsSizeFn`、`CDPBrowserSetWindowBounds`、`CDPCSSForcePseudoState`、`CDPDOMDebuggerSetDOMBreakpoint`、`CDPDebuggerSetPauseOnExceptions`、`CDPExtensionsRestoreFromBackup`、`CDPFedCMClickDialogButtonWithValidation` 等。
- 未覆盖清单（按 profile）：
  - `cdp_browser.go` 21.5%（123/572）：`getAllTargets`/`parseTargetsResponse`/`GetCurrentWindowInfo`/`findVisiblePageByJS`/`checkVisibility`/`waitForSetWindowBoundsResponse` 等内部 helper 需要真实 `Target.getTargets`/bounds 结构，fake 的通用回包不满足其字段约定。
  - `cdp_DOMSnapshot.go` 15.4%（66/428）：主要是 `DOMSnapshotOption`/结构体选项组合与深度解析，未被 CDP 前缀反射表覆盖。
  - `cdp_EventBreakpoints.go` 0%（0/100）：其导出函数不叫 `CDP*`（不在任务要求的反射范围内）。

---

## [P1] 回溯式全局状态无锁，nil 检查不一致导致可复现 panic
- 位置: `browser/chrome_process.go:40-52`、`:54-56`、`:258-263`；`browser/chrome_message_queue.go:14-19`
- 现象: `chromeInstance/isInitialized/once` 均无锁读写（`mu` 被注释掉）；`GetNowTabSession()`、`GetNextMsgID()` 直接解引用 `chromeInstance`；`GetPID()` 的判断写反（`if !isInitialized || chromeInstance != nil` 恒真于已初始化场景），`isInitialized=true && chromeInstance=nil` 时又空指针。
- 证据: `TestBrXProcess/GetPID-with-instance-returns-zero`（实例存在却返回 0）、`GetPID-nil-instance-panics`、`GetNowTabSession-nil-panics`、`TestBrXMessageQueue/nil-instance-panics` 均按预期复现。
- 影响: 库嵌入/并发调用时随机 panic 或读到过期单例；PID 永远拿不到。
- 建议: 恢复 RWMutex；所有访问统一走 GetChromeInstance 并判空；GetPID 条件改为 `!isInitialized || chromeInstance == nil`。

## [P1] 多个 CDP 响应解析使用无保护类型断言，服务端字段异常即 panic
- 位置: `browser/chrome_tab.go:37-46`（`v["url"].(string)` 等）、`:173-177`、`:272`（`success.(bool)`）；`browser/chrome_tab_conn.go:323-325`、`:385-389`（`sessionIdData.(string)`）；`browser/chrome_html.go:72-80`（`htmlBody.(string)`、`value["error"].(string)`）；`browser/chrome_screenshot.go:182-186`（`result.(map[string]interface{})`）
- 现象: CDP/fake 返回缺失字段或类型不符时直接 panic，而非返回 error。
- 证据: `TestBrXTabOps/get-all-tab-panics-on-missing-keys`、`TestBrXAttachActivate/session-not-string-panics`、`TestBrXGetHtml/value-map-without-html-or-error-panics`、`TestBrXScreenshot/non-map-size-value-panics`。
- 影响: 浏览器版本差异/异常页签会让整个进程崩溃。
- 建议: 全部改为 `v, ok := m["k"].(T)` 逗号-ok 形式并返回明确 error。

## [P1] 版本信息 API 在 size=0 时切片越界 panic
- 位置: `browser/chrome_info.go:61-78`（`buf := make([]byte, size); proc.Call(..., uintptr(unsafe.Pointer(&buf[0])))`）、`:82-100` 同样问题
- 现象: `GetFileVersionInfo(path, 0)` 与 `VerQueryValue(nil, ...)` 在 `&buf[0]` 处 panic（index out of range），没有返回 error；`parseVersionInfo` 对空 buffer 同样会踩到。
- 证据: `TestBrXInfo`（断言两者 panic）。
- 影响: 无版本资源的合法 PE（含 Go 自身编译出的 exe）会使 `GetChromeInfo` 崩溃。
- 建议: size==0 或 len(buf)==0 时提前返回 error。

## [P1] 回调在 goroutine 中被调用，nil callback 直接杀死进程
- 位置: `browser/cdp_Extensions.go:1990-1995`
- 现象: `CDPExtensionsTriggerActionWithCallback` 起 goroutine 后执行 `callback(result, err)`，无 nil 判断；goroutine 内 panic 无法被调用方 recover。
- 证据: 批量零值阶段（callback 传 nil）实际观察到 `panic: runtime error: invalid memory address`，进程退出、`go test` 直接 FAIL；改为传 no-op 函数后才通过（见 `TestCdXBulkInvoke` 注释）。
- 影响: 上层只要少传一个回调，整个 ChromeBot 进程崩溃且无法恢复。
- 建议: 入参判 nil；回调执行放在 defer/recover 内。

## [P1] 关键错误路径用 os.Exit / log.Fatal，库模式不可嵌入且测试进程被杀
- 位置: `browser/chrome_tab_conn.go:58-61`（重试 4 次后 `os.Exit(0)`）、`:94-97`（`ConnTab` 拨号失败 `log.Fatal`）、`browser/chrome_init.go:44,50,73,85`（端口/浏览器/工作目录/启动失败均 `os.Exit(0)`）、`:151-155`（`ConnBrowserWS` 拨号失败 `log.Fatal`）、`browser/chrome_bin_find.go:41`（未安装 Chrome 弹 ErrorTipBox）
- 现象: 错误以「成功退出码 0」终止进程或强制杀测试进程；`ErrorTipBox` 是阻塞式 MessageBox，无人工交互会永久挂起。
- 证据: 代码定位；`DefaultNowTab` 重试路径与 `ChromeInit once.Do` 主体在测试中全部规避（无法自动化）。
- 影响: 无法作为库使用；CI 中一旦触发即卡死/假成功。
- 建议: 改为返回 error；弹窗调用方可选；仅在 CLI 入口层退出。

## [P1] 全局 messageQueue 单通道广播，并发请求会互相吞消息
- 位置: `browser/chrome_message_queue.go:9`；消费方 `chrome_html.go:50-55`、`chrome_check.go:51-57`、`chrome_click.go:50-56`、`chrome_input.go:53-58`、`chrome_page.go:36-43`、`chrome_req.go:39-45`、`chrome_scroll.go:91-98`、`chrome_tab_conn.go:308-314`、`chrome_screenshot.go:79-87`
- 现象: 所有请求共用一个全局 channel，只按「当前全局 NextID」过滤；A 的响应若被 B 先读到且 B 认为不是自己的，就被丢弃（无回补、无按 id 路由），A 只能等 6s 超时。
- 证据: 代码路径 + `TestCdXSilentServerTimeout` 证明 5s/6s 超时是唯一兜底；并发场景无法在单线程测试稳定复现，但机制上必现。
- 影响: 多标签/并发脚本随机超时，表现为“偶发失败”。
- 建议: 按请求 id 注册一次性 channel（或 map[int]chan），读协程定向投递。

## [P2] NextID 比较对象是全局可变值，而非请求发出时的快照
- 位置: `browser/chrome_html.go:25,55`、`chrome_check.go:26,57`、`chrome_click.go:25,56`、`chrome_page.go:17,43,46`、`chrome_scroll.go:66,98`、`chrome_tab.go:81,110/233,260`、`chrome_tab_conn.go:286,314/350,378`、`chrome_screenshot.go:43,87,135,178`
- 现象: 发请求后直接比较 `chromeInstance.NextID == respMsg.ID`，若期间任何其他路径自增了 NextID（如 CheckTab/嵌套调用），当前请求永远等不到自己的响应，只能超时；`Input` 用 `GetNextMsgID` 快照，行为又不一致。
- 证据: `chrome_page.go` 在匹配后再次自增，其它函数在多请求场景下同样依赖全局值；`TestBrX` 的 Click/Scroll 成功依赖响应恰好先到。
- 影响: 并发/嵌套调用时误判“不是自己的消息”。
- 建议: 发送前保存局部 `reqID := chromeInstance.NextID` 并只比较它；NextID 用 atomic。

## [P2] DefaultBrowserWS 每次调用都新建 WS 连接且不关闭旧连接
- 位置: `browser/chrome_init.go:113-145`
- 现象: 每个 CDP 包装函数开头都调用 `DefaultBrowserWS()`，函数无条件 Dial 新连接并覆盖 `chromeInstance.BrowserWSConn`；旧的连接与读协程泄漏（批量测试 474 次调用产生数百条连接，只能等 httptest 关闭时回收）。
- 证据: `TestCdXBulkInvoke` 的实现与耗时（474 次调用约 10s，连接数随调用线性增长）；`chromeInstance.BrowserWSConn` 被反复覆盖。
- 影响: 长时间运行句柄/协程泄漏，内存上涨。
- 建议: 复用已连上的 BrowserWSConn；重建前先 Close。

## [P2] GetFirstTabWs 空标签列表返回 (“”, “”, nil)，调用方误判成功
- 位置: `browser/chrome_tab_conn.go:269-271`
- 现象: 成功解析空数组后走 `else { return "", "", err }`，此时 err 为 nil；上层 `DefaultNowTab` 会拿空 targetId 继续 `ConnTab()`（url 为空直接报错）或把空值写进单例。
- 证据: `TestBrXFirstTabWs/empty-list-bug`（断言 err==nil 且两个返回值均为空）。
- 影响: 初始化失败被当成成功，后续所有操作以空 tab 运行。
- 建议: 空列表显式返回 `fmt.Errorf("no tab found")`。

## [P2] CloseNowTabConn 在读协程空闲时阻塞
- 位置: `browser/chrome_tab_conn.go:228-230`（向无缓冲 `ConnTabDone` 发送）
- 现象: 读协程停在 `ReadMessage` 的 default 分支时不会 select 到 `ConnTabDone`，`CloseNowTabConn()` 同步调用会一直阻塞，直到下一次读事件/连接错误；`Close()` 里虽用 `go CloseNowTabConn()` 补救，但直接调用方会卡住。
- 证据: `TestBrXCloseNowTabConn`（150ms 内不返回）。
- 影响: 关闭流程/测试偶发挂起。
- 建议: 改成 `close(ConnTabDone)` 或用非阻塞 select+default 通知。

## [P2] 关闭/退出路径阻塞弹窗与无超时外部命令
- 位置: `browser/chrome_tab.go:66-68`（`host.ErrorTipBox` 当前 tab 丢失）、`browser/chrome_bin_find.go:16-44,47-254`（`wmic`/`powershell` `CombinedOutput` 无 context/timeout）
- 现象: 自动化场景下缺 tab 或未装 Chrome 会弹模态框永久阻塞；WMI/PowerShell 查询可能长时间挂起（本机若无 Chrome 还需多次回退）。
- 证据: 代码定位（弹窗不可自动化，故测试全部规避）。
- 影响: CI/服务端不可用。
- 建议: 弹窗改为日志；外部命令加 context 超时。

## [P2] NewTab 发送失败 goto 重试可无限循环
- 位置: `browser/chrome_tab.go:74-95`
- 现象: 写失败后把 `NowTabWSConn=nil` 再 `goto R`；R 处 `DefaultNowTab(false)` 会尝试重连（其中又可能 `os.Exit`/`log.Fatal`），最坏无限重试且无日志节流。
- 证据: 代码定位；测试使用正常 fake 不触发。
- 影响: 连接异常时进程卡死/退出。
- 建议: 有界重试并返回 error。

## [P2] OpenUrl 用 fmt.Sprintf 直接拼 URL/session 到 JSON
- 位置: `browser/chrome_req.go:17-25`
- 现象: URL 未做 JSON 转义（含 `"`/`\` 时生成非法 JSON），sessionId 同样直接插入；`Page.navigate` 失败时读取方只能超时。
- 证据: 代码定位；`TestBrXOpenUrl/protocol-fix` 只覆盖正常 URL。
- 影响: 特殊 URL 让 CDP 请求非法，导航静默失败。
- 建议: 构造 struct 后 json.Marshal。

## [P2] MatchContentPrintDOM 丢弃递归返回值，MatchDemoContent 永远匹配不到
- 位置: `browser/chrome_demo.go:200-229`（`:225` 递归调用未接收返回值）；`browser/chrome_xpath.go:21-31`
- 现象: 函数声明返回 string，但递归时 `MatchContentPrintDOM(child, text)` 的返回值被丢弃，只有根的直接子节点命中才可能返回；实际 `MatchDemoContent` 对嵌套文本永远返回 ""。
- 证据: `TestBrXDemoDOM`（`MatchContentPrintDOM(root,"hi")==""`）、`TestBrXDemoMatch`（`MatchDemoContent=="'"`）。
- 影响: 该调试/演示 API 不可用。
- 建议: 递归结果非空即返回（与 MatchContentDOM 一致）。

## [P2] GetChromeInfo 只判断 IsNotExist，其他 stat 错误继续执行
- 位置: `browser/chrome_info.go:105-108`
- 现象: `if _, err := os.Stat(exePath); os.IsNotExist(err)` 只拦“不存在”，权限拒绝/路径过长等错误仍继续打开文件，后续以别的错误暴露。
- 证据: 代码定位（`TestBrXInfo` 覆盖不存在/非 PE 分支）。
- 影响: 错误信息误导。
- 建议: `if err != nil { return nil, ... }`。

## [P2] init() 在源码目录创建 profiles/record；路径硬编码 Windows 分隔符
- 位置: `browser/local_record.go:19-27`（`:21` `wd + "\\profiles\\record"`，`fmt.Printf(fmt.Sprintf(...))`）；`browser/chrome_init.go:61-70` 同样 `wd+"\\profiles\\..."`
- 现象: 包 init 在 `go test` 的包目录（仓库源码树）创建 `browser/profiles/`（本机已生成空目录），测试/工具运行即写源码树；Linux/macOS 下反斜杠路径失效；`os.MkdirAll` 失败仅打印。
- 证据: 运行 `go test ./browser` 后 `browser/profiles` 目录存在（git 未跟踪）。
- 影响: 仓库污染、跨平台不可用、只读文件系统下静默失败。
- 建议: init 不做 IO；路径用 filepath.Join 并在首次使用时惰性创建；失败返回 error。

## [P2] GetAllTab/SelectTab/NewTab 依赖未转义/未校验的 CDP 字段
- 位置: `browser/chrome_tab.go:37-46,173-177,272`（见 P1 段）；另 `:152-207` SelectTab 内 `PageEnable` 出错只打日志后继续，session 可能是空串
- 现象: 目标字段缺失即 panic；SelectTab 的 ConnTab/GetSession/PageEnable 失败均只打印，最终仍把可能为 nil 的连接写回单例。
- 证据: `TestBrXTabOps/select-tab` 正常路径通过；错误路径通过 fake 通用回包触发（dummy/panic 用例）。
- 影响: 异常时状态半初始化。
- 建议: 任一步失败即返回 error 并清理。

## [P3] GetInputFirstXpath 文档承诺“已有值的输入框会被排除”，实现未检查 value
- 位置: `browser/chrome_xpath.go:75-91`；`browser/chrome_demo.go:280-291`
- 现象: 只过滤 display:none / type=hidden / submit/reset/button/radio/checkbox/file，未看 value 属性；`disabled` 也未过滤。
- 证据: `TestBrXDemoMatch/documented-value-exclusion`（`<input type="text" value="filled">` 仍返回 xpath）。
- 影响: 文档与实现不符，自动填充可能选中已有值的输入框。
- 建议: 补 value/disabled 过滤或修正注释。

## [P3] getPageFullSize 固定 Sleep 500ms，截图总超时 10s
- 位置: `browser/chrome_screenshot.go:133-134,73-75`
- 现象: 每次全页截图前固定 500ms 延迟；超时硬编码 10s、无 context 取消。
- 证据: `TestBrXScreenshot` 各子用例耗时（每例 ≥0.5s）。
- 影响: 批量截图性能差；不可取消。
- 建议: 用事件/重试替代固定 sleep，超时用 context。

## [P3] 设备预设为静态 map，无校验/无来源
- 位置: `browser/chrome_device.go:8-137`
- 现象: 32 个设备项硬编码 UA/window-size，新增设备无测试约束；key 大小写敏感（用户传 `iPhone` 匹配不到）。
- 证据: `TestBrXDevice` 校验格式与关键项。
- 影响: 配置错误只能运行期暴露。
- 建议: 提供查找函数（统一小写）与校验。

## 未能覆盖的区域（及原因）

1. **真实 Chrome 进程/真实浏览器**：`startChromeProcess`（40×40ms 轮询）、`SafeKillProcess`（taskkill×3 + Windows API）、`Close()` 杀进程分支、`FindChrome` 的 WMI/PowerShell/快捷方式查询。规则禁止启动真实 Chrome/外网，且 `FindChrome` 失败会触发阻塞 MessageBox。
2. **会杀进程/弹窗的路径**：`ChromeInit` 的 `once.Do` 主体（`getAvailablePort`→`FindChrome`→`SystemConfirmBox`→`os.Exit`）、`DefaultNowTab` 重试失败 `os.Exit`、`ConnTab`/`ConnBrowserWS` 拨号失败 `log.Fatal`、`CheckTab` 丢 tab 的 `ErrorTipBox`、`FindChrome` 未安装提示。均在代码中定位，未执行。
3. **WS 读协程的断连/重连分支**（`chrome_tab_conn.go:100-225`、`chrome_init.go:157-283`）：需要真实 socket 生命周期与 `isProcessRunning` 轮询（内含 2s/1s Sleep），测试进程内无法稳定收尾，故未覆盖。
4. **CDP 低覆盖文件**：`cdp_browser.go`（内部 helper 依赖真实 Target/bounds 结构）、`cdp_DOMSnapshot.go`（选项/结构体组合）、`cdp_EventBreakpoints.go`（函数非 `CDP*` 前缀，不在反射范围）。详见上文「未覆盖清单」。
5. **`browser/profiles` 目录副作用**：运行测试即由 `init()` 在源码树生成，未能消除（属缺陷，见 P2）。

## 既有测试状态

- `browser/chrome_demo_test.go`（TestDemo）：保留未改，**通过**。
- `browser/zz_harness_probe_test.go`（hpX 原型）：保留未改，**通过**。
- 新增测试串行执行、无 `t.Parallel`，`t.Cleanup` 恢复 `chromeInstance/isInitialized/once/NextID` 并清空 `messageQueue`（复用 `hpXResetGlobals`）。
- `go vet ./browser`：两个新增文件**无任何警告**；仅报既有问题——`zz_harness_probe_test.go:120/130` 拷贝 `sync.Once`、`chrome_info.go:161/168` 的 unsafe.Pointer 用法，均保留未改。
