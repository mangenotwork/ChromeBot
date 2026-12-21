# dsl/lexer、dsl/parser、dsl/ast 测试缺陷记录

> 测试 Agent：dsl-syntax-tests。只记录、不修改产品代码。
> 新增测试：`dsl/lexer/zz_lexer_test.go`、`dsl/parser/zz_parser_test.go`、`dsl/ast/zz_ast_test.go`。
> 覆盖率：lexer 72.3% → 97.3%，parser 44.6% → 91.3%，ast 43.3% → 100.0%。

## [P1] UTF-8 标识符被按字节拆碎，中文变量名无法识别
- 位置: `dsl/lexer/lexer.go:179-194`（readChar 用 `l.input[l.readPosition]` 单字节转 rune）、`dsl/lexer/lexer.go:589-595`（isLetter 按 rune 判定）
- 现象: 输入 `中` 被拆成 IDENT `\xe4` + ILLEGAL `\u00b8` + ILLEGAL `\u00ad`；`中文` 类似。Literal 还是非法 UTF-8 单字节。
- 证据: `TestLexXChineseIdentifierNotSupported`（断言 token 序列与原始字节 literal）
- 影响: 任何中文变量/中文注释外的标识符全部损坏；报错定位列号也随字节漂移；解析器会把“字节字母”当标识符。
- 建议: 改为按 rune（`[]rune`/`utf8.DecodeRuneInString`）推进，或至少用 `l.input[l.readPosition]` 前先解码 UTF-8。

## [P1] 双引号字符串内的单引号会截断字符串，剩余文本被并入标识符
- 位置: `dsl/lexer/lexer.go:475-506`（readString 对 `"`、`'`、`` ` `` 一律当结束符，第 486 行）、`dsl/lexer/lexer.go:386-416`（readIdentifier 把引号内容并入标识符）
- 现象: `"it's here"` 被拆成 STRING `it`、IDENT `s`、IDENT `here"`、EOF；`here"` 的 literal 含收尾引号。
- 证据: `TestLexXNextTokenStrings/apostrophe_inside_double_quotes`
- 影响: 任何含英文缩写的字符串（`"it's"`、`"don't"`）语义被截断；后续标识符带引号进一步污染解析。
- 建议: readString 只把“起始引号类型”当结束符，并用统一转义状态机。

## [P2] 以数字开头的浮点字面量被标成 TokenInt，只有 `.5` 形式才是 TokenFloat
- 位置: `dsl/lexer/lexer.go:359-366`（digit 分支固定 TokenInt）对比 `dsl/lexer/lexer.go:333-350`（`.` 分支才判 Contains(".")）
- 现象: `3.14`、`0.0`、`1.` 的 Type 都是 INT（Literal 仍含小数点）；`.5` 才是 FLOAT。
- 证据: `TestLexXNextTokenNumbers`、`TestLexXNextTokenPositions`（2.5 的 Type=INT）
- 影响: 依赖 TokenType 的消费方（parser 目前用 `strings.Contains` 打补丁）误判；TokenFloat 语义不一致。
- 建议: readNumber 返回后统一按是否含 '.' 决定 INT/FLOAT。

## [P2] 未闭合字符串静默通过，且不做转义还原
- 位置: `dsl/lexer/lexer.go:498-505`（无右引号时直接返回原始切片，不调用 unescapeString）
- 现象: `"abc` 返回 STRING `abc` 且无错误；`"a\nb`（未闭合）返回原始 `a\nb`（反斜杠+n 两字符），与闭合时结果不同。
- 证据: `TestLexXNextTokenStrings/unterminated`、`.../unterminated_with_escape`；解析层 `TestPrsXUnterminatedStringAccepted` 确认 0 错误。
- 影响: 脚本字符串截断/转义错误完全不可见；同一字面量是否闭合得到不同 Value。
- 建议: 未闭合时返回 TokenIllegal/记录错误，并统一走转义还原。

## [P2] 不支持 `/* ... */` 块注释，多行注释被当代码执行
- 位置: `dsl/lexer/lexer.go:245-254`（只处理 `//` 与 `#`）、`dsl/lexer/lexer.go:379-384`
- 现象: `/* a\nb */` 产生 `/`、`*`、IDENT a、IDENT b、`*`、`/` 七个 token，未闭合 `/* a` 也一样。
- 证据: `TestLexXNextTokenComments/block_comment_is_not_comment`、`.../multiline_block_comment_still_not_comment`、`.../unterminated_block_comment`
- 影响: 使用块注释的脚本会被当成除法/乘法表达式执行（语义错误，且通常无报错）。
- 建议: 在 `/` 分支检测 `/*` 并跳到 `*/`（EOF 时记错误）。

