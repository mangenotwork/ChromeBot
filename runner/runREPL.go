package runner

import (
	"ChromeBot/dsl/ast"
	"ChromeBot/dsl/builtins"
	"ChromeBot/dsl/interpreter"
	"ChromeBot/dsl/lexer"
	"ChromeBot/dsl/parser"
	"ChromeBot/utils"
	"bufio"
	"fmt"
	"os"
	"strings"
	"syscall"
)

func runREPL(sigChan chan os.Signal) {

	utils.ScriptDir, _ = os.Getwd()

	interpreter.IsREPL = true

	scanner := bufio.NewScanner(os.Stdin)
	// 创建解释器
	interp := interpreter.NewInterpreter()
	// 注册内置函数
	builtins.RegisterBuiltins(interp)

	fmt.Print(PROMPT)

	var inputLines []string
	braceCount := 0
	parenCount := 0
	bracketCount := 0

	for scanner.Scan() {
		line := scanner.Text()
		line = utils.ProcessCommandLine(line)
		line = utils.EscapeQuotesInBackticks(line)
		line = globalAnalysisLine(line)

		if shouldExit(line) {
			fmt.Println("BayBay.")
			sigChan <- syscall.SIGTERM
			return
		}

		// 统计括号数量以确定是否继续输入
		braceCount += countChars(line, '{', '}')
		parenCount += countChars(line, '(', ')')
		bracketCount += countChars(line, '[', ']')

		inputLines = append(inputLines, line)

		// 如果所有括号都匹配，执行代码
		if braceCount == 0 && parenCount == 0 && bracketCount == 0 {
			// 拼接所有行
			fullInput := strings.Join(inputLines, "\n")

			// 执行代码
			executeCode(fullInput, interp)

			// 重置状态
			inputLines = nil
			braceCount = 0
			parenCount = 0
			bracketCount = 0

			fmt.Print(PROMPT)
		} else {

			fmt.Print(PROMPTCont)
		}
	}

	if len(inputLines) > 0 {
		fullInput := strings.Join(inputLines, "\n")
		fmt.Print(fullInput)
		executeCode(fullInput, interp)
	}

	if err := scanner.Err(); err != nil {
		fmt.Printf("读取输入错误: %v\n", err)
	}

	fmt.Println("BayBay.")
	sigChan <- syscall.SIGTERM
}

// 检查是否应该退出
func shouldExit(line string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(line))
	return trimmed == "exit" || trimmed == "quit" || trimmed == ":q"
}

// 统计括号数量
func countChars(line string, openChar, closeChar byte) int {
	count := 0
	for i := 0; i < len(line); i++ {
		if line[i] == openChar {
			count++
		} else if line[i] == closeChar {
			count--
		}
	}
	return count
}

// replResultVar 是 REPL 求值顶层表达式时使用的临时变量名。
// 借助赋值语句承接表达式结果，避免使用 return 污染解释器的 hasReturn 状态。
const replResultVar = "__chromebot_repl_last_result__"

// 执行代码并输出结果
func executeCode(input string, interp *interpreter.Interpreter) {
	input = strings.TrimSpace(input)
	if input == "" {
		return
	}

	// 处理特殊命令
	if handleSpecialCommands(input) {
		return
	}

	// 解析和执行
	l := lexer.New(input)
	p := parser.New(l)
	program := p.ParseProgram()

	errs := p.CleanErrors()
	if len(errs) > 0 {
		fmt.Println("解析错误:")
		for _, err := range errs {
			fmt.Println("  " + err)
		}
		return
	}

	// REPL 的核心：顶层表达式需要打印求值结果（1+1 → 2）。
	// 解释器的 Interpret 会丢弃表达式语句的返回值，因此这里把最后一个表达式
	// 改写为对临时变量的赋值，再从上下文读回结果；语句本身仍会正常执行。
	if isExpression(input) && len(program.Statements) > 0 {
		if lastExprStmt, ok := program.Statements[len(program.Statements)-1].(*ast.ExpressionStmt); ok {
			printExpressionResult(program, lastExprStmt, interp)
			return
		}
	}

	result, err := interp.Interpret(program)
	if err != nil {
		fmt.Printf("执行错误: %v\n", err)
		return
	}

	// 只有顶层 return 会通过 Interpret 返回非 nil 值。
	if result != nil {
		printResult(result)
	}
}

