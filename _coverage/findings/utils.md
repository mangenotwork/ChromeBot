# utils 包 + helper/excel 包 缺陷清单

> 测试 Agent：utils-tests2（新增测试文件 `utils/zz_utils_test.go`、`helper/excel/zz_excel_helper_test.go`）。
> 只记录不修复；行号以当前工作区为准。下列条目均来自新增测试的真实断言/复现。

## P1 — 主要功能错误 / 数据丢失 / 崩溃

### [P1-1] clearLogFile 保留时长单位错误，新日志几乎立即被删除
- 位置: `utils/debug_logger.go:100`
- 现象: `modTime.Add(3600 * 24 * time.Duration(std.storageMaxDay-1))` 把 `3600*24` 当成纳秒常量相乘，未乘 `time.Second`。`maxDay=2` 时保留阈值仅 `86400 ns = 86.4µs`，任何超过 86.4µs 前写入的日志都会被删除（保留 1 天的语义完全失效）。
- 证据: `TestUtXClearLogFile`：把 `fresh.log` 的 mtime 设为 200ms 前、`future.log` 设为 1 小时后；调用 `clearLogFile()` 后 fresh 被删除、future 保留。首次偶发通过是因为 mtime 落在 86.4µs 内。
- 影响: 日志保留策略失效，运行中生成的日志几乎立即被清理，故障排查证据丢失；且行为依赖文件系统时间戳精度，不可预测。
- 建议: 改为 `modTime.Add(time.Duration(std.storageMaxDay-1) * 24 * time.Hour)`。

### [P1-2] ReadExcelToMapRowHead 参数 rowHead=0 触发切片负下标 panic
- 位置: `helper/excel/base.go:172-179`
- 现象: 只对 `rowHead < 0` 钳制为 0，随后 `headers := rows[rowHead-1]`；`rowHead=0` 时即 `rows[-1]`。
- 证据: `TestXeXReadExcelToMapRowHeadZeroPanic` 复现：`runtime error: index out of range [-1]`。
- 影响: 调用方传 0（“从第一行开始”的常见直觉）直接 panic，进程崩溃。
- 建议: `if rowHead < 1 { rowHead = 1 }`，并对 `rowHead > len(rows)` 的情况返回明确错误。

## P2 — 边界错误 / 错误处理缺失 / 资源泄漏

### [P2-1] 反引号转义插入的 `\"` 会被第二轮双引号正则误当作引号起点
- 位置: `utils/code_str.go:34-47`
- 现象: 先处理反引号（把 `"` 替换为 `\"`），再用正则 `"([^"]*)"` 处理双引号段。插入的 `\"` 中的 `"` 成为双引号匹配起点，吞掉后续正常引号区间，导致区间内单引号不再转义，甚至改写内容。另：反引号内单引号被替换成 `\"`（应为 `\'`），与双引号段的语义不一致。
- 证据: `TestUtXEscapeQuotesInBackticks/backtick_and_double_quote_mixed`：输入 `` `a"b` and "c'd" `` 实际输出 `` `a\"b` and "c'd" ``（`'` 未转义）；`TestUtXEscapeQuotesInBackticksSingleQuoteSemantics`：`` `don't` `` 得到 `` `don\"t` ``。
- 影响: 生成给 Chrome 命令行/脚本的参数被错误转义，单引号语义被破坏，可能造成命令解析错误。
- 建议: 一次扫描状态机完成转义，或先处理双引号段再处理反引号段；单引号统一输出 `\'`。

