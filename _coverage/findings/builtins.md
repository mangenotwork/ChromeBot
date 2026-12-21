# dsl/builtins 测试缺陷记录

测试范围：`dsl/builtins`（str/math/json/time/excel/http/host/system/chrome/chrome_fn/chrome_cdp/builtins）。
新增测试：`dsl/builtins/zz_bi_{str,math,json,time,excel,http,host,chrome,register}_test.go`。
覆盖率（语句）：改造前 0.0% → 改造后 78.6%（`_coverage/profiles/builtins_before.cover` / `builtins.cover`）。
只记录，不修改生产代码。

## [P1] 端口扫描一次性创建 65536 个 goroutine 并 Dial 65536 个端口
- 位置: `dsl/builtins/host_fn.go:67-114`
- 现象: `host port` / `SearchPort(ip)` 无任何并发上限，`for job:=0; job<65536` 直接起 65536 个 goroutine，每个 Dial 的超时为 4s，端口全关时也会长时间占用大量内存与句柄。
- 证据: 代码审查（`host_fn.go:79-110`）；测试中仅覆盖参数错误分支（`TestBiXHostFnParams`），未执行真实扫描（会违反 §5.1 内存限制）。
- 影响: 稳定性风险，低配机器可能 OOM/卡死；无法在自动化测试内跑通。
- 建议: 改为固定 worker pool（如 100~500 并发）+ 可配置端口范围，并支持超时/取消。

## [P1] getGoTimeFormat 先 ToUpper 再查表，所有含 mm/ss 的时间格式被破坏
- 位置: `dsl/builtins/time.go:163-204`（关键 `time.go:165`）
- 现象: `strings.ToUpper(inputFormat)` 后 `timeFormatMap` 的键（含小写 `mm`/`ss`）全部无法命中；随后动态替换把分钟错误的替换成月份模板 `01`、`SS` 仍作为字面量残留。
- 证据: `TestBiXTimeGoFormat`：`getGoTimeFormat("HH:mm:ss")=="15:01:SS"`、`getGoTimeFormat("YYYY-MM-DD HH:mm:ss")=="2006-01-02 15:01:SS"`；`TestBiXTimeFormatConvert` 中断言这些文档格式的输出残留 `SS`。
- 影响: 文档主推的 `TimestampToDateAT(ts,"YYYY-MM-DD HH:mm:ss")`、`"YYYYMMDDHHmmss"` 等全部输出错误时间（分钟变成月份、秒显示 `SS`）。
- 建议: 保留原始大小写查表，只对 map 未命中时使用大写归一化；`mm`/`ss` 与 `MM`/`SS` 区分，避免按顺序 ReplaceAll。

## [P1] MatchDemoContent 恒返回空字符串
- 位置: `browser/chrome_demo.go:200-229`（递归处 `224-228`）
- 现象: `MatchContentPrintDOM` 递归调用子节点时丢弃返回值，函数末尾恒 `return ""`；`dsl/builtins/chrome_fn.go:42-60` 的 `MatchDemoContent` 因此永远拿不到 xpath。
- 证据: `TestBiXChromeFnPureHTML`（HTML 含 `<button>首页</button>` 时 `MatchDemoContent` 返回 `""`，而 `MatchDemoContentOP` 能返回 `.../button[1]`）。
- 影响: 文档中的 `MatchDemoContent` 功能完全不可用。
- 建议: 递归时接收并返回子节点结果（参考 `MatchContentDOM:255-260`）。

## [P1] processArgs 在“左括号前一 token 不含 =”时死循环
- 位置: `dsl/builtins/chrome.go:645-716`（`chrome.go:677-714`）
- 现象: 当 `prevList := strings.SplitN(prev, "=", 2)` 长度为 1 时，代码不推进 `i` 也不 break，外层 `for i < length` 会一直处理同一个 `args[i]=="("`。
- 证据: 代码审查；无法写自动化用例（会挂住整个测试进程），仅在 `TestBiXProcessArgs` 中覆盖了带 `=` 的路径。
- 影响: 脚本写错一处参数（如 `chrome foo (...)`) 就会让 ChromeBot 永久卡死。
- 建议: `prevList` 不足 2 段时 `i++` 或 `result = append(result, prev, "(")` 后推进。