// printExpressionResult 执行 program，并把最后一个表达式语句的求值结果打印出来。
// 具体做法是把该表达式改写为对临时变量的赋值，从而在不修改解释器的前提下拿到值。
func printExpressionResult(program *ast.Program, lastExprStmt *ast.ExpressionStmt, interp *interpreter.Interpreter) {
	statements := make([]ast.Statement, 0, len(program.Statements))
	statements = append(statements, program.Statements[:len(program.Statements)-1]...)
	statements = append(statements, &ast.AssignStmt{
		Left: &ast.Identifier{Name: replResultVar},
		Expr: lastExprStmt.Expr,
	})

	// 清掉上一次的临时结果，避免复用到旧值。
	interp.Global().SetVar(replResultVar, nil)

	if _, err := interp.Interpret(&ast.Program{Statements: statements}); err != nil {
		fmt.Printf("执行错误: %v\n", err)
	}

	if value, ok := interp.Global().GetVar(replResultVar); ok && value != nil {
		printResult(value)
	}
}

// 判断是否是表达式
func isExpression(input string) bool {
	trimmed := strings.TrimSpace(input)

	// 空行不是表达式
	if trimmed == "" {
		return false
	}

	// 检查是否是语句（关键字后必须是边界字符；列表元素不含尾空格）
	statements := []string{
		"var", "if", "while", "for",
		"func", "break", "continue",
	}
	for _, stmt := range statements {
		if hasKeywordPrefix(trimmed, stmt) {
			return false
		}
	}
	// print 语句自带输出，不再重复打印其返回值
	if strings.HasPrefix(trimmed, "print(") {
		return false
	}

	// 检查是否包含赋值（但不是 ==、!=、<=、>= 等比较/逻辑运算符）
	if hasAssignmentOperator(trimmed) {
		return false
	}

	// 其他情况可能是表达式
	return true
}

// hasKeywordPrefix 判断 s 是否以关键字 kw 开头且其后为空白/括号等边界字符。
func hasKeywordPrefix(s, kw string) bool {
	if !strings.HasPrefix(s, kw) {
		return false
	}
	if len(s) == len(kw) {
		return true
	}
	switch s[len(kw)] {
	case ' ', '\t', '\n', '\r', '(', ';':
		return true
	default:
		return false
	}
}

// hasAssignmentOperator 判断输入中是否存在赋值号（=），但跳过 ==、!=、<=、>=。
// 引号内的 = 视为字符串内容，不参与判断。
func hasAssignmentOperator(s string) bool {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c != '=' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '=' { // ==
			i++
			continue
		}
		if i > 0 {
			switch s[i-1] {
			case '!', '<', '>': // != <= >=
				continue
			}
		}
		return true
	}
	return false
}

// 格式化并打印结果
func printResult(result interpreter.Value) {
	switch v := result.(type) {
	case int64:
		fmt.Println(v)
	case float64:
		fmt.Println(v)
	case string:
		fmt.Printf("%q\n", v)
	case bool:
		fmt.Println(v)
	case []interpreter.Value:
		// 列表
		fmt.Print("[")
		for i, item := range v {
			if i > 0 {
				fmt.Print(", ")
			}
			printValue(item)
		}
		fmt.Println("]")
	case interpreter.DictType:
		// 字典
		fmt.Print("{")
		first := true
		for key, value := range v {
			if !first {
				fmt.Print(", ")
			}
			first = false
			fmt.Printf("%v: ", key)
			printValue(value)
		}
		fmt.Println("}")
	case nil:
		// 不输出nil
	default:
		fmt.Printf("%v\n", v)
	}
}

// 打印单个值
func printValue(value interpreter.Value) {
	switch v := value.(type) {
	case string:
		fmt.Printf("%q", v)
	default:
		fmt.Printf("%v", v)
	}
}

// 打印错误信息
func printErrors(prefix string, errors []string) {
	fmt.Printf("%s:\n", prefix)
	for _, err := range errors {
		fmt.Printf("  %s\n", err)
	}
}

// 处理特殊命令
func handleSpecialCommands(input string) bool {
	trimmed := strings.TrimSpace(input)

	switch strings.ToLower(trimmed) {
	case "clear", "cls":
		clearScreen()
		return true
	case "env", "variables":
		// todo 这里可以添加查看环境变量的功能
		fmt.Println("环境变量功能待实现")
		return true
	}

	return false
}

func clearScreen() {
	// 简单的清屏：打印多个空行
	for i := 0; i < 50; i++ {
		fmt.Println()
	}
}