### [P2-2] SetLogFile 拼接目录与文件名不带分隔符，日志写到目录外
- 位置: `utils/debug_logger.go:80-83`
- 现象: `name = std.dir + name`，未使用 `filepath.Join`；当传入目录不以 `/` 或 `\` 结尾（如 `t.TempDir()` 的返回值）时，文件落在父目录，文件名前粘连临时目录末级名。
- 证据: `TestUtXSetLogFileDirWithoutSeparator`：`SetLogFile(dir, "nolsep", 1)` 后文件位于 `dir+"nolsep_<date>.log"`（即目录外），目录内无日志。
- 影响: 日志写错位置、目录权限假设失效；清理逻辑 `std.dir + item.Name` 同样受影响。
- 建议: 统一用 `filepath.Join(std.dir, name)` 组装路径。

### [P2-3] Close 只改状态不关闭日志文件句柄（Windows 文件被占用）
- 位置: `utils/debug_logger.go:131-135`
- 现象: `Close()` 把 `terminal/outFile/outService` 置 false，但 `std.outFileWriter` 未 `Close()`，句柄一直占用；后续 `SetLogFile` 再次覆盖也不关闭旧句柄。
- 证据: `TestUtXLoggerCloseDoesNotReleaseFile`：`Close()` 后 `os.Remove(logPath)` 返回“being used by another process”；手动关闭句柄后删除成功。
- 影响: 进程长期运行/重复配置日志时句柄泄漏；Windows 下日志文件无法轮转、删除、清理（本套测试的 `t.TempDir` 清理曾因此失败）。
- 建议: `Close` 关闭并置空 `outFileWriter`，`SetLogFile` 覆盖前先关闭旧 writer。

### [P2-4] checkQuoteMatching 的转义跳过后继失效，`'it\'s'` 被误判为未闭合
- 位置: `utils/validate_xpath.go:89-92`
- 现象: `case '\\': idx++` 在 `range` 循环中修改的是局部副本，下一轮仍会处理被转义的引号；注释声称支持 `'it\'s'`，实际把末尾 `'` 当作新开引号，返回“未闭合的单引号”。
- 证据: `TestUtXValidateXPathPureNative/escaped_quote`：`//div[@class='it\'s']` 返回 invalid + 引号错误（合法 XPath 被拒绝）。
- 影响: 含转义引号的合法 XPath 无法通过校验，脚本解析失败。
- 建议: 改为按字节索引的 `for` 循环并显式跳过下一字符，或统一用 `inQuote` 的状态机。

### [P2-5] cleanPath 先 Trim 引号再反转义，破坏 `\"...\"` 形式输入
- 位置: `utils/code_str.go:280-291`
- 现象: `strings.Trim(path, "\"'")` 在替换 `\"` 之前执行，末尾的 `"`（属于 `\"`）被当作多余引号删除，随后反转义只剩孤立反斜杠。
- 证据: `TestUtXCleanPath`：`cleanPath("\"quoted\"")` 实际返回 `"quoted\`（尾部引号丢失、保留 `\`），期望 `"quoted"`。
- 影响: 命令行参数里带转义引号的路径被改坏，可能打开错误路径。
- 建议: 先反转义再 Trim，或直接使用 Windows 命令行参数解析规则。

### [P2-6] SanitizeFileName 未清理 Windows 非法字符且相对路径/尾分隔符处理错误
- 位置: `utils/code_str.go:262-270`
- 现象: 只替换 `HH:MM:SS` 形式的冒号；`* ? | < > "` 全部保留；毫秒部分 `:678` 保留；相对文件名返回时被 Join 成 `.\12-30-45:678.txt`；输入带尾分隔符时 `Dir` truncation 出错，结果重复文件名（`d1\d2\12:00:00\12-00-00`）。
- 证据: `TestUtXSanitizeFileName/millis_remain`、`/windows_illegal_star_question`、`/windows_illegal_pipe_quote`、`/directory_trailing_sep`。
- 影响: 生成的文件名在 Windows 上仍非法、可能创建失败；路径语义错误。
- 建议: 用 `[<>:"/\\|?*\x00-\x1f]` 全量替换 + 处理保留名（CON/PRN 等）；相对路径只清洗 Base 后用 `filepath.Dir` 正确判别。