## [P1] processArgs 调用未注册函数时对 nil 函数指针调用，直接 panic
- 位置: `dsl/builtins/chrome.go:686-700`
- 现象: `fn, has := interp.Global().GetFunc(funcName)` 之后完全没用 `has`，`fn(fnArgs)` 在函数不存在时 panic。
- 证据: `TestBiXProcessArgs`（`processArgs(interp, []{"click=biXNoSuchFunc","(","a",")"})` 触发 panic，已 recover）。
- 影响: DSL 脚本函数名写错导致进程崩溃。
- 建议: `if !has { 打印错误; 返回 result }`。

## [P1] http 缺 url 时 gathertool.Get("") 直接 panic，杀进程
- 位置: `dsl/builtins/http.go:34`、`http.go:210`（`internal/httpclient/rest.go:65` -> `gt.Get`）
- 现象: `http get to=x` 缺少 `url=` 时 `req.Url` 为空字符串，`gt.Get("")` 内部 `panic("url is null")`，且 builtins 层无 recover。
- 证据: `TestBiXHTTPRequests/缺 url`（panic 已 recover，测试中无法断言返回错误）。
- 影响: 任一漏写 url 的脚本让整个进程被杀，且没有错误返回。
- 建议: 在 `http` 入口校验 url 非空并返回 error；或对 `req.Do()` 做 recover。

## [P1] host file 的 c=/w=/a= 三个写操作参数接错，功能不可用
- 位置: `dsl/builtins/host.go:239-250`（c）、`host.go:359-365`（w）、`host.go:370-390`（a）
- 现象:
  - `c=<path>` 分支把 `cArg` 检查后却调用 `CreateFile(infoArg)/CreateDir(infoArg)`，`infoArg` 为空，创建空路径失败，目标文件/目录不会被创建。
  - `w=<path> from=<var>` 分支用 `GetVar(wArg)`（wArg 是文件路径）而不是 `from` 指定的变量；除非用户预置一个“文件名同名变量”，否则永远提示变量不存在、不写文件。
  - `a=<path> from=<var>` 分支复用了 `wArg`（此时为空）去 `GetVar("")`，追加写入永远不会执行。
- 证据: `TestBiXHostFileReadWrite`（`file c` 未创建文件；`file w` 未写文件、预置同名变量后才写入；`file a` 文件内容保持 `base` 不变）。
- 影响: 文档中文件创建/写入/追加三个核心能力实际不可用。
- 建议: c 分支使用 `cArg`；w/a 分支使用 `fromArg` 查变量并按语义区分覆盖/追加。

## [P1] http head/patch 被实现成 GET
- 位置: `internal/httpclient/rest.go:79-85`（注释为 todo）
- 现象: `case "head"` 与 `case "patch"` 都调用 `gt.Get`，请求方法不是 HEAD/PATCH，body 也不会发送。
- 证据: `TestBiXHTTPRequests/head 当前退化为 GET`、`patch 当前退化为 GET`（服务端记录到 GET）。
- 影响: 压测/接口调用语义错误，接口可能返回与预期不同的结果。
- 建议: 使用支持 HEAD/PATCH 的请求函数（或在 gathertool 侧补齐）。

## [P2] strRegHas 的可选第三个“数值”参数永远不可达
- 位置: `dsl/builtins/str.go:652-679`（入口 `str.go:653` 强制 `len(args)!=2` 即报错）
- 现象: `if len(args) == 3 { ... }` 是死代码；DSL 传 3 个参数直接返回“需要2个参数”。
- 证据: `TestBiXStrRegDelHasFn`（3 参数调用返回错误）。
- 影响: `RegHas(str,"IsNumber2Len",6)` 等文档能力不可用。
- 建议: 入口改为 `len(args)<2 || len(args)>3`，并同时接受 int/int64。

## [P2] RegHas 的 IsIPv4 被错误映射到 IsWindowsPath
- 位置: `dsl/builtins/str.go:647`
- 现象: `"IsIPv4": func(...) bool { return gt.IsWindowsPath(str) }`。
- 证据: `TestBiXStrRegDelHasFn`（`RegHas("C:\\tmp","IsIPv4")==true`）。
- 影响: IP 校验结果完全错误。
- 建议: 改为 `gt.IsIPv4`。

