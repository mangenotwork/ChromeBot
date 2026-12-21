# dsl/interpreter 测试缺陷记录

测试范围：`dsl/interpreter`（interpreter.go / base_fn.go / builtin_fn.go / interactive.go）。
新增测试：`dsl/interpreter/zz_interpreter_test.go`（全部符号前缀 `intX`，TestMain 在 `m.Run` 前设置 `IsREPL=true`）。
覆盖率（语句）：改造前 37.1% → 改造后 96.9%（`_coverage/profiles/interpreter_before.cover` / `interpreter.cover`）。
分文件：base_fn.go 100%、interactive.go 100%、builtin_fn.go 97.9%、interpreter.go 95.4%。
只记录，不修改生产代码。

> 测试口径说明：`zz_interpreter_test.go` 属于 `package interpreter`，若 `import "ChromeBot/dsl/builtins"`
> 会形成 import cycle（builtins -> interpreter），因此无法在包内调用 `builtins.RegisterBuiltins`。
> `_examples` 行为测试使用等价、完全离线的测试替身（`intXRegisterScriptFakes`）注册函数；
> 真实 builtins 的单元测试由 dsl/builtins 的测试负责，本文件不覆盖。

---

## [P0] 嵌套块中的 break/continue 触发 nil pointer panic
- 位置: `dsl/interpreter/interpreter.go:506-521`（关键 `interpreter.go:517-520` 的 `return *ctx.returnVal`）
- 现象: 内层 `{ break }` / `{ continue }` 只把 `newCtx.hasBreak/hasContinue` 合并成 `ctx.hasReturn=true`，却没有给 `ctx.returnVal` 赋值（仍为 nil），随后解引用 nil 指针 panic。任意循环体内再套一层块语句即可复现。
- 证据: `TestIntXNestedBlockBreakContinuePanic`（for/while/for-in/while-in × break/continue 共 8 个子用例，均断言 `invalid memory address or nil pointer dereference`）。
  复现输入：`for var i = 0; i < 3; i++ { if (true) { { break } } }`。
- 影响: 合法脚本直接崩溃进程（库模式无法恢复），属于崩溃级缺陷。
- 建议: 块内 break/continue 不应合并到 hasReturn；应把控制流标记回传给外层循环上下文，且仅在 returnVal 非 nil 时解引用。

## [P0] 解析器错误恢复产生的非法 AST 会让 evaluateDict(nil) panic
- 位置: `dsl/interpreter/interpreter.go:719`（`range dict.Pairs`，dict 为 nil）；入口 `interpreter.go:366-368`
- 现象: `_examples/case_err.cbs`（`a = {"a":}`）解析器恢复后返回 1 条含 nil `*ast.Dict` 的语句；解释器执行到 `evaluateDict(nil)` 时解引用 nil 指针 panic。
- 证据: `TestIntXBehaviorExamples/case_err_parse_recover_then_panic`（先断言 `p.Errors()` 非空，再 recover 断言 nil pointer panic）。
- 影响: 语法错误脚本不是返回错误，而是崩进程。
- 建议: evaluateDict 增加 nil 检查；解析器恢复应丢弃不完整节点而不是保留 nil 子节点。

## [P0] append 第一个参数不是列表时类型断言 panic
- 位置: `dsl/builtin_fn.go:362-364`（`args[0].([]Value)` 无 ok 检查）
- 现象: `append(1, 2)` 直接 panic：`interface conversion: interpreter.Value is int64, not []interpreter.Value`。
- 证据: `TestIntXBuiltinCopyAppendExitTpl/append_non_list_panic`。
- 影响: DSL 用户写错参数即崩溃。
- 建议: 类型断言加 ok 检查并返回 error。

## [P0] has 对列表元素使用 == 比较，遇到列表元素 panic
- 位置: `dsl/builtin_fn.go:279-285`（`if v == args[1]`）
- 现象: `has([[1]], [1])` 触发 `comparing uncomparable type []interpreter.Value` panic；列表中存在 DictType 等不可比较类型时同理。
- 证据: `TestIntXBuiltinDictHelpers/has_list_of_list_panic`。
- 影响: 嵌套列表/字典查询直接崩溃。
- 建议: 改用解释器已有的 `i.valuesEqual` 深比较，或先判断可比较性。