## [P2] unescapeString 把 `\'` 归一化成双引号
- 位置: `dsl/lexer/lexer.go:517-524`（`case '"', '\'', '`': result.WriteByte('"')`）
- 现象: `'a\'b'` 的 Value 是 `a"b`，应为 `a'b`。
- 证据: `TestLexXNextTokenStrings/escaped_single_quote`、`TestLexXUnescapeString/single_quote`
- 影响: 单引号字符串无法表示单引号；内容被静默替换。
- 建议: 按转义前的引号类型还原对应字符。

## [P2] readFloat 是死代码且对无数字输入直接 panic（number[0] 越界）
- 位置: `dsl/lexer/lexer.go:453-473`（`number := l.input[position:l.position]` 后 `number[0]`）；NextToken 从未调用它
- 现象: `readFloat("")`、`readFloat("abc")` panic: index out of range；`readFloat("3.14")` 只返回 `3` 并丢弃小数部分。
- 证据: `TestLexXReadFloatDirect`（含 recover 断言 `panic_` 子用例）
- 影响: 当前无调用方所以不触发；一旦接入即崩溃且浮点解析错误。
- 建议: 删除该函数，或与 readNumber 合并并补长度/数字校验。

## [P3] readNumber 存在不可达分支（死代码）
- 位置: `dsl/lexer/lexer.go:436-448`（第一个 digit 循环退出后再写一遍 digit 循环，以及 `l.ch=='.' && isDigit(peek)` 分支）
- 现象: 覆盖率为 73.3%，436-447 行恒为 0 次；`if l.ch=='.'` 的上一分支已 return，后续代码永远到不了。
- 证据: `_coverage/profiles/lexer.cover` 中 `lexer.go:436.20,438.3`、`441.42,447.4` count=0
- 影响: 维护者误以为有兜底逻辑；实际浮点判定只在第一段。
- 建议: 清理死分支。

## [P3] 反复调用 NextToken 在 EOF 后仍推进列号
- 位置: `dsl/lexer/lexer.go:204-210`（每次 NextToken 都执行末尾 `l.readChar()`）
- 现象: 空输入连续三次 EOF 的 Column = 1,2,3；Literal 恒为空。
- 证据: `TestLexXRepeatedEOF`
- 影响: 若消费方在 EOF 后重复取 token，位置信息漂移（通常无害）。
- 建议: EOF 直接返回，不推进位置。

## [P3] readIdentifier 会把引号/引号内容并入标识符
- 位置: `dsl/lexer/lexer.go:393-408`
- 现象: `abc"x y"def` 的标识符 Literal 是 `abc"x y"def`；`abc'x'y` 同理。
- 证据: `TestLexXReadIdentifierDirect`
- 影响: 非常规输入产生带引号的标识符，解析层会接受为普通变量名。
- 建议: 标识符只允许字母/数字/下划线，引号直接终止。