### [P2-7] WriteCell / WriteRow / WriteColumnCell 忽略 SetCellValue 的错误
- 位置: `helper/excel/base.go:322`、`base.go:480`、`base.go:661`
- 现象: `f.SetCellValue(...)` 的返回值被丢弃，随后 `f.Save()`；非法单元格名等写入失败仍返回 nil。
- 证据: `TestXeXCellOperations`：`WriteCell(path,"Sheet1","bad","x")` 返回 nil（缺陷记录）；随后 `ReadCell(...,"bad")` 报错。
- 影响: 写入失败被当成成功，数据静默丢失；调用方无法感知。
- 建议: 检查每个 `SetCellValue` 返回值并提前返回错误。

### [P2-8] ExcelToSql 直接字符串拼接 SQL，未转义且列顺序随机
- 位置: `helper/excel/base.go:886-896`
- 现象: 值用 `fmt.Sprintf("'%s'", v)` 拼接，`v` 含 `'` 时 SQL 语法错误/可注入；`for k,v := range item` 遍历 map，字段与值顺序每次运行可能不同，生成的列名/值虽然同序但列集合不稳定。
- 证据: `TestXeXSqlConversion` 只验证前缀与数据包含，列顺序无法稳定断言（map 迭代）。
- 影响: 生成的 INSERT 不是可直接执行的 SQL；含引号数据会失败；结果不可复现。
- 建议: 按表头顺序遍历，值做 `''` 逃逸（或改用参数化输出）。

## P3 — 文档/一致性与可维护性

- `utils/validate_xpath.go:15` 空表达式分支错误信息缺少其余分支统一的 `[xpath检查]` 前缀；`TestUtXValidateXPathPureNative` 对此做了分支区分断言。
- `utils/code_str.go:367-379` `IsValidOrigin` 接受 `ftp://` 及其它任意 `xxx://host`（`TestUtXIsValidOrigin` 已固化 ftp=true），与“origin 只应 http/https”不符（lead_audit 亦已提及）。
- `utils/code_str.go:201-260` `ProcessArgs` 只取第一个 `)`，嵌套括号会得到 `f(a,(,b)` 与残留 `)`（`TestUtXProcessArgs/nested_brackets_first_close_wins`）。
- `helper/excel/util.go:16-20` “无任何 sheet 时创建 Sheet1”分支为死代码：excelize 始终至少保留一个 sheet（`DeleteSheet` 在 `SheetCount==1` 时直接返回 nil），无法触发；`TestXeXGetTargetSheetName` 仅覆盖正常/新建分支。
- `helper/excel/util.go:32` `f.NewSheet(sheetName)` 的错误被忽略；非法 sheet 名（如 `bad/name`）不会被创建，函数仍返回该名字，后续 `GetRows` 才报错（`TestXeXBadSheetNameErrors` 覆盖）。
- `helper/excel/base.go:807` AddChart 的 Series `Name` 硬编码为 `<sheet>!$B$1`，若 values 来自 C 列，图例名称错误。
- `helper/excel/base.go:77-80` WriteMapToExcel 以 `data[0]` 的 map 迭代顺序生成表头，列顺序每次运行可能不同，读取方无法稳定依赖列位置。
- `utils/debug_logger.go` 使用 `ioutil.ReadDir`（已弃用）；`SetLogFile` 每次启动一个 2h ticker goroutine 且永不停止，多次调用会累积 goroutine（`TestUtXSetLogFileDefaults`/`TestUtXSetLogFileAndDebugf` 无法覆盖 ticker 触发）。
- `helper/excel/base.go:156-198` `ReadExcelToMapRowHead` 中 `rowHead > len(rows)` 的钳制条件应为 `>=`；`rowHead==len(rows)` 被当作表头行（合法但语义模糊），且 `rowHead=0` 为 P1 panic。
- `helper/excel/base.go:17-38` `ShowExcel` 打开失败时仅 `fmt.Println` 并 return，调用方无法感知（`TestXeXShowExcel` 验证仅打印，不 panic）。