## [P0] tpl 模板解析错误被忽略，随后对 nil 模板 Execute panic
- 位置: `dsl/builtin_fn.go:390-394`（`t, _ := template.New("").Parse(str)` 后直接 `t.Execute`）
- 现象: `tpl("{{", {})` 的 Parse 返回错误被丢弃，t 为 nil，`t.Execute` 触发 nil pointer panic。
- 证据: `TestIntXBuiltinCopyAppendExitTpl/bad_template_panic`。
- 影响: 用户模板写错即崩溃。
- 建议: 检查 Parse 错误并返回 error；Execute 错误同样返回。

## [P0] http 关键字第一个参数直接类型断言 string，非字符串 panic
- 位置: `dsl/interactive.go:51`（`strings.ToLower(args[0].(string))`）
- 现象: `http 123`（AST 中第一个参数为 Integer）触发 `interface conversion: interpreter.Value is int64, not string` panic。
- 证据: `TestIntXInteractiveHTTP/non_string_method_panic`。
- 影响: http 参数类型写错直接崩进程，且发生在任何 method 校验之前。
- 建议: 先做 `s, ok := args[0].(string)`，失败走 ErrorShow/返回 error。

## [P1] 错误分支 `if !IsREPL { os.Exit(0) }`：库模式静默终止宿主且退出码 0
- 位置: `dsl/interpreter/interpreter.go:292、301、308、339、377`；`dsl/interpreter/builtin_fn.go:368`
- 现象: 遇到不支持的语句/表达式、ErrorShow/ErrorMessage、未定义变量、以及 `exit()` 内置函数时，非 REPL 模式直接 `os.Exit(0)`；调用方拿不到错误，退出码仍为 0（成功）。
- 证据: `TestIntXExitDefectsTerminateHost` 通过子进程 TestMain（在 `m.Run` 之前，testing 尚未开启 os.Exit 保护）分别触发 6 条分支，父进程断言“退出码 0 且没有跑完测试”。`exit_builtin` 子进程无任何输出、退出码 0。
- 影响: 解释器无法作为库嵌入；脚本错误被当成成功；自动化流水线无法感知失败。
- 建议: 改为返回 error（或 panic+recover 的统一错误出口），仅 REPL 前端自行决定是否退出。

## [P1] GetVar 只查一层父上下文，两层块作用域读不到祖父变量（既有 TestVariableScope 失败根因）
- 位置: `dsl/interpreter/interpreter.go:176-183`（只访问 `c.parent.variables`，未递归 `parent.GetVar`）
- 现象: `var x=1; { var y=2; { var z=3; return x+y+z } }` 中内层块读不到全局 x，打印“未定义的变量”，返回值变 nil；若 `IsREPL=false` 则直接 os.Exit(0)。
- 证据: `TestIntXContextParentLookupOnlyOneLevel`；`TestIntXBlockScopeLeak`（断言 return 为 nil 且 errors=2）；行为测试 `TestIntXBehaviorExamples/case_in` 中 `nested[outerKey][innerKey]` 因祖父变量不可见产生 8 个下标错误。
- 既有失败: `TestVariableScope/nested_blocks_share_scope`（interpreter_test.go:1257）期望 6、实得 nil。未加 TestMain 时该用例会让整个 `go test` 进程被 os.Exit(0) 杀掉（需 `-run` 过滤）。
- 影响: 任意两层以上嵌套块/循环作用域语义错误。
- 建议: GetVar 沿 parent 链递归查找。

## [P1] children 扫描导致块内变量泄漏到外层
- 位置: `dsl/interpreter/interpreter.go:184-191`
- 现象: 父上下文自身与父链都查不到时，会遍历直接 children 的 variables；`if (true) { var y = 5 }` 后全局 `return y` 能读到 5。仅扫描直接 children，孙上下文不可见，且多 children 时取第一个。
- 证据: `TestIntXContextChildrenScanLeaks`、`TestIntXBlockScopeLeak`。
- 影响: 变量作用域语义与文档/直觉不符，可掩盖变量未声明错误。
- 建议: 删除 children 扫描，改为纯 parent 链查找。

