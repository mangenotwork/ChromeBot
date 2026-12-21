# global / runner / cmd 测试缺陷记录

> 负责人：global-runner-tests2。只记录、不修复；所有条目均可在新增测试中复现或由源码定位。
> 新增测试文件：`global/zz_global_test.go`、`runner/zz_runner_test.go`、`cmd/zz_main_test.go`。

## [P0] @conf_json 参数缺少 "=" 时 panic: index out of range
- 位置: `runner/global_analysis.go:89-92`
- 现象: 脚本写 `@conf_json foo`，`strings.SplitN("foo", "=", 2)` 返回长度 1，随后直接取 `argItemList[1]` 触发运行时 panic，进程以非 0 退出码崩溃。
- 证据: `TestRnXGlobalAnalysisConfArgNoEqualPanics`（子进程隔离执行 `globalAnalysis("@conf_json foo")`，断言输出含 `panic:` + `index out of range` 且退出异常）。
- 影响: 任意拼写错误的 @conf 参数就能让脚本进程崩溃；错误信息是 Go 栈而非用户可读提示。
- 建议: 校验 `len(argItemList) < 2` 时打印参数格式错误并走可控返回；避免库函数内 panic。

## [P1] 配置文件读取/解析失败直接 os.Exit(0)，错误被当成成功
- 位置: `global/conf.go:18-22`、`global/conf.go:43-47`、`global/conf.go:50-54`、`global/conf.go:71-75`
- 现象: `ReadJsonToConf` / `ReadYamlToConf` / `ReadINIToConf` 在文件不存在、JSON/YAML 语法非法、INI 无法加载时打印错误后 `os.Exit(0)`，退出码为 0。
- 证据: 按规则本测试未触发该分支（只使用合法输入）；由源码逐行确认，调用方 `globalAnalysis` 无错误返回值可感知。相同模式亦见于 `runner/global_analysis.go:71-74/94-104/119-131`（见下条 P1）。
- 影响: 脚本配置写错时用户看到一屏报错但退出码 0，CI/批处理无法判定失败；库模式无法嵌入。
- 建议: 改为返回 error，由 main 统一以非 0 退出。

## [P1] 未知/缺参 @global 指令 os.Exit(0)，脚本错误静默成功
- 位置: `runner/global_analysis.go:71-74`（未知指令）、`96-104`（conf 缺 path/as）、`119-131`（network_check 缺参/参数非法）
- 现象: 脚本含 `@unknown_cmd foo` 时打印 `[Err]未知global指令` 后 `os.Exit(0)`；E2E 实测退出码 0。
- 证据: `TestRnXGlobalAnalysisUnknownCommandExitsZero`（子进程断言 exit=0 且未执行到结尾标记）；`TestCmXE2E/未知global指令退出码为0`（真实二进制 exit=0）。
- 影响: 脚本/REPL 中一条错误指令即终止整个进程，且调用方无法区分成功与失败；REPL 模式也被强杀（见 `global_analysis.go:48` 的 REPL 告警后仍会 os.Exit）。
- 建议: 返回错误并由 runner 统一处理；REPL 模式应只打印错误继续循环。

## [P1] runScript 的 @cron 分支 select{} 永久阻塞
- 位置: `runner/runScript.go:49-87`（阻塞点 `select {}` 在 86 行）
- 现象: 脚本包含 `@cron ...` 时，注册任务后启动 cron 并 `select{}`，函数永不返回；脚本模式 `Run()` 未注册信号处理，进程只能 Ctrl+C/任务管理器结束。
- 证据: 该分支无法在测试进程内自动化（会挂死），未触发；源码直接可见。`global.RegisterCron` 字段行为已由 `TestGlXRegisterCron` 覆盖。
- 影响: 任何 cron 脚本都会占住终端且无法优雅退出；测试框架内调用会吞掉测试进程。
- 建议: 用 `signal.NotifyContext`/可关闭 channel 替代空 select，提供退出路径。

