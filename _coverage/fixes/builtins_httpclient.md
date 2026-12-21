# dsl/builtins 与 internal/httpclient P0/P1 修复记录

- 修复范围：`dsl/builtins`（host_fn/time/chrome/http/host）与 `internal/httpclient`（rest）。
- 约束：未修改其他包生产代码；导出 API 未变；未顺手修复 P2/P3。
- 测试命令（均带 `$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'`，`-p 1 -parallel 2 -timeout 180s`）：
  - `go test ./dsl/builtins -p 1 -parallel 2 -timeout 180s -count=1`
  - `go test ./internal/httpclient -p 1 -parallel 2 -timeout 180s -count=1`
  - `go vet ./dsl/builtins ./internal/httpclient`

## 逐条修复

### 1. 端口扫描一次性创建 65536 个 goroutine（P1）
- 位置：`dsl/builtins/host_fn.go:15-16`（`hostSearchPortWorkers = 256`），`host_fn.go:69-92`（`hostSearchPort`），`host_fn.go:94-146`（`scanPortRange`）。
- 做法：删除 `gt.NewQueue` + 65536 goroutine 的写法，改为固定 256 个 worker：
  - 无缓冲 `jobs` channel 由独立生产者按序投递 `startPort..endPort`；
  - 每个 worker `for port := range jobs` 执行 `net.DialTimeout("tcp", net.JoinHostPort(...), 4s)`；
  - `sync.WaitGroup` 等待全部 worker 退出后关闭 `results`，主 goroutine边扫描边收集开放端口；
  - 结果语义保持：开放端口仍以 `ip:port 开放` 打印，关闭端口（连接被拒绝）立即返回，扫描完成后打印“端口扫描完成！！！”；
  - 额外补充空 `ip` 参数校验。
- 测试：`TestBiXHostPortScanGuard` 改为用本机临时监听端口验证 `scanPortRange`：固定 worker pool 能发现开放端口、`workers=0` 会规整为 1、越界/倒置范围直接返回空、空 ip 返回 error；完整 65536 扫描仍不在自动化测试中执行（资源/时间约束）。

### 2. getGoTimeFormat 先 ToUpper 破坏 mm/ss（P1）
- 位置：`dsl/builtins/time.go:171-197`（token 表），`time.go:201-237`（`getGoTimeFormat`）。
- 做法：保留原始大小写，不再 `ToUpper`；优先精确查 `timeFormatMap`，未命中时按当前下标做“最长 token 匹配”逐段转换，不用 `ReplaceAll`：
  - `YYYY/yyyy` → `2006`；`YY/yy/y` → `06`；
  - `MM`/`M`/`m` → 月份（`01`/`1`/`1`）；
  - `mm` → 分钟（`04`）；
  - `DD`/`D`/`dd`/`d` → 日期（`02`/`2`/`02`/`2`）；
  - `HH`/`H` → 24 小时制（`15`）；`hh`/`h` → 12 小时制（`03`/`3`）；
  - `ss`/`s` → 秒（`05`/`5`）；`SSS` → `000`。
- 验证结果：`HH:mm:ss` → `15:04:05`，`YYYY-MM-DD HH:mm:ss` → `2006-01-02 15:04:05`，`YYYYMMDDHHmmss` → `20060102150405`；单字符 `m` 为月、`mm` 为分钟。
- 测试：`zz_bi_time_test.go` 删除“输出残留 SS”的旧缺陷断言，改为断言正确格式；更新 `yyyy-mm-dd` 期望为 `2006-04-02`（小写 mm=分钟），新增 `yyyy-MM-dd`、`mm`、`m`、`hh:mm:ss`、`YYYYMMDDHHmmss` 等用例。

### 3. processArgs 死循环 / 未注册函数 nil fn panic（P1）
- 位置：`dsl/builtins/chrome.go:635-740`，关键修改在 `chrome.go:677-707`。
- 做法：
  - 左括号前 token 不含 `=`（`SplitN` 只有 1 段）时，不再卡在同一个 `args[i]=="("`：把 `prev + "(" + inner + ")"` 按原样追加并 `i = rightIdx + 1`。
  - `GetFunc` 后检查 `has` 与 `fn != nil`；未注册函数打印 `[Chrome]函数不存在: ...，已跳过参数 ...`，跳过该参数并推进下标，不再调用 nil 函数。
- 测试：`zz_bi_chrome_test.go` 仅按 lead 授权修改 `TestBiXProcessArgs` 的 processArgs 部分：未知函数由“期望 panic”改为“正常返回且跳过”；新增“左括号前 token 无 `=` 不死循环、原样保留”用例。未触碰 MatchDemoContent 相关断言（由 browser 修复负责人处理）。

### 4. http 语句首参类型断言 / 缺 url panic（P1）
- 位置：`dsl/builtins/http.go:31-89`。
- 做法：
  - `len(args)==0`、`args[0]` 既不是 `map[string]interpreter.Value` 也不是 `interpreter.DictType` 时返回 error；
  - `method` 缺失/非字符串/空字符串返回 error（支持 string 与 `*ast.String`）；
  - `url` 缺失/非 string/`*ast.String`/全空白返回 error；
  - 不再走 `interp.ErrorMessage`（该函数在非 REPL 下会 `os.Exit`），统一 `return nil, fmt.Errorf(...)`，从入口阻止空 URL 进入 gathertool 的 `panic("url is null")`。