## [P1] childrenParentMapValue“粘性映射”：先读后写与只写结果不同
- 位置: `dsl/interpreter/interpreter.go:156-159`（SetVar 依据全局映射写回父上下文）、`interpreter.go:179`（GetVar 写入映射）
- 现象: 子上下文只要读取过一次父变量，就会把 `c.id -> parent.id` 永久写入包级 sync.Map；之后同一子上下文的 SetVar 会同时写回父上下文。因此
  `var x=10; if(true){ x=20 }` 返回 10；而 `var x=10; if(true){ print(x); x=20 }` 返回 20。
- 证据: `TestIntXContextStickyParentMap`、`TestIntXIfStmt`（两个输入分别断言 10/20）。
- 影响: 块作用域写回语义不可预期，且与执行顺序/历史相关。
- 建议: 移除全局粘性映射，用显式的词法作用域链解析。

## [P1] 上下文 id 使用 gt.IDMd5()，同一时间段大量创建会重复，放大全局映射串扰
- 位置: `dsl/interpreter/interpreter.go:117`（`md5Str := gt.IDMd5()`）
- 现象: IDMd5 每次新建 IdWorker，仅以 `time.Now().UnixNano()` 参与唯一性；500 次 `NewContext(nil)` 只得到个位数不同的 id。childrenParentMapValue 以该 id 为 key，不同上下文会互相命中对方的映射，块赋值写回行为依赖测试/执行历史（既有 TestVariableScope 的 10/20 结果漂移由此放大）。
- 证据: `TestIntXContextIDCollision`（断言 500 个上下文存在重复 id，并输出实际唯一数）。
- 影响: 作用域语义不确定；并发/长进程环境下可能把 A 块的值写回 B 块的父上下文。
- 建议: 用进程内单调递增计数器或 random UUID 生成上下文 id。

## [P1] switch 分支内 return 不会被 Interpret 透传，脚本继续执行
- 位置: `dsl/interpreter/interpreter.go:891-927`（evaluateSwitchStmt 在 case 子上下文执行）与 `interpreter.go:234-246`（Interpret 只看 global.hasReturn）
- 现象: `switch 2 { case 2: return "inner" } return "after"` 的最终返回值是 "after"；switch 内的 return 只成为 evaluateSwitchStmt 的返回值，不会设置全局 hasReturn。
- 证据: `TestIntXSwitchStmt/return_in_switch_is_not_propagated`。
- 影响: switch 中的提前返回静默失效，可能继续执行副作用语句。
- 建议: case 内 return 需要把 hasReturn/returnVal 传播到外层上下文。

## [P1] 未定义变量/未知函数不进入 errors，`errors` 字段从不对外暴露，Interpret 永远返回 (nil,nil)
- 位置: `dsl/interpreter/interpreter.go:212`（`errors []error` 私有）、`interpreter.go:337-340`（未定义变量只打印）、`interpreter.go:477`（未知函数 append 但无出口）、`interpreter.go:234-246`（Interpret 固定 `return nil, nil`）
- 现象: 除零/未知函数会 append 到私有 errors，但不影响返回值；未定义变量甚至不进入 errors（只打印）。外部调用者拿不到任何失败信号（包外也无法读取 errors）。
- 证据: `TestIntXErrorsAreNotExposed`（`return intXMissingVar` 的 errors=0；`1/0`、`nope()`、`len(1)` 的 errors=1 但 Interpret 仍 (nil,nil)）。
- 影响: 库模式无法判断脚本成败，只能依赖退出码（而退出码在缺陷中恒为 0）。
- 建议: 暴露 Errors() 或让 Interpret 返回首个 error。

## [P2] 除零/模零返回 nil 且仅内部记录，表达式结果被静默置空
- 位置: `dsl/interpreter/base_fn.go:140-143、147-149、158-160、164-167、182-185` 等；`interpreter.go:426-429`
- 现象: `1/0`、`1%0` 返回 nil，Interpret 返回 (nil,nil)，调用方只能从收不到的错误里猜。
- 证据: `TestIntXExpressions`（div zero / mod zero 断言返回 nil、errors=1）；`TestIntXBaseDivMod`。
- 影响: 计算结果静默变 nil，后续下标/算术继续报错或产生错误数据。
- 建议: 通过 error 通道上抛，或返回明确的错误值对象。