## [P1] REPL 顶层表达式不显示结果（1+1 无输出）
- 位置: `runner/runREPL.go:137-162`，根因 `dsl/interpreter/interpreter.go:234-245`（`Interpret` 丢弃 `evaluateStmt` 的返回值，只返回 return 值）
- 现象: REPL 输入 `1+1` 只回显提示符，不打印 2；`executeCode` 中 `result != nil` 的表达式分支实际不可达（只有顶层 `return` 能产生非 nil）。
- 证据: `TestRnXRunREPLBasic`（断言输出无 `2\n`、恰有 2 个提示符）；`TestRnXExecuteCode/表达式`（`1+1` 输出为空）；`TestCmXE2E/REPL输入表达式`（真实二进制同样无结果）。
- 影响: REPL 的核心交互（求值并显示）失效；README 宣传的交互体验与实现不符。
- 建议: 让 Interpret 返回最后一条表达式语句的值，或在 executeCode 中直接取 AST 最后表达式求值。

## [P1] NetworkCheckImplement 是空实现，未做任何网络检查
- 位置: `global/base.go:43-51`（真正的检查代码在 46-49 行被注释）
- 现象: 函数只打印“正在检查网络连接… / 网络连接正常”，无论网络是否可用都报告正常。
- 证据: `TestGlXNetworkCheckImplement`（断言输出只含打印文案、无真实调用）。
- 影响: `@network_check` 给用户虚假的成功结论，故障排查被误导。
- 建议: 恢复 `browser.GetFirstTabWs()` 或使用可注入的 net 检查，并返回 error。

## [P2] INI 全局键被 DEFAULT 段重复写入
- 位置: `global/conf.go:77-98`（`cfg.Section("")` 与 `cfg.Sections()` 对 DEFAULT 段重复处理）
- 现象: 全局键同时以 `name` 与 `DEFAULT.name` 两种形式进入 `interpreter.Const`，字典中出现重复数据。
- 证据: `TestGlXReadINIToConf` 输出 `customMap = map[DEFAULT.cn ... cn ...]`，断言包含 `DEFAULT.*` 键。
- 影响: 配置键空间污染、体积膨胀；按 `DEFAULT.name` 读取会得到非预期别名。
- 建议: 遍历 sections 时跳过 `cfg.Section("")` 的对象，或仅处理 name != "DEFAULT"。

## [P2] cron 解析不做范围校验，越界值生成错误中文描述
- 位置: `global/cron.go:79-89`（parseStep 允许 `*/0`）、`127-134`（单值 Atoi 后无 0-59/0-23/1-31 校验）、`194-208`（CronToChinese 直接拼接）
- 现象: `99 月` 输出 `99月`；`*/0 * * * * *` 输出 `每0秒执行一次`；`0-99` 输出 `0至99月`，均不报错。
- 证据: `TestGlXParseSingleValue`（`99月`）、`TestGlXCronToChinese` 末尾（`每0秒执行一次`）。
- 影响: 非法表达式被“成功”转换为中文描述并可能进入调度器，实际触发时间错误。
- 建议: 按 `CronField.Min/Max` 校验单值/范围/枚举/步长，非法时返回 error。

## [P2] 周字段越界映射缺失，生成空周名/空范围终点
- 位置: `global/cron.go:67-75`（weekChineseMap 仅 0-6）、`104-108`、`117-118`、`131-133`
- 现象: `7` 周输出空串；`0-7` 输出 `周日至`；`0-8,7` 之类枚举会得到空片段。
- 证据: `TestGlXParseSingleValue`（`周越界映射缺失`、`周范围越界`）。
- 影响: 描述不可读，且越界值被当作合法调度。
- 建议: 先做 0-6 范围校验，非法直接报错。

## [P2] IsDomainOrIP 把带端口的 IP 误判为非法
- 位置: `runner/global_analysis.go:142-149` 与 `161-179`
- 现象: `127.0.0.1:8080` 先 `net.ParseIP` 失败，剥端口后未重新 ParseIP，末段 `"1"` 长度小于 2 被判定 false；而 `example.com:443` 返回 true。
- 证据: `TestRnXIsDomainOrIP`（`127.0.0.1:8080` 断言 false，记录缺陷）。
- 影响: `@network_check 127.0.0.1:8080` 这类常见写法被拒绝（并触发 os.Exit(0)，见 P1）。
- 建议: 剥端口/协议后先重试 ParseIP，再走域名规则；末段长度规则不应作用于 IP。

