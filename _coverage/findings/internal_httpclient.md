# internal/httpclient 测试缺陷记录

- 测试文件: `internal/httpclient/zz_rest_test.go`（前缀 `hcX`，只新增测试，未改生产代码/go.mod）
- 运行命令: `$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'; go test ./internal/httpclient -p 1 -parallel 2 -timeout 180s -count=1`
- 覆盖率: rest.go 34/34 = 100%（基线 0%）；测试全绿；`go vet ./internal/httpclient` 通过。
- 环境: 全部使用 `httptest` 本地服务，无真实外网；超时用例因 gathertool 超时粒度只有秒（`gt.ReqTimeOut` 单位秒），用阻塞 handler 让客户端在 1s 处超时。
- 结论: 以下缺陷只记录不修复。

## [P2] HEAD 与 PATCH 分支实际发送 GET
- 位置: `internal/httpclient/rest.go:79-86`
- 现象: `case "head"` 与 `case "patch"` 都调用 `gt.Get`。HEAD 会下载完整 body；PATCH 的 `Body`/`Ctype` 被丢弃，服务端收到 GET
- 证据: `TestHcXDoHeadPatchActuallyGet` — 服务端记录方法为 `GET`，head 的 `HttpResult.Body` 非空，patch 服务端收到 body 为空
- 影响: REST 语义错误；HEAD 白下载响应体；PATCH 请求静默变成幂等 GET，可能造成数据/副作用错误
- 建议: 改用 `gt.Head`/`gt.Patch`，或用 `gt.NewRequest` + `ctx.Do()`

## [P2] 空 URL 直接 panic（进程崩溃）
- 位置: `internal/httpclient/rest.go:63-65` → gathertool `req.go:88-92` `urlStr()` 的 `panic("url is null")`
- 现象: `(&HttpReq{Method:"get", Url:""}).Do()` panic，而不是返回 `HttpResult.Code=0, Error=...`
- 证据: `TestHcXDoEmptyURLPanics`（recover 捕获 panic）
- 影响: 库模式调用方进程被杀；DSL 传入空 url 即崩溃
- 建议: `Do()` 开头校验 `Url` 非空并返回 error

## [P2] 非 2xx（404/500 等）响应体被丢弃
- 位置: `internal/httpclient/rest.go:97-106`；gathertool `StatusCodeMap` 将 404/500 标为 `"fail"`，`"fail"` 分支不读取 body（`context.go:310-314`）
- 现象: 404 时 `HttpResult.Body` 恒为空，只有 `Code=404`；只有不在 map 中的状态码（如 418）才走 default 分支读取 body
- 证据: `TestHcXDoNon2xxAndEmptyBody` — 404 Body 长度 0；418 Body 正常返回 `teapot-body`
- 影响: 调用方无法获取错误响应内容（错误排查、业务错误码丢失）
- 建议: 统一先读取 body，再按状态码分发事件

## [P2] 大写或不支持的 Method 静默失败
- 位置: `internal/httpclient/rest.go:63-88`（switch 只匹配小写且无 default）、`rest.go:108-111`
- 现象: `Method="GET"`、`"trace"` 时 `ctx==nil, err==nil`，最终返回 `Code=0, Error="没有请求成功"`，不区分"方法不支持"
- 证据: `TestHcXDoUnsupportedMethod`（大写 GET/trace 均 Code=0；服务端收到 0 次请求）
- 影响: 大小写差异导致请求静默不发出，排查困难
- 建议: `strings.ToLower(req.Method)`，switch 增加 default 返回明确错误

## [P2] Stress>0 分支不返回任何请求结果
- 位置: `internal/httpclient/rest.go:51-59`、`rest.go:108-111`
- 现象: 压测 `stressObj.Run()` 执行完后 `ctx` 仍为 nil，函数返回 `Code=0, Error="没有请求成功"`；压测的耗时/状态码统计无法通过 `HttpResult` 回传
- 证据: `TestHcXDoStress` — 服务端确实收到 1 次 GET，但 `Do()` 返回 error、Code=0
- 影响: 压测结果不可用，调用方误判失败
- 建议: 返回压测汇总结构（状态码分布、平均耗时）或明确区分"压测模式"

## [P3] HttpResult.Cookie 字段从不填充（Set-Cookie 丢失）
- 位置: `internal/httpclient/rest.go:24-31`（字段）、`rest.go:97-106`（构造结果时未赋值）
- 现象: 服务端 `Set-Cookie` 不会出现在 `HttpResult.Cookie`，该字段恒为空
- 证据: `TestHcXDoGet` — 断言 `res.Cookie == ""`（记录现状）；另 gathertool `req.go:312-315` 的 `if err != nil { client.Jar = jar }` 条件写反，cookie jar 实际未启用
- 建议: 用 `ctx.Resp.Cookies()` 填充字段；同时修 jar 赋值条件

## [P3] HttpResult.Header 是反射转储字符串，不是原始响应头
- 位置: `internal/httpclient/rest.go:104` `gt.Any2String(ctx.Resp.Header)`
- 现象: Header 为 gathertool 反射格式化的多行 map 字符串（形如 `{\n  X-Echo: ["echo-123"]...}`），不稳定、无状态行、无法按 HTTP 头解析
- 证据: `TestHcXDoGet`（断言包含 `X-Echo`/`echo-123`，实际格式为反射转储）
- 建议: 使用 `httputil.DumpResponse(resp, false)` 或规范的 `key: value` 拼接

## 备注（非缺陷/实现约束）
- `Timeout` 字段类型为 `gt.ReqTimeOut`（单位秒），最小超时 1s，因此超时用例耗时约 1s（用阻塞 handler，不使用长时间 `time.Sleep`）。
- `Proxy` 分支已覆盖：`gt.ProxyUrl` 指向本机已关闭端口时立即返回错误（`TestHcXDoProxy`）。
- 连接失败、非法 URL、空 body、query/header/cookie/json/form body 均有正向+断言覆盖。
