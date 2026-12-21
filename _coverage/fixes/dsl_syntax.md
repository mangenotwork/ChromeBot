# dsl/lexer + dsl/parser P0/P1 修复报告

- 修复人：dsl-syntax-fixes
- 工作目录：`D:\go\src\github.com\mangenotwork\ChromeBot`
- 范围：仅 `dsl/lexer`、`dsl/parser` 的生产代码与既有测试断言；未改其它包生产代码（`dsl/interpreter` 未动）。
- 环境：Windows，`$env:GOMEMLIMIT='768MiB'`、`$env:GOGC='50'`，统一 `-p 1 -parallel 2`；两包命令固定 `-timeout 120s`，可疑输入的单测先以 `-run` + `-timeout 20s` 隔离验证。
- 依据：`_coverage/findings/dsl_syntax.md` 全部 P0/P1 条目，对照 `_doc/DSL_v0.1.md`（§变量、§字符串）。

## 结论

findings 中本范围的 P1 共 3 条（另加任务单列出的“块语句后分号死循环”1 条，findings 中无独立条目但已复现），共 4 条全部已修复；本范围的 P0 条目为 0。

| 条目 | 结果 |
| --- | --- |
| [P1] UTF-8 标识符按字节拆碎 | 已修复（rune/UTF-8 解码） |
| [P1] 双引号串内单引号截断字符串 | 已修复（按起始引号类型收尾 + 转义逐类还原） |
| [P1] 字面量后接 `(` 让 parsePostfix 死循环 | 已修复（校验被调用者 + 消费 `(` + 返回 nil） |
| [P1] 块语句/语句后紧跟分号死循环 | 已修复（空语句/分号跳过 + 块循环防御性推进） |
| `go test ./dsl/interpreter -run 'TestIntX'` | 通过（未改 interpreter 生产代码） |

测试结果（均为 `-count=1`）：

- `dsl/lexer`：32 个顶层测试全 PASS，0 FAIL，`-cover` 97.3%。
- `dsl/parser`：45 个顶层测试全 PASS，0 FAIL，`-cover` 91.3%。
- `go vet ./dsl/lexer ./dsl/parser`：无告警。
- gofmt：本次改动的 4 个文件（`lexer.go`、`parser.go`、`zz_lexer_test.go`、`zz_parser_test.go`）全部已 gofmt；`gofmt -l` 仍会列出 `dsl/lexer/lexer_test.go`、`dsl/parser/parser_test.go`、`dsl/parser/parser_interactive.go` —— 这 3 个文件是仓库原有的 CRLF 行尾（本次未触碰），属既有告警，非新增。

## 逐条修复

### 1. [P1] UTF-8 标识符被按字节拆碎，中文变量名无法识别

- 位置：`dsl/lexer/lexer.go` 的 `readChar`、`peekChar`、`readIdentifier`、`isLetter`
- 根因：`readChar` 用 `rune(l.input[l.readPosition])` 取单字节，`readPosition++` 只前进 1 字节；`isLetter` 却按 rune 判定。于是 `中`（E4 B8 AD）被拆成“IDENT \xe4 + ILLEGAL \u00b8 + ILLEGAL \u00ad”，`Literal` 是非法 UTF-8 单字节；`readIdentifier` 还会把引号及其内容并进标识符。
- 修复：
  - `readChar`：用 `utf8.DecodeRuneInString(l.input[l.readPosition:])` 解码，`readPosition += width`；`position` 语义保持“当前 rune 的起始字节”，所有切片（`input[position:l.position]`）仍按字节偏移工作。EOF 分支显式 `position = len(input)` 后返回（重复 EOF 的列号递增行为保持原状，见未修复 P3）。
  - `peekChar`：同样按 UTF-8 解码，多字节字符后才是真正的下一个 rune。
  - `readIdentifier`：改为 `for isLetter(l.ch) || isDigit(l.ch) || l.ch == '_'` 的 rune 循环，删除原“引号吞并”分支（标识符只由字母/数字/下划线组成，符合文档 §变量 的命名规则）。
  - 列号现在按字符（rune）计数，中文场景不再出现字节漂移。
- 行为/文档：文档 §变量 写“大小写英文字母、数字、下画线”，本次按任务要求把“Unicode 字母（含中文）”作为合法标识符，是文档的超集；ASCII 标识符、关键字识别完全不变。
- 测试：`dsl/lexer/zz_lexer_test.go`
  - 删除 `TestLexXChineseIdentifierNotSupported`（把字节拆碎当预期），替换为正向的 `TestLexXChineseIdentifier`：`中`、`中文` 均为单个 IDENT 且 Literal 为完整 UTF-8；`变量1_中abc`、`var 变量 = 1`、`ä` 合法；`中 文` 的列号为 1、3（按 rune）；中文句号 `。` 仍为 ILLEGAL。
  - `TestLexXReadIdentifierDirect` 中 `abc"x y"def`/`abc'x'y` 的期望由“吞并整段引号”改为“在引号处终止，返回 abc”。