## [P2] strRegDel 返回的是“字符列表”而不是删除后的字符串
- 位置: `dsl/builtins/str.go:591-612`（`list := fn(str)` 返回 string，却用 `for range` 变成 rune）
- 现象: `RegDel("<a>1</a>23","a")` 返回 `["2","3"]`，长度等于剩余字符数；期望返回 `"23"`。
- 证据: `TestBiXStrRegDelHasFn`（断言拼接后为 `23` 才通过）。
- 影响: DSL 里对 RegDel 结果做字符串操作会得到列表，语义不符。
- 建议: 返回 `[]interpreter.Value{fn(str)}`。

## [P2] RegFn 对 RegIPv4 等“非捕获组”正则恒返回空
- 位置: `dsl/builtins/str.go:681-716` 调用 `gt.RegIPv4`，后者 `regFindTxt` 要求子匹配长度 ≥2（`reg_helper.go` 中的 `regFindTxt`）
- 现象: `RegFn("aaa127.0.0.1aa","RegIPv4")` 返回空切片，因为 `RegIPv4` 的正则全是非捕获组，`FindAllStringSubmatch` 只有 1 个元素。
- 证据: `TestBiXStrRegDelHasFn`（当前按空结果断言）。
- 影响: `RegFn` 中 RegIPv4/RegMD5Hex 等一批方法不可用。
- 建议: builtins 侧改用 `RegFindAll`/`FindAllString` 自行摊平，不依赖 gt 的捕获组约定。

## [P2] 多个 str 函数缺少入参校验直接 panic
- 位置: `dsl/builtins/str.go:65-75`（repeat 负数次数 -> `strings.Repeat` panic）、`str.go:160-163`（join 非字符串元素 `v.(string)` panic）、`str.go:426-447`（非法正则 -> `regexp.MustCompile` panic）
- 证据: `TestBiXStrSplitJoinReplace`、`TestBiXStrRegex` 中对应 recover 用例。
- 影响: 脚本可控输入即可让进程崩溃。
- 建议: 校验 count>=0、元素类型、用 `regexp.Compile` 并返回 error。

## [P2] ExcelCellStyle 对 style 字典直接 type assert，缺 key/类型错即 panic
- 位置: `dsl/builtins/excel_fn.go:889-894`
- 现象: `style.(interpreter.DictType)`、`styleDict["fontBold"].(bool)` 等无 ok 检查。
- 证据: `TestBiXExcelImgStyleMergeFormula`（缺 key 即 panic，已 recover）。
- 影响: 样式参数漏字段会崩进程。
- 建议: 逐项 `, ok` 校验并返回 error。

## [P2] excel 部分命令吞掉错误，调用方无法感知失败
- 位置: `dsl/builtins/excel_fn.go:152-157`（ExcelReadList）、`excel_fn.go:179-185`（ExcelReadDict）、`excel_fn.go:307-311`（ExcelGetByCell）、`excel_fn.go:343-347`（ExcelGetByPos）、`excel_fn.go:449-454`（ExcelClearByCell）等
- 现象: 读取失败/路径非法/行列号越界时只 `fmt.Println`，函数返回 `(data, nil)`；只有 ReadRow/ReadCol/WriteRow/DeleteRow 等少数命令返回 err。
- 证据: `TestBiXExcelInfoAndSheet`（不存在文件时 ReadList/ReadDict 返回空数据、err=nil；GetByPos(0,1) 返回 ""、nil）。
- 影响: 脚本无法用返回值判断读写失败，容易静默产生错误数据。
- 建议: 统一返回 err。

## [P2] chrome scrollpixel 参数不是两段时索引越界 panic
- 位置: `dsl/builtins/chrome.go:263-273`
- 现象: 只打印“参数错误”，随后仍访问 `valList[1]`；`scrollpixel=1` 直接 panic。
- 证据: `TestBiXChromeOpGuards` 末尾 recover 用例。
- 影响: 参数写错导致进程崩溃。
- 建议: `len(valList)!=2` 时 return？或填充默认值并终止当前 op。

## [P2] chrome/host 命令参数非字符串即 panic
- 位置: `dsl/builtins/chrome.go:107-111`、`host.go:75-79`（`arg.(string)` 无 ok）
- 证据: `TestBiXChromeCommand`、`TestBiXHostInfoAndName` 中 recover 用例。
- 影响: AST 层若传入 int/变量值就崩溃。
- 建议: 使用 `fmt.Sprintf("%v", arg)` 或类型断言 + error。

## [P2] 文档与实现不一致（功能级）
- `file s=<keyword> root=<path>`：`hostSupport`（`host.go:11-36`）没有 `root`，带 root 的搜索直接报“未知命令”。
  - 证据: `TestBiXHostFileReadWrite`；文档 `_doc/DSL_v0.1.md:910`。
