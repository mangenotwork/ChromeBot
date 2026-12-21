# internal/host + utils + helper/excel P0/P1 修复报告

- 修复人：host-utils-fixes
- 工作目录：`D:\go\src\github.com\mangenotwork\ChromeBot`
- 范围：仅 `internal/host`、`utils`、`helper/excel` 三包的生产代码与既有测试断言；未改其它包生产代码。
- 环境：Windows，`$env:GOMEMLIMIT='768MiB'`、`$env:GOGC='50'`，`-p 1 -parallel 2 -timeout 180s`。

## 结论

findings 中属于本范围的 P0/P1 共 3 条，全部已修复；未发现遗漏的 P0/P1。修复后三包测试全绿
（internal/host 19、utils 30、helper/excel 23 个顶层测试，0 skip / 0 fail），go vet 无新增告警。

## 逐条修复

### 1. [P1] `CopyFile(p, p)` 自复制截断源文件（静默数据丢失）

- 位置：`internal/host/file.go`（`CopyFile`、`copyFile`、`copyDir`）
- 根因：`CopyFile` 先 `os.Stat(src)`，随后 `os.Create(dst)`；同一路径时 dst 在读取前已被截断，`io.Copy` 读到 0 字节且返回 nil。
- 修复：
  - 新增 `sameFilePath(srcInfo os.FileInfo, dst string) bool`：`os.Stat(dst)` 成功时用 `os.SameFile` 判断是否同一文件/目录；目标不存在返回 false。
  - `CopyFile` 在 `os.Stat(src)` 之后、分派到文件/目录复制之前调用该判断，相同则返回 `fmt.Errorf("复制失败：源路径与目标路径指向同一个文件/目录 %s", src)`。
  - `copyFile`、`copyDir` 内部各自重复该保护，保证不经 `CopyFile` 直接调用（包内/测试）时也不会截断或递归复制自身。
- 效果：自复制返回明确 error，源文件/源目录内容保持不变；不会静默清空。
- 测试：`internal/host/zz_host_test.go`
  - `TestIhXCopyFile` 的自复制断言由“返回 nil 且内容被清空”改为“返回 error 且内容仍为 `self-data`”，并新增目录自复制用例（返回 error、`keep.txt` 不变）。
  - `TestIhXErrorBranches` 新增直接调用 `copyFile(p,p)`、`copyDir(d,d)` 的自复制保护断言（均返回 error、内容不变）。

### 2. [P1-1] `clearLogFile` 保留时长单位错误（纳秒误用）

- 位置：`utils/debug_logger.go` `clearLogFile`
- 根因：`modTime.Add(3600 * 24 * time.Duration(std.storageMaxDay-1))` 未乘 `time.Second`，`3600*24` 被当作纳秒，`maxDay=2` 时阈值仅 86.4µs，新日志几乎立即被删。
- 修复：
  - 改为按天计算：`keepDuration := time.Duration(std.storageMaxDay) * 24 * time.Hour`，判定 `now.Sub(item.ModTime) > keepDuration` 才删除。
  - 保留 `maxDay<=0` 原语义：正常流程 `SetLogFile` 会把 `<1` 兜底为 7；若被直接置为 0/负数，则保持“清理所有历史日志”（代码里把负数 `keepDuration` 钳为 0，避免误删未来时间戳文件）。
- 效果：`maxDay=2` 时 200ms 前的新日志保留、72h 前日志清理、未来时间戳保留。
- 测试：`utils/zz_utils_test.go` `TestUtXClearLogFile`
  - 把“200ms 前日志应被删除（缺陷记录）”改为“必须保留”。
  - 新增 `maxDay<=0` 子场景：历史日志清理、未来时间戳保留。

### 3. [P1-2] `ReadExcelToMapRowHead` 在 `rowHead=0` 时切片负下标 panic

- 位置：`helper/excel/base.go` `ReadExcelToMapRowHead`
- 根因：`rowHead<0` 被钳制为 0，随后 `rows[rowHead-1]` 变成 `rows[-1]`；另外单行工作表 + 越界 `rowHead` 钳制到 `len(rows)-1=0` 同样会 panic。
- 修复（参数校验优先，返回 error）：
  - `rowHead < 1` 直接返回 `rowHead 必须 >= 1，实际为 %d` 的 error，不再静默改写语义。
  - 保留原有“`rowHead > len(rows)` 钳制到最后一行”行为；若钳制结果 `<1`（单行工作表无表头行），返回明确 error 而非 panic。