### 2. [P1] 双引号字符串内的单引号会截断字符串

- 位置：`dsl/lexer/lexer.go` 的 `readString`、`unescapeString`
- 根因：`readString` 对 `"`、`'`、`` ` `` 一律当结束符；`unescapeString` 把 `\'`、`\"`、`` \` `` 统一归成 `"`。
- 修复：
  - `readString` 先记住 `quote := l.ch`，循环中只有 `l.ch == quote` 才结束；`\` 转义时跳过下一个 rune（转义后的引号不再误判为结束符），末尾转义遇 EOF 也跳出，保证前进。未闭合字符串仍保持原行为（P2，见未修复项）。
  - `unescapeString`：`\"`→`"`、`\'`→`'`、`` \` ``→`` ` ``、`\\`→`\`、`\n\t\r\0` 不变，未知转义原样保留。三种引号字符串的嵌套均正确，文档 §字符串 的 `"escaped \"quote\" ... 中文\""` 可用。
- 测试：`dsl/lexer/zz_lexer_test.go`
  - `TestLexXNextTokenStrings`：`"it's here"` 由“STRING it + IDENT s + IDENT here"”改为单个 `it's here`；`'a\'b'` 由 `a"b` 改为 `a'b`；新增 `"don't"`、`'a "b" c'`、反引号内单/双引号（`//*[@id='a'] and "b"`）、`"it\'s"`、`'a\"b'`。
  - `TestLexXReadStringDirect` 新增 `"it's"` 与 `` `//*[@id='a']` ``；`TestLexXUnescapeString` 的 `\'`/`` \` `` 期望改为对应字符。
  - 新增 `TestLexXNoHangOnTrickyInputs`（goroutine + 5s 超时 + token 上限）覆盖多字节字符与三种引号混排、未闭合串、孤立引号等 20 余个输入，词法器不会挂起。

### 3. [P1] 字面量后接 `(` 让 parsePostfix 在同一 token 上无限循环（15s 超时）

- 位置：`dsl/parser/parser.go` 的 `parsePostfix`（`case lexer.TokenLParen`）
- 根因：`parsePostfix` 直接 `expr = p.parseCall(expr)`。`parseCall` 对被调用者不是 `*ast.Identifier` 时 `addError` 后 `return nil` 且不消费 `(`；`parsePostfix` 拿到 nil 后继续循环，当前 token 仍是 `(`，永不前进 → 挂死。
- 修复：
  - `case TokenLParen`：先类型断言被调用者，非 `*ast.Identifier` 时 `addError("函数调用必须是标识符，得到: %T")`，`p.nextToken()` 消费 `(`，并 `return nil`；是标识符才进入 `parseCall`，`parseCall` 返回 nil（如缺 `)`）时同样 `return nil`，不再把 nil 送回循环。
  - `case TokenLBracket`（`parseIndex` 返回 nil）、`case TokenInc/TokenDec`（`parsePostfixExpr` 返回 nil）也补了 `return nil`，避免 nil 表达式继续参与后续 postfix 组合。
- 效果：`5()`、`"a"()`、`f()()`、`true()`、`[1]()` 均在毫秒级报错结束，不再挂起；`f()`、`f(1, 2)`、`(f)()`、`f().foo().bar()`、`print("a").upper()` 等合法调用/链式调用行为不变。
- 验证方式（严格遵守“先 -run + timeout 再全量”）：修复后先跑
  `go test ./dsl/parser -run 'TestPrsXCallsAndChains|TestPrsXEmptyStatementsAndSemicolonAfterBlock' -p 1 -parallel 1 -timeout 20s` → `ok ... 0.48s`；随后才跑整包。修复前未直接运行挂死输入。
- 测试：`dsl/parser/zz_parser_test.go`
  - `TestPrsXCallsAndChains` 中“不能在本测试进程内直接跑”的注释与“只直测 parseCall 校验分支”的规避改为真实输入表驱动：`5()`、`"a"()`、`f()()`、`true()`、`[1]()` 的 subtest 全部走带超时的 `prsXParseNoHang`，断言含“函数调用必须是标识符”、AST 0 语句（不再 typed-nil 泄漏）；保留原 `parseCall` 入口校验的直接断言。
  - 新增 `prsXParseNoHang`（goroutine + 5s 超时），所有防挂起用例统一走它。

### 4. [P1] “块语句结束后紧跟分号”时 parser 死循环

- 位置：`dsl/parser/parser.go` 的 `ParseProgram`、`parseBlockStatement`
- 根因：`parseBlockStatement` 解析失败时调 `recoverFromError`，而分号被它视为“语句边界”原地返回 → 循环永远停在同一 `;`；且该循环没有错误计数上限，`{ { }; }`、`{ ; }`、`else ;` 等输入会死循环。`ParseProgram` 侧虽因 `len(errors)>5` 提前停止能退出，但会重复在同一 token 上报错并产生噪声。
- 修复：
  - `ParseProgram` 与 `parseBlockStatement` 的循环开头都把 `TokenSemicolon` 当“空语句”直接 `nextToken` + `continue`：`{ };`、`{ { }; }`、`if x { } ;`、`{ ; }`、顶层 `;` 均正常结束。
  - `parseBlockStatement` 额外加防御性推进：记录循环起始 `before := p.curTok`，解析失败可见无前进（`p.curTok == before`）时 `addError("代码块中的语句无法解析，跳过: ...")` 并 `nextToken()`，从结构上保证该循环一定收敛（即使未来新增失败分支原地返回也不会挂死）。
- 语义变化：语句位置的分号从“报 `表达式不能以分号开始`”改为“空语句、不报错”（与 C 风格 `var s = "test";` 一致）。
- 测试：`dsl/parser/zz_parser_test.go`
  - 新增 `TestPrsXEmptyStatementsAndSemicolonAfterBlock`：`{};`、`{ { }; }`、`{ ; }`、`{ ;; \n }`、`if x { } ;`、`while x { };`、`;`、`;;` 全部带超时解析、0 错误，且 `Program.String()` 逐字符断言；结构断言确认 `{ ; }` 的块内 0 语句。
  - `TestPrsXErrorRecoveryAndStats` 的顶层 `;` 分类用例改为 `f(;)`，继续覆盖“表达式不能以分号开始”这一错误分支（该分支不再由语句位置触发）。

### 5. 测试新增/更新清单

- `dsl/lexer/zz_lexer_test.go`：新增 `lexXWithTimeout`、`lexXTokensNoHang` 助手；`TestLexXChineseIdentifier`（替换旧 `...NotSupported`）、`TestLexXNoHangOnTrickyInputs`；更新 `TestLexXNextTokenStrings`、`TestLexXUnescapeString`、`TestLexXReadStringDirect`、`TestLexXReadIdentifierDirect`、`TestLexXPeekChar`。
- `dsl/parser/zz_parser_test.go`：新增 `prsXParseNoHang` 助手、`TestPrsXEmptyStatementsAndSemicolonAfterBlock`、`TestPrsXChineseIdentifierAndApostropheScript`（词法两条 P1 的解析层集成回归：中文变量名 + `"it's 中文"` + 反引号 xpath 中的单/双引号）；更新 `TestPrsXCallsAndChains`（挂死输入正式入套件）；`TestPrsXErrorRecoveryAndStats` 分号用例调整。
- 未修改仓库原有测试文件 `lexer_test.go`、`parser_test.go`（其中断言与修复后的正确行为一致，全部通过）。

## 未修复项（P2/P3，按约束不修）

| 条目 | 原因 |
| --- | --- |
| [P2] 数字开头的浮点字面量被标为 TokenInt（`3.14`/`1.`） | 属 lexer 词法类型语义，任务未要求；parser 现有 `strings.Contains(".")` 兜底不受影响。改动会牵动 TokenFloat 消费方，风险超出本次范围。 |
| [P2] 未闭合字符串静默通过且不做转义还原 | 与 P1-2 相邻但等级为 P2；改动需要引入“词法错误”通道（lexer 目前无 Errors 接口），会影响 parser/解释器契约，按约束保留。 |
| [P2] 不支持 `/* ... */` 块注释 | P2，且文档只声明 `#`/`//`。 |
| [P2] `readFloat` 死代码、无数字输入 panic | P2，无生产调用方；删除会改变包内可直接调用的未导出函数面（现有测试已显式覆盖其 panic 行为），按约束保留。 |
| [P3] `readNumber` 不可达分支、EOF 后列号继续递增、`BinaryExpr.StartPos` 失真、typed-nil 语句、`CleanErrors` 名不副实、`_value` 虚拟调用泄漏等 | findings 均标 P3；本次只修 P0/P1。 |
| [P2/P3] 任务未列出但 findings 存在的行为（如布尔字典键校验不可达、for 初始化 `i = 0` 不支持等） | 均为 P2/P3，且属 parser 语法扩展而非挂死/数据损坏，按“不改其它包/不扩大范围”约束未动。 |

## interpreter 兼容性说明

- 未修改 `dsl/interpreter` 任何生产代码。
- 修复后执行 `go test ./dsl/interpreter -run 'TestIntX' -count=1 -p 1 -parallel 2 -timeout 120s`：`ok ChromeBot/dsl/interpreter 1.025s`。
- 说明：任务开始时该包因其它修复负责人的在途改动一度无法编译（`interpreter.go` 缺 `os` 导入、测试引用尚不存在的 `GetChildren` 等），与本次 lexer/parser 改动无关；上述通过结果为最终状态，说明本次改动未破坏 interpreter 现有语法假设。