- 测试：`zz_bi_http_test.go` 中“缺 url”由 recover 期望 panic 改为期望 error；新增非字典、缺 method、method 非字符串/为空、url 非字符串/为空等 error 断言；head/patch 断言改为真实方法。

### 5. host file 的 c=/w=/a= 参数接错（P1）
- 位置：`dsl/builtins/host.go:240-261`（c），`host.go:358-395`（w/a）。
- 做法：
  - `c=<path>` 改用 `cArg`（不再误用空的 `infoArg`）：目标已存在目录或以路径分隔符结尾时 `CreateDir`，已存在文件只提示不截断，其他路径 `CreateFile`；
  - `w=<path> from=<var>` 不再对 `fromArg` 调 `host.CheckPath`（`from` 是变量名），改用 `GetVar(fromArg)` 取值后 `WriteFileOverwrite(wArg, content)`；
  - `a=<path> from=<var>` 同样改用 `GetVar(fromArg)`，并修正为 `AppendToFile(aArg, content)`（不再复用空的 `wArg`）。
- 测试：`zz_bi_host_test.go` 更新 w/a/c 断言：w 按 from 变量覆盖写、a 在 base 后追加、c 创建文件且重复执行不截断、c 以分隔符结尾创建目录。

### 6. HEAD/PATCH 退化为 GET、空 URL panic、未知方法静默失败（P1）
- 位置：`internal/httpclient/rest.go:35-104`。
- 做法：
  - `Do()` 入口检查 `strings.TrimSpace(req.Url)==""`，直接返回 `Code=0, Error=请求url不能为空`；
  - `case "head"` 使用 `gt.Head(req.Url, arg...)`；
  - `case "patch"` 使用 `gt.Request(req.Url, "PATCH", req.Body, req.Ctype, arg...)`（`gt.Patch` 不发送 body），并把 `ctx.Err` 转成返回值 error；
  - `switch` 增加 `default`，返回 `Error=不支持的请求方法: xxx`，不再静默“没有请求成功”；
  - `HttpResult` 字段（Code/Body/Header/Cookie/ReqTime/Error）结构保持不变。
- 测试：`zz_rest_test.go` 的 `TestHcXDoHeadPatchActuallyGet` 改为 `TestHcXDoHeadPatch`，断言服务端收到 HEAD/PATCH、HEAD body 为空、PATCH 携带 body 与 Content-Type；`TestHcXDoEmptyURLPanics` 改为 `TestHcXDoEmptyURL` 断言返回 error 且不 panic；新增 `TestHcXDoPatchConnectionFailure` 覆盖 `ctx.Err` 转 error 分支；保留 `TestHcXDoUnsupportedMethod`（大写 GET/trace 仍返回明确 error、服务端 0 次请求）。

## 测试与覆盖率结果

| 包 | 修复前 | 修复后 | 结果 |
|---|---|---|---|
| `dsl/builtins` | 78.6% (`_coverage/profiles/builtins_before_fixes.cover`) | 79.5% (`_coverage/profiles/builtins_after.cover`) | 全绿 |
| `internal/httpclient` | 100.0% (`_coverage/profiles/httpclient_before_fixes.cover`) | 100.0% (`_coverage/profiles/httpclient_after.cover`) | 全绿 |

- `gofmt -l`：本次修改的 11 个文件均无输出（已格式化）。
- `go vet ./dsl/builtins ./internal/httpclient`：通过，无告警。
- 完整测试输出：`dsl/builtins ok ... 79.5% of statements`；`internal/httpclient ok ... 100.0% of statements`。

## 未修复项及原因

- `internal/httpclient` 的 P2/P3 未动：非 2xx 响应体仍被 gathertool 的 `StatusCodeMap` 丢弃、`Stress>0` 分支仍不返回请求结果、`HttpResult.Cookie` 仍未填充、`HttpResult.Header` 仍是反射字符串。按要求不顺手改 P2/P3。
- 大写 `Method="GET"` 仍不视为合法方法（会走 `default` 返回明确错误）。本次只按要求补“未知方法明确报错”，未扩大为大小写归一化，避免改变既有行为/测试语义。
- `dsl/builtins` 其他 P2/P3 未修复：`str` 参数校验、Excel 吞错、chrome scrollpixel 越界、`WebScanExtLinks` 文档参数不一致、`file s` 的 `root` 未登记、`UnicodeDec` 注册名不一致、`http timeout` 单位文档不一致等，均不在本次 P1 清单。
- `MatchDemoContent` 恒空属于 browser 包 P1，按分工由 browser 修复负责人处理；`zz_bi_chrome_test.go` 中该部分未改。
- 端口扫描完整 65536 端口未在自动化测试执行（仍受 4s Dial 超时/时间约束）；测试只覆盖固定 worker pool 的小范围行为。