- 兼容性：仓库内唯一生产调用方 `dsl/builtins/excel_fn.go` 只在 `rowHead != 0` 时调用，且正数才进入该函数，行为不受影响。
- 测试：`helper/excel/zz_excel_helper_test.go`
  - 删除 `TestXeXReadExcelToMapRowHeadZeroPanic`（把 panic 当预期），替换为 `TestXeXReadExcelToMapRowHeadZeroError`：`0/-1/-5` 均返回 error，单行工作表 + `rowHead=5` 返回 error；原有 `rowHead=1/2/last/over_clamped` 用例保持通过。

### 4. 其它 P1 复核

- `_coverage/findings/internal_host.md`：唯一 P1 为 CopyFile 自复制；`_coverage/findings/utils.md`：P1-1、P1-2 即上述两条；`helper/excel` 条目仅 P1-2。
- `_coverage/findings/lead_audit.md` 中涉及本范围的条目均为 P2/P3（如 `zip.go` 循环 defer、`dialog_box.go` unsafe.Pointer vet 告警、`utils/code_str.go` 文件名清洗等），按约束未修。

## 未修复项（P2/P3，按约束不修）

| 条目 | 原因 |
| --- | --- |
| `internal/host` formatSize ≥1PB 越界 panic、GetDirInfo 对文件路径返回误导结果、Zip 先建目标、CheckPath 类型 2、Ping 无 IP 校验、calcDirSizeParallel 包级 channel、TipBox icon 越界、dialog_box vet 告警 | findings 标注 P2/P3，任务只修 P0/P1 |
| `utils` code_str 转义/cleanPath/SanitizeFileName、SetLogFile 路径拼接、Close 不关句柄、validate_xpath 转义跳过、excel WriteCell 错误忽略、ExcelToSql 拼接、IsValidOrigin 等 | findings 标注 P2/P3 |
| `helper/excel` rowHead > len 的 `>=` 语义、AddChart 图例名、WriteMapToExcel 列序、util.go 死代码/忽略错误 | findings 标注 P3 |

`clearLogFile` 的 P2-2（`std.dir + item.Name` 路径拼接）未改：本次只修 P1 单位问题，路径拼接属 P2，保持原行为。

## 验证

命令（三包，未跑 `go test ./...`）：

```powershell
$env:GOMEMLIMIT='768MiB'; $env:GOGC='50'
go test ./internal/host ./utils ./helper/excel -p 1 -parallel 2 -timeout 180s -count=1
```

结果：

```
ok  	ChromeBot/internal/host	0.683s
ok  	ChromeBot/utils	0.708s
ok  	ChromeBot/helper/excel	1.338s
EXIT=0
```

定向用例（`-v`）均 PASS：

- `TestIhXCopyFile`、`TestIhXErrorBranches`
- `TestUtXClearLogFile`
- `TestXeXReadExcelToMapRowHead`（含 4 个子用例）、`TestXeXReadExcelToMapRowHeadZeroError`

`go vet`：

```
=== vet ./internal/host === EXIT=1
internal\host\dialog_box.go:385:36: possible misuse of unsafe.Pointer
internal\host\dialog_box.go:387:31: possible misuse of unsafe.Pointer
=== vet ./utils === EXIT=0
=== vet ./helper/excel === EXIT=0
```

internal/host 的 2 条告警为 findings 已记录的既有问题（未修改 `dialog_box.go`）；三包均无本次修改引入的新告警。

`gofmt`：本次修改的行均按 gofmt 风格书写，未引入裸 LF/混合换行（file.go、base.go 保持仓库既有 CRLF）。
注意基线本身不是 gofmt 全绿：`gofmt -l ./internal/host ./utils ./helper/excel` 在修改前即会列出
`utils/code_str.go`、`helper/excel/util.go`、`internal/host/network.go`、`internal/host/zip.go`、`internal/host/file.go`、`helper/excel/base.go`（CRLF 文件被 gofmt 标记），
本次未做整文件换行重写，避免产生与缺陷无关的大 diff。

## 改动文件

- 生产代码：`internal/host/file.go`、`utils/debug_logger.go`、`helper/excel/base.go`
- 测试：`internal/host/zz_host_test.go`、`utils/zz_utils_test.go`、`helper/excel/zz_excel_helper_test.go`
- 报告：`_coverage/fixes/host_utils.md`