## [P2] IsDomainOrIP 接受含空格与非法字符的“域名”
- 位置: `runner/global_analysis.go:170-181`
- 现象: `exa mple.com` 返回 true；`user@example.com`、`256.256.256.256` 也返回 true；注释声称“不包含空格”但代码未实现。
- 证据: `TestRnXIsDomainOrIP`。
- 影响: 非法参数被传给 NetworkCheckImplement；校验形同虚设。
- 建议: 使用 `net.ParseIP` / 域名正则（含空白、非法字符、长度、端口范围校验）。

## [P2] isExpression 的语句前缀表带尾空格，TrimSpace 后永远不匹配
- 位置: `runner/runREPL.go:176-186`
- 现象: 列表元素为 `"break "`、`"continue "`、`"while "`、`"func "`，而输入先 `TrimSpace`，因此 `break`/`continue`/`while`/`func` 语句被误判为表达式；仅 `var `、`if `、`for `、`print(` 生效。
- 证据: `TestRnXIsExpression`（`break `、`continue `、`while `、`func ` 断言 true 并注明缺陷）。
- 影响: REPL 会把控制流语句当表达式处理（虽当前因 P1 表达式结果不输出而未暴露）。
- 建议: 语句列表改为不含尾空格，或改用 `strings.HasPrefix(trimmed, "break")` 等完整 token 判断。

## [P2] executeCode / runScript 的 err != nil 分支不可达
- 位置: `runner/runREPL.go:137-141`、`runner/runScript.go:89-93`
- 现象: `interpreter.Interpret` 的签名虽返回 error，但实现始终 `return nil, nil`；因此“执行错误: %v”两条分支永远不会执行，真正错误只在解释器内打印。
- 证据: 源码 `dsl/interpreter/interpreter.go:234-245`；`TestRnXExecuteCode`/`TestRnXRunScript*` 均无法构造 err 分支（未伪造覆盖）。
- 影响: 错误无法回传给 runner；覆盖率与可维护性受损。
- 建议: Interpret 汇总 `i.errors` 并返回 error，或删除死分支。

## [P3] 单字段步长优化丢失其它字段语义
- 位置: `global/cron.go:150-183`
- 现象: 只有“恰好一个非 * 字段且是步长”才走简洁描述；`0 */5 * * * *` 输出 `在0秒、每5分执行一次`（语义应为每 5 分），而 `*/5 * * * *` 输出 `每5分执行一次`。
- 证据: `TestGlXCronToChinese`（`6位每5分带秒0` 断言当前文案）。
- 影响: 同一语义因是否写秒字段得到不同的、别扭的中文描述。
- 建议: 识别“其余字段均为 * 或等价默认值”的组合，统一输出“每N分”。

## [P3] 提示信息无换行、拼写错误
- 位置: `global/cron.go:146`、`global/cron.go:204-207`、`global/conf.go:26`、`global/conf.go:32/60/104`
- 现象: `fmt.Printf("无效格式！...当前：%d位", ...)` 无 `\n`，连续非法表达式输出粘连；`解析JOSN失败`、`[Wring]` 拼写错误；`Wring` 不利于用户检索。
- 证据: `TestGlXCronToChinese` 非法用例的 `go test` 输出可见 `...当前：0位无效格式！...当前：4位...` 粘连。
- 影响: 日志可读性差、文档/检索不一致。
- 建议: 统一 `Println`/带换行，修正为 JSON、Warning。

## [P3] 重复 as 只告警、调用方无法感知
- 位置: `global/conf.go:31-34`、`59-62`、`103-106`
- 现象: `interpreter.Const` 已存在同名常量时打印 `[Wring] 全局常量X已被定义.` 后直接 return，不覆盖也不返回错误。
- 证据: `TestGlXReadJsonToConf/重复as只告警不覆盖`、`TestGlXReadYamlToConf/重复as...`、`TestGlXReadINIToConf/重复as...`。
- 影响: 用户写了 `as=` 却没生效，脚本后续读取旧值，难以排查。
- 建议: 返回 error 或明确文档说明重复定义被忽略。

## [P3] ChromeCheckImplement 失败 os.Exit(0)，且 FindChrome 可能长时间阻塞
- 位置: `global/base.go:34-41`；`browser/chrome_bin_find.go:16-27`（PowerShell/WMI 查询）
- 现象: 未找到 Chrome 时打印提示后 os.Exit(0)；`findChromeByWMIReliable` 会启动 PowerShell 查 WMI，可能耗时/卡住。
- 证据: 无法自动化（按规则禁止触发弹窗/阻塞 UI），本测试未调用；`TestGlXNetworkCheckImplement` 仅覆盖同文件空实现。
- 影响: `@chrome_check` 失败退出码 0；CI 中可能长时间无响应。
- 建议: 返回 error、给 FindChrome 增加超时与纯路径探测开关。