## [P1] 字面量后接 `(` 会让 parsePostfix 在同一个 token 上无限循环（挂死）
- 位置: `dsl/parser/parser.go:1255-1300`（`case TokenLParen: expr = p.parseCall(expr)` 不判 nil，也不消耗 token）、`dsl/parser/parser.go:1302-1317`（非 Identifier 时直接 `return nil`，未 nextToken）
- 现象: 输入 `5()` / `"a"()` / `f()()` 时 parseCall 返回 nil，parsePostfix 以 expr=nil 继续循环且当前 token 仍是 `(`，永不前进 → 测试进程挂死。
- 证据: 本 Agent 首次运行 `go test ./dsl/parser -timeout 15s -run TestPrsXCallsAndChains` 在 `5()` 用例 15s 超时（panic: test timed out after 15s），故正式测试改为直接调用 `parseCall`（`TestPrsXCallsAndChains` 末段），挂死输入未放入套件。
- 影响: 任意“字面量后跟调用括号”的脚本可让 ChromeBot 主进程卡死（DoS 级输入）。
- 建议: `case TokenLParen` 中若 `parseCall` 返回 nil 就跳出循环并消费 `(`；或在 parseCall 开头 `nextToken()`。

## [P2] 解析失败时 typed-nil 指针被当作非 nil 语句加入 AST，随后 String()/执行会 panic
- 位置: `dsl/parser/parser.go:184-221`（各分支直接返回 typed nil 指针）、`dsl/parser/parser.go:104-115`（只判断接口 `stmt != nil`）
- 现象: `if`、`switch x`、`for i = 0;...`、`[1,2,]` 等失败路径会向 `Program.Statements` 塞入 `(*ast.IfStmt)(nil)` 这类 typed-nil（接口非 nil）；`Program.String()` 立即 nil 解引用 panic。
- 证据: `TestPrsXIfStatements`（prog3）、`TestPrsXSwitchStatements`（重复 default / switch x）、`TestPrsXListDictIndex`（尾随逗号、缺 `]`）、`TestPrsXDictAndCaseEdges`
- 影响: 调用方若忽略 `Errors()` 直接使用 AST，会崩溃而非得到可诊断错误。
- 建议: 失败时返回未类型化的 nil 接口，或 ParseProgram 用反射/类型判断过滤 typed-nil。

## [P2] 复合赋值不支持，`x += 1` 被降级为普通赋值 `x = 1`
- 位置: `dsl/parser/parser.go:899-968`（parseTerm/parseFactor 遇到 `+` 后解析右操作数失败即回退）、`dsl/parser/parser.go:243-296`（随后把 `=` 当赋值）
- 现象: `x += 1` 得到 1 条 `AssignStmt{左:x, 右:1}`（String `x = 1`）并伴随 1 条“期望表达式”错误；`-=`/`*=`/`/=`/`%=` 同理。
- 证据: `TestPrsXAssignments/compound_*`
- 影响: 若上层只打日志不终止，会静默执行错误语义（把加法当赋值）。
- 建议: 词法器增加 `+=` 等 Token，或在 parseSimpleStatement 明确拒绝复合赋值并消费到行尾。

## [P2] C 风格 for 的非 var 初始化 `for i = 0; ...` 不被支持
- 位置: `dsl/parser/parser.go:564-585`（表达式分支只接受后面是 `{` 或 `;`，遇到 `=` 直接报错）
- 现象: `for i = 0; i < 5; i = i + 1 { }` 报“for语句语法错误，期望 '{' 或 ';'，得到: =”，AST 为 typed-nil。
- 证据: `TestPrsXForStatements`（`for i = 0; ...` 用例）
- 影响: 最常见的 C 风格 for 写法不可用；只能写 `for var i = 0; ...` 或省略初始化。
- 建议: 表达式后遇到 `=` 时回退并调用 parseSimpleStatement（parseInitStatement 已有类似逻辑但未被调用）。

