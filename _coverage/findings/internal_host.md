# internal/host 测试缺陷记录

- 测试文件: `internal/host/zz_host_test.go`（前缀 `ihX`，只新增测试，未改任何生产代码/go.mod）
- 运行命令: `$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'; go test ./internal/host -p 1 -parallel 2 -timeout 180s -count=1`
- 覆盖率: 全包 53.3%（280/525）；排除 `dialog_box.go` + `system_box.go`（模态 UI 无法自动化）后 96.3%（263/273）
  - file.go 180/181 (99.4%)、info.go 25/27 (92.6%)、network.go 1/1、zip.go 57/64 (89.1%)
  - dialog_box.go 5/172 (2.9%)、system_box.go 12/80 (15%，全部来自包级变量初始化)
- `go vet ./internal/host` 非零退出（生产代码既有告警，见下）；新增测试文件未引入新的 vet 告警。
- 结论: 测试全绿；以下缺陷只记录不修复。

## [P1] CopyFile 自复制会清空源文件（静默数据丢失）
- 位置: `internal/host/file.go:321-344`（`copyFile`），导出入口 `internal/host/file.go:305-318`
- 现象: `CopyFile(p, p)` 时先 `os.Open(src)`，随后 `os.Create(dst)`（同一路径）截断文件，`io.Copy` 读到 0 字节；函数返回 nil，源内容永久丢失
- 证据: `TestIhXCopyFile` — 断言 `CopyFile(self,self)` 返回 nil 且 `self.txt` 内容变为 `""`
- 影响: 用户/脚本把文件复制到自身路径时静默丢数据
- 建议: 复制前用 `os.SameFile` 判断同一文件，相同则直接返回或报错

## [P2] formatSize 对 ≥1PB 输入数组越界 panic
- 位置: `internal/host/file.go:146-157`（第 156 行 `[]string{"K","M","G","T"}[exp]`）
- 现象: 单位表只有 4 项，`exp >= 4` 时索引越界 panic
- 证据: `TestIhXFormatSize` — `formatSize(1<<50)` 捕获到 panic
- 影响: 目录总大小或单文件大小达到 1PB（或恶意构造）时进程崩溃
- 建议: 增加 P/E 单位或对 exp 做上界保护，溢出时返回 T 单位

## [P2] GetDirInfo 传入文件路径不返回 error，返回误导性结果
- 位置: `internal/host/file.go:177-206`
- 现象: `os.Stat` 成功（路径是文件）后，`os.ReadDir` 的错误被静默忽略，返回 `isdir=false`、`filecount/dircount/count` 全 0；调用方无法区分"文件"与"空目录"
- 证据: `TestIhXGetDirInfo` — 文件路径返回 err==nil、count==0
- 建议: `!stat.IsDir()` 时返回错误，或返回明确类型标志

## [P2] Zip 源不存在时提前创建目标 zip，留下合法空归档
- 位置: `internal/host/zip.go:12-28`
- 现象: 先 `os.Create(dstZip)` 再 `os.Stat(src)`；源不存在时返回 error，但目标 zip 已创建（`zip.Writer.Close` 写出 EOCD，成为可被 `Unzip` 成功解压的空 zip）
- 证据: `TestIhXZipUnzipErrors` — `Zip(不存在源, ghost.zip)` 返回 error 但 `ghost.zip` 存在；本轮发现 `Unzip(ghost.zip)` 返回 nil（因此测试改用 `missing.zip` 断言）
- 影响: 上层把"zip 文件存在"误判为压缩成功；空归档被静默接受
- 建议: 先 `os.Stat(src)` 成功后再创建目标文件

## [P3] CheckPath 对不存在路径返回类型 2（目录），与真实目录不可区分
- 位置: `internal/host/file.go:16-32`
- 现象: `os.Stat` 失败一律返回 `(path, 2)`
- 证据: `TestIhXCheckPath` 用例"不存在默认为目录"
- 建议: 用 0 或 error 表示不存在