## [P2] type_of 对 map[string]interface{} 返回 "unknown"
- 位置: `dsl/builtin_fn.go:333-340`（fallback 比较 `"map[string]interface{}"`，而 `fmt.Sprintf("%T")` 输出是 `"map[string]interface {}"`，带空格永不命中）
- 现象: `type_of(map[string]interface{}{})` 得到 "unknown"；`map[int]interface{}` 同理。
- 证据: `TestIntXBuiltinTypeOf/map[string]interface{}`（断言当前实际值 "unknown"）。
- 影响: JSON/配置场景常见 map 类型无法识别。
- 建议: 删除字符串兜底，直接增加对应 type switch 分支。

## [P2] copy() 吞掉 gob 编码/解码错误，永远返回 (nil,nil)
- 位置: `dsl/builtin_fn.go:344-355`（Encode 失败 `return nil, nil`；Decode 错误直接 `_ =`）
- 现象: `copy(func(){}, new(int64))`、`copy(1, 2)`（目标不是指针）均静默返回 (nil,nil)，不做任何复制也不报错。
- 证据: `TestIntXBuiltinCopyAppendExitTpl`。
- 影响: DSL 的 copy 是“假成功”，深拷贝语义不成立。
- 建议: 返回真实错误；目标必须是指针并校验。

## [P2] 反引号字符串遇到内层双引号提前结束，case_json 无法解析
- 位置: `dsl/lexer/lexer.go:475-506`（readString 只要遇到 `"`/`'`/`` ` `` 就结束，不区分起始引号）
- 现象: `_examples/case_json.cbs` 的 `` var s2 = `{ "name": "John" }` `` 在第一个内层 `"` 处截断，后续全部错位，最终解析失败（“期望 '(' 开始方法调用”）；官方示例脚本不可执行。
- 证据: `TestIntXBehaviorExamples/case_json_parses_with_lexer_bug`（断言 `p.Errors()` 非空且保留部分语句）。
- 影响: 文档推荐的 JSON 多行字符串写法不可用。
- 建议: readString 记录起始引号类型，只在同种引号处结束。

## [P2] 反斜杠续行符不被词法/语法支持，case_hyphen 解析失败
- 位置: `dsl/lexer/lexer.go:363-366`（`\` 落入 TokenIllegal）；`dsl/parser/parser.go` 对 ILLEGAL 未做续行处理
- 现象: `_examples/case_hyphen.cbs` 产生多条 “期望表达式，得到: ILLEGAL (\)” 错误；部分 AST 仍被执行，但 `body=`/`to=rse` 丢失，`print(rse)` 读不到变量。
- 证据: `TestIntXBehaviorExamples/case_hyphen_parses_with_backslash_bug`（断言解析错误、http 只收到 method+url、rse 未定义）。
- 影响: 官方示例的多行 http 参数写法不可用。
- 建议: lexer 将 `\`+换行识别为续行（或 parser 预处理器合并行）。

## [P1] 解析器在“块语句结束后紧跟分号”时死循环
- 位置: `dsl/parser/parser.go:104-121`（ParseProgram 在解析失败时不推进 token）、`parser.go:223-313`（parseSimpleStatement 对首 token 为 `;` 无法前进）
- 现象: 形如 `while (i < 5) { i = i + 1 }; return i` 的输入会让 parseSimpleStatement/ParseProgram 反复解析同一个 `;`，CPU 100% 且永不返回（开发期曾导致 `go test -timeout 180s` 超时）。
- 证据: 本次测试开发中同一输入触发 3 分钟超时；为避免测试挂死，正式用例已全部改写为“块结束后不写分号”。无法在包内保留会挂死的用例，故仅记录复现输入。
- 影响: 一个多余分号即可让 ChromeBot 永久卡死（DoS 级）。
- 建议: 解析失败时必须 `p.nextToken()` 前进，或在语句循环中显式跳过 `;`。

## [P3] parseReturnStatement 不支持裸 `return`
- 位置: `dsl/parser/parser.go:684-693`（`return` 后不是 `;` 就强制 parseExpression，EOF 直接报“表达式不完整”）
- 现象: 单独一行 `return`（无返回值）解析失败；只能通过直接构造 `&ast.ReturnStmt{}` 覆盖解释器的空 return 分支。
- 证据: `TestIntXReturnStmt`（改为直接调用 evaluateReturnStmt）。
- 影响: `return` 空返回语法不可用。
- 建议: `return` 后遇到 `}`/EOF/换行时按无返回值处理。