## [P2] `for var i = 0; ; { }` 的分号被消费两次，空条件写法失效
- 位置: `dsl/parser/parser.go:330-369`（parseVarStatement 内部吃掉 init 的 `;`）、`dsl/parser/parser.go:552-559`（parseForStatement 又跳过一个 `;`）
- 现象: `for var i = 0; ; { }` 报“for语句后置部分解析错误”等 3 条错误，AST typed-nil；而 `for ; ; { }` 正常。
- 证据: `TestPrsXForStatements`（`for var i = 0; ; { }` 用例）
- 影响: 无法写“有 var 初始化但条件为空”的 for；分号归属混乱。
- 建议: 统一由 parseForStatement 负责消费 init 结束分号，parseVarStatement 增加“不吞分号”的变体。

## [P2] for/while 的 `in` 前瞻只看 5 个 token，多变量误判
- 位置: `dsl/parser/parser.go:2122-2150`（parseForOrForIn maxTokens=5）、`dsl/parser/parser.go:2189-2211`（parseWhileOrWhileIn）
- 现象: `for a, b, c in list { }`、`while a, b, c in list { }` 因第 5 个 token 仍是 `c`，被误判为普通 for/while，随后报语法错误。
- 证据: `TestPrsXForIn`、`TestPrsXWhileIn`
- 影响: 未来支持 3 个循环变量（或更长表达式）时直接坏掉；错误信息误导。
- 建议: 改为括号/缩进感知的回溯解析，或把 maxTokens 扩到语句边界。

## [P2] switch 重复 default 直接 return nil，不消费 token 也不报错
- 位置: `dsl/parser/parser.go:1732-1743`
- 现象: `switch x { default: 1 default: 2 }` 返回 typed-nil SwitchStmt；第二个 `default` 留在流中，ParseProgram 继续解析并产生 6 条“期望表达式”噪声错误。
- 证据: `TestPrsXSwitchStatements`（重复 default 用例）
- 影响: AST 无效 + 错误噪音；用户看不到“只能有一个 default”的明确提示。
- 建议: 加 addError("switch 只能有一个 default") 并消费到 `}`。

## [P2] 布尔值字典键校验不可达（用 `key.String()` 与 `"true:"` 比较）
- 位置: `dsl/parser/parser.go:1467-1472`
- 现象: `switch key.String() { case "true:", "false:" }` 永远不成立（String() 不含冒号），`{true: 1}` 被正常接受。
- 证据: `TestPrsXListDictIndex`（`x = {true: 1}` 成功且无错误）
- 影响: 校验形同虚设/死代码；若业务要求禁止布尔键则未生效。
- 建议: 改为类型断言 `*ast.Boolean` 判断。

## [P3] BinaryExpr.StartPos 取右操作数解析完成后的 token 位置（通常为 EOF）
- 位置: `dsl/parser/parser.go:781-789`（及 LogicalAnd/Equality/Comparison/Term/Factor 同名逻辑）
- 现象: `1 + 2` 的 BinaryExpr.StartPos = {1,6}（EOF 位置），不是 `+` 的 {1,3}，也不是左操作数。
- 证据: `TestPrsXExpressionPrecedence`（显式断言当前实现值并标注）
- 影响: 所有二元表达式的位置信息失真；错误定位/IDE 跳转失效。
- 建议: 在解析左操作数前记录位置，或使用 op token 的位置。

## [P3] chrome/http/host 参数节点全部丢失真实位置
- 位置: `dsl/parser/parser_interactive.go:42-49`（用解析结束后的 `p.curTok` 构造 `ast.String` 的 StartPos；http/host 同样）
- 现象: `chrome start url=8080` 两个参数的 StartPos 完全相同（均为 EOF 位置），ChromeStmt 自身 StartPos 正确。
- 证据: `TestPrsXChromeHttpHost`（断言 Args[0].Pos()==Args[1].Pos()）
- 影响: 参数级诊断/高亮不可用。
- 建议: readChromeArgs 返回 (literal, pos) 或按 token 记录位置。