## [P3] 二次 @cron 注册被 sync.Once 静默忽略
- 位置: `global/cron.go:35-47`、`runner/global_analysis.go:80-85`
- 现象: `globalAnalysis` 检测 `IsRegisterCron` 后只打印 `[Wrong]已设置过@cron,只能设置一次。`，仍调用 `RegisterCron`；`NewCronPerformance` 的 `sync.Once` 使第二次 Arg 不再更新，但 `IsRegisterCron` 早已为 true，配置实际未生效且无错误返回。
- 证据: `TestGlXRegisterCron`（第二次 `NewCronPerformance` 不覆盖 Arg）。
- 影响: 用户改 cron 表达式不生效，只能重启进程。
- 建议: 二次注册直接 return error 或支持覆盖并重置调度。

## [P3] 脚本读取失败/后缀错误时进程仍成功退出
- 位置: `runner/base.go:75-83`（return）、`cmd/main.go:37`（main 正常返回）
- 现象: 二进制收到不存在/后缀错误的脚本时打印“无法读取文件”后 return，最终 exit code 0。
- 证据: `TestCmXE2E/脚本不存在`、`TestCmXE2E/错误后缀`（均断言当前 exit=0）。
- 影响: 自动化调用方无法判断脚本是否真正执行。
- 建议: 让 Run 返回 error，main 以非 0 退出。

## [P3] VERSION 0.0.3 与 README 0.0.1 不一致
- 位置: `runner/base.go:17`（`VERSION = "0.0.3"`）；`README.md:87`、`README.md:100`、`README.md:121`（0.0.1）
- 现象: `-v`/`-h` 输出 v0.0.3，README 的启动横幅、帮助与示例仍写 v0.0.1。
- 证据: `TestRnXConstants`、`TestCmXPrintVersion`、`TestCmXE2E/版本参数`（断言 v0.0.3）；README 行号由 `Select-String` 定位。
- 影响: 用户按 README 核对版本会困惑；发布说明不可信。
- 建议: 统一版本来源（ldflags 注入）并同步 README。

## [P3] REPL 辅助逻辑/全局状态问题
- 位置: `runner/runREPL.go:250-255`（printErrors 未被任何代码调用）、`274-279`（clearScreen 仅打印 50 个空行）、`265-269`（env/variables 未实现）、`20`（`interpreter.IsREPL = true` 后从不恢复）、`96-106`（countChars 按字节计数，字符串/注释中的括号会干扰续行判断）
- 现象: 死代码与未实现功能；REPL 结束后 IsREPL 仍为 true，影响同进程后续脚本模式（错误会改为“不退出”而非 os.Exit）；`print("}")` 使 braceCount 减 1，可能提前结束多行输入。
- 证据: `TestRnXPrintErrors`、`TestRnXClearScreen`、`TestRnXHandleSpecialCommands` 覆盖行为；countChars 干扰为源码分析（未构造 REPL 多行字符串用例）。
- 影响: 可维护性差；库模式/测试进程全局状态被污染；多行字符串输入体验异常。
- 建议: 删除/使用 printErrors；用 ANSI 清屏；补 env 功能；REPL 退出前恢复 IsREPL；括号统计跳过字符串与注释。

## 无法自动化覆盖的区域（非缺陷，仅说明）
- `browser.FindChrome()` / `global.ChromeCheckImplement`：会执行 PowerShell/WMI 查询，可能长时间阻塞，按规则禁止触发，`TestGlXChromeCheckImplement` 不存在。
- `runScript` 的 cron 分支：`c.Start(); select{}` 会永久挂起，未在测试进程内触发（缺陷见 P1）。
- `Run()` 无参数分支：`signal.Notify + <-utils.SigChan + os.Exit(0)`，由 `cmd/zz_main_test.go` 的子进程 E2E 覆盖（exit / 立即 EOF / 表达式输入三种 stdin）。
- `os.Exit(0)` 类错误路径（conf 读取失败、globalAnalysis 缺参）：按任务要求未在测试进程触发，仅记录；其中未知指令与 @conf_json 缺 "=" 已用子进程隔离验证。