- `WebScanExtLinks(domain, depth)`：实现只接受 1 个参数（`host_fn.go:209-213`），文档 `_doc/DSL_v0.1.md:947-949`。
  - 证据: `TestBiXHostFnParams`、`TestBiXRegisterDocumentedNames`。
- `UnicodeDec`：文档名（`DSL_v0.1.md:384`）与注册名 `UnicodeDecode`（`str.go:29`）不一致，按文档调用会“未定义函数”。
  - 证据: `TestBiXRegisterDocumentedNames`。
- http `timeout` 单位：文档写毫秒（`DSL_v0.1.md:690`），实现 `gt.ReqTimeOut(gt.Any2Int(val))` 是秒（`http.go:167`、`req.go:291-293`）。
- `ExcelSave(arg,path)` 注释顺序与实现 `path,arg` 相反（`excel_fn.go:13` vs `excel_fn.go:55-63`），文档 `DSL_v0.1.md:1003` 也是 path 在前，易误用。

## [P2] ExcelFromJson 拒绝合法 JSON 数组
- 位置: `dsl/builtins/excel_fn.go:1055-1064`（`gt.IsJson` 只按对象解析）
- 现象: `ExcelFromJson(path, "[{\"a\":1}]")` 返回 `false, nil`，数组数据无法写入 Excel；文档只说“json字符串数据”。
- 证据: `TestBiXExcelToFromJson`。
- 建议: 用 `json.Unmarshal` 区分对象/数组，或明确文档仅支持对象。

## [P3] jsonToDict / excelSave 打印类型调试信息到 stdout
- 位置: `dsl/builtins/json_fn.go:25`（`fmt.Printf("%T", args[0])`）、`excel_fn.go:74`（同）
- 现象: 每次调用都向终端输出类似 `map[string]interface {}`/`[]interpreter.Value` 的无换行噪声。
- 证据: 测试输出（`string` 前缀等）。
- 影响: REPL/日志污染。
- 建议: 移除或改为 `utils.Debugf`。

## [P3] 若干错误文案/文档小错误
- `jsonIS` 的错误提示写成 `jsonFind(str, find) str ...`（`json_fn.go:137`）。
- `ExcelDeleteCol` 失败提示为“删除行失败”（`excel_fn.go:708`）。
- 文档 `HourAgo` 示例写成 `DayAgo(4)`（`DSL_v0.1.md:642-645`）。
- `ExcelSheetInfo(path, sheetName)` 文档要求 2 参数，实现 sheetName 可选（`excel_fn.go:232-249`）。

## 无法自动化的区域（逐条）
1. `chrome init`/真实浏览器连接/页面操作成功路径：`chrome.go` 的 opInit、opInfo(FindChrome/GetChromeInfo)、真实 req/click/check 等；测试仅覆盖未初始化时 `DefaultNowTab` 直接返回的安全分支与参数校验。
2. `chrome_cdp.go`（270 条语句仅覆盖 26.7%）/`chrome_cdpfn.go`（43.1%）：除“params 解析失败”和“缺少参数即 break”的守卫分支外，其余分支都向真实 Chrome 发送 CDP 请求，无头环境不可执行。
3. `sysConfirmBox/sysDialogBox/sysInfoTip/sysWarningTip/sysErrorTip/sysSuccessTip` 的有效参数路径会弹出模态框；`sysExitBox`（直接调 SystemExitBox）与 `sysBoxTest`（ThreeButtonDialog.Show）无参数校验，完全无法自动化。仅测参数校验。
4. `host port` / `SearchPort` 全端口扫描：资源爆炸（见 P1），测试内不执行。
5. `Whois` 真实访问 whois.iana.org:43；`NsLookUp` 仅用 127.0.0.1；外链扫描用 httptest 本地站点。真实外网行为未覆盖。
6. http `stress` 并发压测路径未执行（仅覆盖参数错误分支），避免测试内并发请求。
7. `NowTabMatchDemoContentOP/NowTabGetInputFirstXpath/NowTabGetPoint*` 成功路径依赖当前页签 HTML，需要真实浏览器；只覆盖参数校验。
8. `chrome_fn.go` 74.1%：未覆盖的主要是上述 NowTab* 的 browser.GetHtml 成功分支。