## [P3] parseInitStatement 的多数分支与 parseMethodCall 是死代码
- 位置: `dsl/parser/parser.go:624-657`、`dsl/parser/parser.go:1670-1688`
- 现象: parseInitStatement 只在 `curTokenIs(TokenVar)` 时被调用，函数内 `if Semicolon`、`if TokenVar` 之后的“表达式回溯/赋值”分支全部不可达；parseMethodCall 无任何调用点。
- 证据: `_coverage/profiles/parser.cover` 中 `parser.go:626-628`、`636-655`、`1670` 相关块未覆盖；本测试直接调用 parseMethodCall 覆盖其行为
- 影响: 误导维护者以为已有回溯初始化/方法调用支持。
- 建议: 删除或真正接入。

## [P3] 链式调用 AST 泄漏内部虚拟调用 `_value`
- 位置: `dsl/parser/parser.go:1637-1645` + `dsl/ast/ast.go:355-363`
- 现象: `x.foo()` 生成首调用 `_value(x)`，String() 输出 `_value(x).foo()`。
- 证据: `TestPrsXCallsAndChains`、`TestPrsXChainStarts`（字符串/列表/布尔）。
- 影响: 调试输出/序列化暴露实现细节，非合法 DSL 标识。
- 建议: ChainCallExpr 增加 Base Expression 字段，虚拟调用不要进 Calls。

## [P3] CleanErrors 名不副实：只返回过滤结果，不修改 p.errors
- 位置: `dsl/parser/parser.go:159-182`
- 现象: 调用后 `CleanErrors()` 返回去重/截断列表，但 `p.Errors()` 仍是原始错误（测试中 3 条仍为 3 条）。
- 证据: `TestPrsXErrorRecoveryAndStats`
- 影响: 调用方以为已清理，实际打印时仍是重复错误。
- 建议: 改为真正写回 p.errors 或重命名为 FilteredErrors。

## [P3] `return` 作为文件最后一行（无分号）被报“表达式不完整”
- 位置: `dsl/parser/parser.go:684-693`（非分号就 parseExpression）
- 现象: 输入 `return` 增加 2 条错误（期望表达式 + 文件已结束），但 ReturnStmt.Expr 为 nil、语句本身正常。
- 证据: `TestPrsXReturnBreakContinue`
- 影响: 常见的最后一行 `return` 产生假错误；若上层按错误数终止会误杀脚本。
- 建议: 允许 EOF/`}` 作为无值 return 的终止符。

## [P3] 顶层 `{...}` 是代码块，字典字面量只能出现在表达式位置
- 位置: `dsl/parser/parser.go:202-203`（TokenLBrace→parseBlockStatement）与 `1012-1036`（表达式里的 LBrace→Dict）
- 现象: 顶层 `{"a": 1}` 被当 block，报“期望表达式，得到 :”；必须写 `var d = {...}` 或 `x = {...}`。
- 证据: `TestPrsXListDictIndex`（改为表达式位置后通过）
- 影响: 语法易混淆，文档未说明。
- 建议: 文档注明；或按上下文区分。

## [P2] AST Node 接口没有 TokenLiteral 方法（与约定/任务契约不符）
- 位置: `dsl/ast/ast.go:8-11`（Node 只有 Pos()/String()）
- 现象: 全包 32 个节点均无 TokenLiteral；测试无法按“TokenLiteral 精确文本”断言，只能用 String()。
- 证据: `TestAstXAllNodesImplementNode`、本文件测试注释
- 影响: 外部无法统一获取节点的原始 token 文本；与常见 Monkey 风格 AST 约定不一致。
- 建议: 增加 `TokenLiteral() string` 并逐节点实现。

## [P3] Program.String() 直接拼接语句，无分隔符
- 位置: `dsl/ast/ast.go:26-34`
- 现象: 两条语句输出 `var x int = 1y = 2`（粘连）。
- 证据: `TestAstXProgramString`
- 影响: 输出不可读、不可再解析；调试/日志混淆。
- 建议: 语句间加 `\n`。