## [P3] Ping 不校验 IP 字面量，非法名称会走真实 DNS 且阻塞约 2.7s
- 位置: `internal/host/network.go:9-11` → gathertool `req.go:407` `net.Dial("ip4:icmp", ip)`
- 现象: 首轮实测 `Ping("not-an-ip")` 触发 DNS 解析，耗时 2.697s 才报错；不是快速参数校验
- 证据: 首轮 `go test ./internal/host` 输出 `Ping("not-an-ip") 耗时 2.6971115s`（因违反"禁止真实外网"，最终测试改用 `""`、`127.0.0.1:80` 等不会触发 DNS 的输入）
- 建议: 调用前 `net.ParseIP` 校验，拒绝非字面量地址

## [P3] calcDirSizeParallel 使用包级 channel/WaitGroup，非并发安全
- 位置: `internal/host/file.go:76-107`（第 105 行重置 `lsSizeChan`）、`internal/host/file.go:110-137`
- 现象: 并发调用时两次调用会互相 close/重置同一 `lsSizeChan` 并复用 `lsWg`，可能丢结果或 panic；CLI 中 `LS` 逐目录串行调用，暂未暴露
- 证据: 静态分析；`TestIhXCalcDirSizeParallel` 仅验证串行可重复调用（两次均 350 字节）
- 建议: 每次调用创建局部 channel/WaitGroup，或用 mutex 串行化

## [P2] TipBox 省略 iconType 会 index out of range
- 位置: `internal/host/system_box.go:149-153`（第 151 行 `icon := iconType[0]`）
- 现象: `TipBox(title, msg)` 无第三参数直接 panic；`InfoTipBox` 等内部调用有传参所以未暴露
- 证据: 静态分析；无法自动化（`TipBox` 内部调用 `MessageBoxW`，模态阻塞）
- 建议: 默认图标兜底

## [P3] dialog_box.go 存在 go vet unsafe.Pointer 告警（无法在本轮修复）
- 位置: `internal/host/dialog_box.go:385,387`
- 现象: `(*CREATESTRUCT)(unsafe.Pointer(lParam))`、`(*DialogData)(unsafe.Pointer(createStruct.LpCreateParams))` 被 vet 报 `possible misuse of unsafe.Pointer`
- 证据: `go vet ./internal/host` 输出（非零退出）:
  ```
  internal\host\dialog_box.go:385:36: possible misuse of unsafe.Pointer
  internal\host\dialog_box.go:387:31: possible misuse of unsafe.Pointer
  ```
- 影响: 静态检查门禁失败；指针语义依赖 Windows 内存布局
- 建议: 规范 uintptr→unsafe.Pointer 转换，或加 windows 构建标签/豁免说明

## 无法自动化的区域（逐条）
1. `SystemConfirmBox`/`MessageBox`/`TipBox`/`SystemExitBox`（`system_box.go:64-161`）：内部调用 `MessageBoxW` 模态阻塞等待用户点击，测试进程会永久挂起 → 严禁调用，只测了 `ThreeButtonDialog` 构造器/Set 方法。
2. `ThreeButtonDialog.Show`（`system_box.go:250-309`）：同上。
3. `ShowCustomDialog`/`wndProc`/`registerWindowClass`/`createHighQualityFont`（`dialog_box.go:237-745`）：需要真实窗口消息循环与桌面会话，非阻塞构造器之外未测。
4. 未覆盖的具体分支：`GetHostName` 的 `os.Hostname` error 分支（`info.go:47-49`）、`GetInterfaceInfo` 的 `v.Addrs` error 分支（`info.go:74-75`）、`SearchFilesDir` 递归 walk 失败 continue（`file.go:259-260`）、`zip.go` Walk 回调内 6 个错误分支（`39,45,58,65,72,119,133`）——需要注入文件系统故障/竞态，无法稳定复现。