## [P3] VarDecl.Type 为空时输出 `var x `（尾随空格）
- 位置: `dsl/ast/ast.go:173-178`
- 现象: Type="" 时 String() 为 `var x `；有初始化时为 `var x  = 1`（双空格）。
- 证据: `TestAstXStatementString/Var_empty_type`、`.../Var_empty_type_with_init`
- 影响: 输出格式不稳定；parser 的 `var x: = 1` 错误路径会产生该形态。
- 建议: Type 为空时省略类型段。

## [P3] String 字面量不转义内部引号/换行
- 位置: `dsl/ast/ast.go:93-95`
- 现象: Value `a"b` 输出 `"a"b"`；Value 含换行时原样输出换行。
- 证据: `TestAstXExpressionString/String_with_inner_quotes`、`.../String_with_newline`
- 影响: String() 结果不是合法字面量，round-trip 失败。
- 建议: 转义 `"`、`\`、`\n` 等。

## [P3] switch default 的 String() 保留 BlockStmt 大括号，缩进混乱
- 位置: `dsl/ast/ast.go:373-384`
- 现象: `switch x {\n  default: {\n  y = 2\n}\n}`——default 后输出整个 `{...}`，右括号顶格。
- 证据: `TestAstXSwitchAndCaseString/Switch_default_stmt`
- 影响: 格式化输出与 case 风格不一致。
- 建议: 与 case 一样只输出块内语句。

## [P3] CaseClause 空 body 尾随空格、多语句缩进不一致
- 位置: `dsl/ast/ast.go:395-409`
- 现象: 空/ nil body 输出 `case 1: `（尾随空格）；两条语句输出 `case 1: 1\n  2`（第二行缩进来自 BlockStmt）。
- 证据: `TestAstXSwitchAndCaseString/Case_nil_body`、`.../Case_two_stmts`
- 影响: 输出含尾随空格/缩进不统一。
- 建议: 空 body 省略冒号后的空格；多语句统一缩进。

## [P3] ForStmt 空字段产生双空格 `for ; ;  {`
- 位置: `dsl/ast/ast.go:271-288`
- 现象: 三个空字段时输出 `for ; ;  {\n  \n}`（body 前两个空格）。
- 证据: `TestAstXStatementString/For_empty`
- 影响: 格式不稳，测试必须逐字符对齐。
- 建议: 按存在性拼接分隔符。

## [P3] Dict.String() 依赖 map 遍历顺序，输出不稳定
- 位置: `dsl/ast/ast.go:327-333`
- 现象: 多键字典每次运行输出顺序可能不同；测试只能做包含性断言。
- 证据: `TestAstXDictMultiplePairs`
- 影响: 无法逐字符断言；日志不可复现。
- 建议: 输出前按 key 的 String() 排序（或文档声明无序）。

## [P3] Float.String() 用 `%g`，丢失源码字面量形式
- 位置: `dsl/ast/ast.go:83-85`
- 现象: 1.0→`1`、1000000→`1e+06`、0.0001→`0.0001`。
- 证据: `TestAstXExpressionString/Float_*`
- 影响: round-trip 不保真；用户看到的浮点格式与源码不同。
- 建议: 保留原始字面量字段或使用 `strconv.FormatFloat(v,'f',-1,64)`。

## [P3] AST String()/Pos() 对必填字段无 nil 保护，畸形 AST 打印 panic
- 位置: `dsl/ast/ast.go:287`（ForStmt.Body.String()）、`211`（IfStmt Then）、`224`（While Body）、`147`（CallExpr.Function）
- 现象: `(&ForStmt{}).String()` 在本测试首次尝试时 nil pointer panic（已改为 Body 非 nil 用例）；配合 parser 的 typed-nil 语句，`Program.String()` 也会 panic。
- 证据: 初次运行 `TestAstXStatementString/For_empty` 的 panic 栈（ast.go:189 ← ast.go:287）；现由 `TestAstXStringZeroOptionalFields` 覆盖可选 nil 字段
- 影响: 上游错误恢复不完整时，日志/诊断代码本身崩溃。
- 建议: String() 对必填字段 nil 时输出占位符，不 panic。
