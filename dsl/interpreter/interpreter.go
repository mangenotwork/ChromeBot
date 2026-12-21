package interpreter

import (
	"ChromeBot/dsl/ast"
	"ChromeBot/utils"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
)

var IsREPL = false

var Const sync.Map

// ctxSeq 生成进程内唯一的上下文 ID（替代原先基于时间戳的 gt.IDMd5，避免同毫秒重复）。
var ctxSeq atomic.Int64

// Value 值接口
type Value interface{}

// DictType 字典类型
type DictType map[Value]Value

// 将 DictType 转换为可序列化的 map[string]interface{}
func dictToSerializableMap(dt DictType) map[string]interface{} {
	result := make(map[string]interface{})

	// 遍历 DictType 的每一个键值对
	for key, value := range dt {
		// 1. 处理 key：转为字符串
		strKey := convertValueToString(key)

		// 2. 处理 value：递归转换嵌套的 DictType
		strValue := convertValueToSerializable(value)

		result[strKey] = strValue
	}

	return result
}

// 辅助函数：将任意 Value 类型转为字符串（作为 map key）
func convertValueToString(v Value) string {
	switch val := v.(type) {
	case string:
		return val
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(val)
	default:
		// 其他类型（如 nil、结构体），转为 fmt 格式化字符串
		return fmt.Sprintf("%v", val)
	}
}

// 辅助函数：递归处理 Value，将嵌套的 DictType 也转为 map
func convertValueToSerializable(v Value) interface{} {
	// 如果值是 DictType，递归转换
	if dt, ok := v.(DictType); ok {
		return dictToSerializableMap(dt)
	}
	// 如果值是切片/数组，遍历处理其中的元素
	if slice, ok := v.([]Value); ok {
		result := make([]interface{}, len(slice))
		for i, item := range slice {
			result[i] = convertValueToSerializable(item)
		}
		return result
	}
	// 其他原生类型直接返回
	return v
}

// 为 DictType 实现 json.Marshaler 接口（可选，更优雅）
func (dt DictType) MarshalJSON() ([]byte, error) {
	// 转换为可序列化的 map
	serializableMap := dictToSerializableMap(dt)
	// 调用原生 map 的序列化方法
	return json.MarshalIndent(serializableMap, "", "  ")
}

// Function 函数定义
type Function func(args []Value) (Value, error)

// Context 执行上下文
type Context struct {
	parent      *Context
	variables   map[string]Value
	functions   map[string]Function
	returnVal   *Value
	hasReturn   bool
	hasBreak    bool
	hasContinue bool
	id          string
}

type CtxValue struct {
	isParent bool
	ctxID    string
	Value    Value
}

// NewContext 创建上下文
func NewContext(parent *Context) *Context {

	ctx := &Context{
		parent:    parent,
		variables: make(map[string]Value),
		functions: make(map[string]Function),
		id:        strconv.FormatInt(ctxSeq.Add(1), 10),
	}
	utils.Debug("  **************** NewContext 创建上下文   ***************  id = ", ctx.id, " | parent = ", parent)
	return ctx
}

// SetVar 设置变量（只写入当前作用域，不再依据全局映射写回父级）
func (c *Context) SetVar(name string, value Value) {

	// 注意全局常量
	_, ok := Const.Load(name)
	if ok {
		fmt.Printf("[Err]%s已被定义为全局常量 \n", name)
		return
	}

	utils.Debug("设置变量 SetVar -> ", name, value)
	utils.Debugf("val %T %v ", value, value)
	c.variables[name] = value
	utils.Debug(c.variables[name])
}

// GetVar 获取变量（沿父链逐级查找，不扫描子上下文）
func (c *Context) GetVar(name string) (Value, bool) {

	// 优先获取全局常量
	val, ok := Const.Load(name)
	if ok {
		return val, ok
	}

	for ctx := c; ctx != nil; ctx = ctx.parent {
		if val, ok = ctx.variables[name]; ok {
			utils.Debug("获取变量 name=", name, " | val = ", val, " | ok = ", ok, " | ctxid = ", ctx.id)
			return val, ok
		}
	}

	utils.Debug("获取变量失败 name=", name, " | ctxid = ", c.id)
	return nil, false
}

// SetFunc 设置函数
func (c *Context) SetFunc(name string, fn Function) {
	c.functions[name] = fn
}

// GetFunc 获取函数
func (c *Context) GetFunc(name string) (Function, bool) {
	fn, ok := c.functions[name]
	if !ok && c.parent != nil {
		return c.parent.GetFunc(name)
	}
	return fn, ok
}

// Interpreter 解释器
type Interpreter struct {
	global *Context
	errors []error
}

// NewInterpreter 创建解释器
func NewInterpreter() *Interpreter {
	interp := &Interpreter{
		global: NewContext(nil),
		errors: []error{},
	}

	// 注册内置函数
	interp.registerBuiltins()

	return interp
}

// Global 返回全局上下文
func (i *Interpreter) Global() *Context {
	return i.global
}

// Interpret 执行AST
func (i *Interpreter) Interpret(program *ast.Program) (Value, error) {
	utils.Debug("执行AST ....")
	for n, stmt := range program.Statements {
		utils.Debug(n+1, " - Interpret ==> ", stmt)
		_ = i.evaluateStmt(stmt, i.global, n+1)

		// 执行过程中的错误优先返回给调用方（不再 os.Exit，也不能被 return 掩盖）。
		if len(i.errors) > 0 {
			return nil, errors.Join(i.errors...)
		}

		if i.global.hasReturn {
			if i.global.returnVal == nil {
				return nil, nil
			}
			return *i.global.returnVal, nil
		}
	}

	return nil, nil
}

func (i *Interpreter) evaluateStmt(stmt ast.Statement, ctx *Context, hang int) Value {

	utils.Debug("evaluateStmt ==> ", stmt)

	switch s := stmt.(type) {
	case *ast.VarDecl:
		return i.evaluateVarDecl(s, ctx, hang)
	case *ast.AssignStmt:
		return i.evaluateAssignStmt(s, ctx, hang)
	case *ast.ExpressionStmt:
		return i.evaluateExpr(s.Expr, ctx, hang)
	case *ast.BlockStmt:
		return i.evaluateBlockStmt(s, ctx, hang)
	case *ast.IfStmt:
		return i.evaluateIfStmt(s, ctx, hang)
	case *ast.SwitchStmt:
		return i.evaluateSwitchStmt(s, ctx, hang)
	case *ast.WhileStmt:
		return i.evaluateWhileStmt(s, ctx, hang)
	case *ast.ReturnStmt:
		return i.evaluateReturnStmt(s, ctx, hang)
	case *ast.ChromeStmt:
		return i.evaluateChromeStmt(s, ctx, hang)
	case *ast.BreakStmt:
		ctx.hasBreak = true
		return nil
	case *ast.ContinueStmt:
		ctx.hasContinue = true
		return nil
	case *ast.ForStmt:
		return i.evaluateForStmt(s, ctx, hang)
	case *ast.IndexAssignStmt: // 添加下标赋值处理
		return i.evaluateIndexAssignStmt(s, ctx, hang)
	case *ast.ForInStmt:
		return i.evaluateForInStmt(s, ctx, hang)
	case *ast.WhileInStmt:
		return i.evaluateWhileInStmt(s, ctx, hang)
	case *ast.HttpStmt:
		return i.evaluateHttpStmt(s, ctx, hang)
	case *ast.HostStmt:
		return i.evaluateHostStmt(s, ctx, hang)
	default:
		err := fmt.Errorf("不支持的语句类型: %T", stmt)
		fmt.Println("[ERROR] len:", hang, " | ", err)
		i.errors = append(i.errors, err)
	}
	return nil
}

func (i *Interpreter) ErrorShow(hang int, errMsg string) {
	err := fmt.Errorf("%s", errMsg)
	fmt.Println("[ERROR] len:", hang, " | ", err)
	i.errors = append(i.errors, err)
}

func (i *Interpreter) ErrorMessage(errMsg string) {
	err := fmt.Errorf("%s", errMsg)
	fmt.Println("[ERROR]", errMsg)
	i.errors = append(i.errors, err)
}

// Errors 返回解释器累计的错误（供调用方检查）。
func (i *Interpreter) Errors() []error {
	return i.errors
}

func (i *Interpreter) evaluateExpr(expr ast.Expression, ctx *Context, hang int) Value {
	utils.Debug("evaluateExpr ==> ", expr)
	switch e := expr.(type) {

	case *ast.Integer:
		utils.Debug("evaluateExpr ast.Integer ==> ", e.Value)
		return e.Value

	case *ast.Float: // 添加浮点数求值
		utils.Debug("evaluateExpr ast.Float ==> ", e.Value)
		return e.Value

	case *ast.String:
		utils.Debug("evaluateExpr ast.String ==> ", e.Value)
		return e.Value

	case *ast.Boolean:
		utils.Debug("evaluateExpr ast.Boolean ==> ", e.Value)
		return e.Value

	case *ast.Identifier:
		utils.Debug("evaluateExpr ast.Identifier ==> ", e)
		if val, ok := ctx.GetVar(e.Name); ok {
			return val
		}
		err := fmt.Errorf("未定义的变量: %s", e.Name)
		fmt.Println("[ERROR] len:", hang, " | ", err)
		i.errors = append(i.errors, err)

	case *ast.BinaryExpr:
		utils.Debug("evaluateExpr ast.BinaryExpr ==> ", e)
		return i.evaluateBinaryExpr(e, ctx, hang)

	case *ast.UnaryExpr:
		utils.Debug("evaluateExpr ast.UnaryExpr ==> ", e)
		return i.evaluateUnaryExpr(e, ctx, hang)

	case *ast.PostfixExpr: // 添加对自增自减的处理
		utils.Debug("evaluateExpr ast.PostfixExpr ==> ", e)
		return i.evaluatePostfixExpr(e, ctx, hang)

	case *ast.CallExpr:
		utils.Debug("evaluateExpr ast.CallExpr ==> ", e)
		return i.evaluateCallExpr(e, ctx, hang)

	case *ast.List: // 添加列表字面量求值
		utils.Debug("evaluateExpr ast.List ==> ", e)
		return i.evaluateList(e, ctx, hang)

	case *ast.IndexExpr: // 添加下标表达式求值
		utils.Debug("evaluateExpr ast.IndexExpr ==> ", e)
		return i.evaluateIndexExpr(e, ctx, hang)

	case *ast.Dict: // 添加字典字面量求值
		utils.Debug("evaluateExpr ast.Dict ==> ", e)
		return i.evaluateDict(e, ctx, hang)

	case *ast.ChainCallExpr: // 添加链式调用求值
		utils.Debug("evaluateExpr ast.ChainCallExpr ==> ", e)
		return i.evaluateChainCall(e, ctx, hang)

	default:
		err := fmt.Errorf("不支持的表达式类型: %T", expr)
		fmt.Println("[ERROR] len:", hang, " | ", err)
		i.errors = append(i.errors, err)

	}
	return nil
}

func (i *Interpreter) evaluateVarDecl(decl *ast.VarDecl, ctx *Context, hang int) Value {
	var value Value

	if decl.Expr != nil {
		value = i.evaluateExpr(decl.Expr, ctx, hang)
	} else {
		// 默认值
		switch decl.Type {
		case "int":
			value = int64(0)
		case "string":
			value = ""
		case "bool":
			value = false
		default:
			value = nil
		}
	}
	utils.Debug("evaluateVarDecl ==> ", decl.Name.Name, ":", value)
	ctx.SetVar(decl.Name.Name, value)
	return value
}

func (i *Interpreter) evaluateAssignStmt(stmt *ast.AssignStmt, ctx *Context, hang int) Value {
	value := i.evaluateExpr(stmt.Expr, ctx, hang)
	utils.Debug("evaluateAssignStmt ==> ", stmt.Left.Name, ":", value)
	ctx.SetVar(stmt.Left.Name, value)
	return value
}

func (i *Interpreter) evaluateBinaryExpr(expr *ast.BinaryExpr, ctx *Context, hang int) Value {
	left := i.evaluateExpr(expr.Left, ctx, hang)
	right := i.evaluateExpr(expr.Right, ctx, hang)

	// 类型检查和转换
	switch expr.Op {
	case "+":
		return i.add(left, right)
	case "-":
		return i.sub(left, right)
	case "*":
		return i.mul(left, right)
	case "/":
		return i.div(left, right)
	case "%":
		return i.mod(left, right)
	case "==":
		return i.equal(left, right)
	case "!=":
		return !i.equal(left, right)
	case "<":
		return i.less(left, right)
	case "<=":
		return i.less(left, right) || i.equal(left, right)
	case ">":
		return i.greater(left, right)
	case ">=":
		return i.greater(left, right) || i.equal(left, right)
	case "&&":
		return i.bool(left) && i.bool(right)
	case "||":
		return i.bool(left) || i.bool(right)
	default:
		i.errors = append(i.errors, fmt.Errorf("不支持的操作符: %s", expr.Op))
		return nil
	}
}

func (i *Interpreter) evaluateUnaryExpr(expr *ast.UnaryExpr, ctx *Context, hang int) Value {
	right := i.evaluateExpr(expr.Expr, ctx, hang)

	switch expr.Op {
	case "-":
		switch v := right.(type) {
		case int64:
			return -v
		case float64:
			return -v
		default:
			i.errors = append(i.errors, fmt.Errorf("不支持的操作: -%T", right))
			return nil
		}
	case "!":
		return !i.bool(right)
	default:
		i.errors = append(i.errors, fmt.Errorf("不支持的操作符: %s", expr.Op))
		return nil
	}
}

func (i *Interpreter) evaluateCallExpr(expr *ast.CallExpr, ctx *Context, hang int) Value {
	fn, ok := ctx.GetFunc(expr.Function.Name)
	if !ok {
		i.errors = append(i.errors, fmt.Errorf("未定义的函数: %s", expr.Function.Name))
		return nil
	}

	args := make([]Value, len(expr.Args))
	for idx, arg := range expr.Args {
		args[idx] = i.evaluateExpr(arg, ctx, hang)
	}

	result, err := fn(args)
	if err != nil {
		fmt.Printf("[Error] line: %d call %s function error: %v \n", expr.StartPos.Line, expr.Function.Name, err)
		i.errors = append(i.errors, fmt.Errorf("函数调用错误 %s: %v", expr.Function.Name, err))
		return nil
	}

	return result
}

func (i *Interpreter) evaluateBlockStmt(block *ast.BlockStmt, ctx *Context, hang int) Value {
	// 创建一个新的作用域
	newCtx := NewContext(ctx)
	utils.Debug("evaluateBlockStmt ==> ", block.Stmts)

	for _, stmt := range block.Stmts {
		utils.Debug("evaluateBlockStmt is stmt item ==> ", stmt)

		_ = i.evaluateStmt(stmt, newCtx, hang)

		// 正确传播控制流：break/continue 不能当作 return 处理（否则 returnVal 为 nil 会解引用崩溃）
		if newCtx.hasReturn {
			ctx.hasReturn = true
			ctx.returnVal = newCtx.returnVal
			if newCtx.returnVal != nil {
				return *newCtx.returnVal
			}
			return nil
		}
		if newCtx.hasBreak {
			ctx.hasBreak = true
			return nil
		}
		if newCtx.hasContinue {
			ctx.hasContinue = true
			return nil
		}
	}

	return nil
}

func (i *Interpreter) evaluateIfStmt(stmt *ast.IfStmt, ctx *Context, hang int) Value {
	condition := i.evaluateExpr(stmt.Condition, ctx, hang)
	utils.Debug("evaluateBlockStmt ==> ", stmt)
	if i.bool(condition) {
		return i.evaluateBlockStmt(stmt.Then, ctx, hang)
	} else if stmt.Else != nil {
		switch e := stmt.Else.(type) {
		case *ast.BlockStmt:
			return i.evaluateBlockStmt(e, ctx, hang)
		case *ast.IfStmt:
			return i.evaluateIfStmt(e, ctx, hang)
		}
	}

	return nil
}

func (i *Interpreter) evaluateWhileStmt(stmt *ast.WhileStmt, ctx *Context, hang int) Value {
	utils.Debug("evaluateWhileStmt ==> ", stmt)
	for {
		// 检查循环条件
		condition := i.evaluateExpr(stmt.Condition, ctx, hang)
		if !i.bool(condition) {
			break
		}

		// 执行循环体
		loopCtx := NewContext(ctx)

		// 执行循环体
		for _, stmtItem := range stmt.Body.Stmts {
			_ = i.evaluateStmt(stmtItem, loopCtx, hang)

			// 检查是否需要提前退出
			if loopCtx.hasReturn || loopCtx.hasBreak || loopCtx.hasContinue {
				//log.Println("检查到要提前退出")
				break
			}
		}

		// 处理控制流
		if loopCtx.hasReturn {
			ctx.hasReturn = true
			ctx.returnVal = loopCtx.returnVal
			if loopCtx.returnVal != nil {
				return *loopCtx.returnVal
			}
			return nil
		}

		// 先把本轮对变量的修改同步回父作用域，再处理 break/continue，
		// 否则 break 前做出的修改会丢失（例如自增后的计数器）。
		for k, v := range loopCtx.variables {
			ctx.SetVar(k, v) // 直接设置，覆盖原有的值
		}

		if loopCtx.hasBreak {
			break
		}

		if loopCtx.hasContinue {
			continue
		}

	}

	return nil
}

func (i *Interpreter) evaluateForStmt(stmt *ast.ForStmt, ctx *Context, hang int) Value {

	utils.Debug(" ==== evaluateForStmt ==== ")

	if stmt.Init != nil {
		_ = i.evaluateStmt(stmt.Init, ctx, hang)
		if ctx.hasReturn || ctx.hasBreak || ctx.hasContinue {
			return nil
		}
	}

	for {
		// 检查循环条件
		if stmt.Cond != nil {
			condition := i.evaluateExpr(stmt.Cond, ctx, hang)
			if !i.bool(condition) {
				break
			}
		}

		// 执行循环体
		for _, stmtItem := range stmt.Body.Stmts {
			_ = i.evaluateStmt(stmtItem, ctx, hang)

			// 检查控制流
			if ctx.hasReturn {
				if ctx.returnVal != nil {
					return *ctx.returnVal
				}
				return nil
			}
			if ctx.hasBreak {
				ctx.hasBreak = false
				return nil
			}
			if ctx.hasContinue {
				ctx.hasContinue = false
				break
			}
		}

		// 如果是 continue，直接执行后置语句
		if ctx.hasContinue {
			ctx.hasContinue = false
		}

		// 执行后置语句
		if stmt.Post != nil {
			_ = i.evaluateStmt(stmt.Post, ctx, hang)
			if ctx.hasReturn || ctx.hasBreak || ctx.hasContinue {
				return nil
			}
		}

	}

	return nil
}

func (i *Interpreter) evaluateReturnStmt(stmt *ast.ReturnStmt, ctx *Context, hang int) Value {
	var value Value
	if stmt.Expr != nil {
		value = i.evaluateExpr(stmt.Expr, ctx, hang)
	}
	utils.Debug("evaluateReturnStmt ==> ", stmt, value)
	ctx.hasReturn = true
	ctx.returnVal = &value
	return value
}

func (i *Interpreter) evaluateList(list *ast.List, ctx *Context, hang int) Value {
	elements := make([]Value, len(list.Elements))
	for idx, element := range list.Elements {
		elements[idx] = i.evaluateExpr(element, ctx, hang)
	}
	return elements
}

func (i *Interpreter) evaluateIndexExpr(expr *ast.IndexExpr, ctx *Context, hang int) Value {
	// 求值左边的表达式（应该是列表或字典）
	left := i.evaluateExpr(expr.Left, ctx, hang)

	// 求值下标
	index := i.evaluateExpr(expr.Index, ctx, hang)

	// 检查左边是列表还是字典
	switch container := left.(type) {
	case []Value: // 列表
		// 检查下标是否是整数
		idx, ok := index.(int64)
		if !ok {
			i.errors = append(i.errors, fmt.Errorf("列表下标必须是整数，得到: %T", index))
			return nil
		}

		// 检查下标是否越界
		if idx < 0 || idx >= int64(len(container)) {
			i.errors = append(i.errors, fmt.Errorf("列表下标越界: 长度=%d, 下标=%d", len(container), idx))
			return nil
		}

		return container[idx]

	case DictType: // 字典
		// 检查键是否是可哈希的类型
		if !i.isHashable(index) {
			i.errors = append(i.errors, fmt.Errorf("字典键必须是可哈希的类型，得到: %T", index))
			return nil
		}

		// 查找键对应的值
		value, exists := container[index]
		if !exists {
			i.errors = append(i.errors, fmt.Errorf("字典中不存在键: %v", index))
			return nil
		}

		return value

	default:
		i.errors = append(i.errors, fmt.Errorf("下标操作只支持列表或字典，得到: %T", left))
		return nil
	}
}

func (i *Interpreter) evaluateDict(dict *ast.Dict, ctx *Context, hang int) Value {
	// 解析器错误恢复可能留下 nil 节点，避免 range nil 导致崩溃
	if dict == nil {
		i.errors = append(i.errors, fmt.Errorf("字典表达式为空（解析错误）"))
		return DictType{}
	}

	result := make(DictType)

	for keyExpr, valueExpr := range dict.Pairs {
		// 求值键
		key := i.evaluateExpr(keyExpr, ctx, hang)

		// 检查键的类型（在Go中，只有可比较的类型才能作为map的键）
		// 我们只支持基本类型作为键
		if !i.isHashable(key) {
			i.errors = append(i.errors, fmt.Errorf("字典键必须是可哈希的类型，得到: %T", key))
			return nil
		}

		// 求值值
		value := i.evaluateExpr(valueExpr, ctx, hang)

		// 添加到字典
		result[key] = value
	}

	return result
}

// 检查值是否可以作为字典的键
func (i *Interpreter) isHashable(value Value) bool {
	switch value.(type) {
	case int64, float64, string, bool:
		return true
	default:
		return false
	}
}

func (i *Interpreter) evaluateIndexAssignStmt(stmt *ast.IndexAssignStmt, ctx *Context, hang int) Value {
	// 求值右边的表达式
	value := i.evaluateExpr(stmt.Expr, ctx, hang)

	// 获取目标容器和键/下标
	target := stmt.Target.Left
	key := stmt.Target.Index

	// 求值目标容器
	container := i.evaluateExpr(target, ctx, hang)

	// 求值键/下标
	index := i.evaluateExpr(key, ctx, hang)

	// 检查容器类型并赋值
	switch c := container.(type) {
	case []Value: // 列表
		// 检查下标是否是整数
		idx, ok := index.(int64)
		if !ok {
			i.errors = append(i.errors, fmt.Errorf("列表下标必须是整数，得到: %T", index))
			return nil
		}

		// 检查下标是否越界
		if idx < 0 || idx >= int64(len(c)) {
			i.errors = append(i.errors, fmt.Errorf("列表下标越界: 长度=%d, 下标=%d", len(c), idx))
			return nil
		}

		// 赋值
		c[idx] = value

	case DictType: // 字典
		// 检查键是否是可哈希的类型
		if !i.isHashable(index) {
			i.errors = append(i.errors, fmt.Errorf("字典键必须是可哈希的类型，得到: %T", index))
			return nil
		}

		// 赋值（添加或修改）
		c[index] = value

	default:
		i.errors = append(i.errors, fmt.Errorf("下标赋值只支持列表或字典，得到: %T", container))
		return nil
	}

	return value
}

func (i *Interpreter) evaluateChainCall(chain *ast.ChainCallExpr, ctx *Context, hang int) Value {
	utils.Debug("evaluateChainCall ==> ", chain)

	// 存储前一个调用的结果
	var lastResult Value = nil

	// 遍历所有调用
	for callIndex, call := range chain.Calls {
		utils.Debugf("执行链式调用第 %d 个调用: %s", callIndex+1, call.Function.Name)

		// 处理第一个调用
		if callIndex == 0 {
			// 检查是否是特殊标记 "_value"
			if call.Function.Name == "_value" {
				// 这是值包装，直接取值
				if len(call.Args) == 1 {
					lastResult = i.evaluateExpr(call.Args[0], ctx, hang)
					utils.Debugf("第一个是值: %v", lastResult)
				} else {
					i.errors = append(i.errors, fmt.Errorf("值包装应该有1个参数，得到 %d 个", len(call.Args)))
					return nil
				}

			} else {
				// 普通函数调用
				fn, ok := ctx.GetFunc(call.Function.Name)
				if !ok {
					// 可能是变量
					if val, ok := ctx.GetVar(call.Function.Name); ok {
						lastResult = val
						utils.Debugf("第一个是变量 %s: %v", call.Function.Name, lastResult)
					} else {
						i.errors = append(i.errors, fmt.Errorf("未定义的函数或变量: %s", call.Function.Name))
						return nil
					}

				} else {
					// 准备参数
					args := make([]Value, len(call.Args))
					for argIdx, arg := range call.Args {
						args[argIdx] = i.evaluateExpr(arg, ctx, hang)
					}

					// 执行函数
					result, err := fn(args)
					if err != nil {
						i.errors = append(i.errors, fmt.Errorf("链式调用错误 %s: %v", call.Function.Name, err))
						return nil
					}

					lastResult = result
					utils.Debugf("函数 %s 返回: %v", call.Function.Name, result)
				}
			}
		} else {
			// 后续调用必须是函数
			fn, ok := ctx.GetFunc(call.Function.Name)
			if !ok {
				i.errors = append(i.errors, fmt.Errorf("未定义的函数: %s", call.Function.Name))
				return nil
			}

			// 准备参数
			args := make([]Value, len(call.Args))
			for argIdx, arg := range call.Args {
				args[argIdx] = i.evaluateExpr(arg, ctx, hang)
			}

			// 将前一个结果作为第一个参数
			newArgs := make([]Value, len(args)+1)
			newArgs[0] = lastResult
			copy(newArgs[1:], args)

			utils.Debugf("调用 %s 参数: %v", call.Function.Name, newArgs)

			// 执行函数
			result, err := fn(newArgs)
			if err != nil {
				i.errors = append(i.errors, fmt.Errorf("链式调用错误 %s: %v", call.Function.Name, err))
				return nil
			}

			lastResult = result
			utils.Debugf("函数 %s 返回: %v", call.Function.Name, result)
		}
	}

	return lastResult
}

func (i *Interpreter) evaluateSwitchStmt(stmt *ast.SwitchStmt, ctx *Context, hang int) Value {
	// 计算 switch 表达式的值
	switchValue := i.evaluateExpr(stmt.Expr, ctx, hang)
	utils.Debug("evaluateSwitchStmt ==> ", stmt)

	// 遍历所有 case
	for _, caseClause := range stmt.Cases {
		// 检查是否有匹配的 case
		for _, caseValueExpr := range caseClause.Values {
			caseValue := i.evaluateExpr(caseValueExpr, ctx, hang)

			// 比较值是否相等
			if i.equal(switchValue, caseValue) {

				// 为 case 块创建新的上下文
				caseCtx := NewContext(ctx)
				result := i.evaluateBlockStmt(caseClause.Body, caseCtx, hang)

				// case 内的 return 需要继续向上一层传播，否则解释器会继续执行后续语句
				if caseCtx.hasReturn {
					ctx.hasReturn = true
					ctx.returnVal = caseCtx.returnVal
					if caseCtx.returnVal != nil {
						return *caseCtx.returnVal
					}
					return result
				}

				// switch 内的 break 只结束 switch
				caseCtx.hasBreak = false
				return result
			}
		}
	}

	// 执行 default
	if stmt.Default != nil {
		defaultCtx := NewContext(ctx)
		result := i.evaluateBlockStmt(stmt.Default, defaultCtx, hang)
		if defaultCtx.hasReturn {
			ctx.hasReturn = true
			ctx.returnVal = defaultCtx.returnVal
			if defaultCtx.returnVal != nil {
				return *defaultCtx.returnVal
			}
		}
		return result
	}

	return nil
}

// 添加evaluatePostfixExpr函数
func (i *Interpreter) evaluatePostfixExpr(expr *ast.PostfixExpr, ctx *Context, hang int) Value {
	utils.Debugf("evaluatePostfixExpr: 开始，表达式=%v", expr)

	// 先获取原始值
	var originalValue Value
	var target interface{} // 用于存储修改的目标

	switch left := expr.Left.(type) {
	case *ast.Identifier:
		// 变量自增自减
		val, ok := ctx.GetVar(left.Name)
		if !ok {
			i.errors = append(i.errors, fmt.Errorf("未定义的变量: %s", left.Name))
			return nil
		}
		originalValue = val
		target = left // 存储标识符以便修改

	case *ast.IndexExpr:
		// 列表或字典元素自增自减
		// 先获取容器和索引
		container := i.evaluateExpr(left.Left, ctx, hang)
		index := i.evaluateExpr(left.Index, ctx, hang)

		// 根据容器类型获取原始值
		switch c := container.(type) {
		case []Value: // 列表
			idx, ok := index.(int64)
			if !ok {
				i.errors = append(i.errors, fmt.Errorf("列表下标必须是整数"))
				return nil
			}
			if idx < 0 || idx >= int64(len(c)) {
				i.errors = append(i.errors, fmt.Errorf("列表下标越界"))
				return nil
			}
			originalValue = c[idx]
			target = &indexTarget{
				container: container,
				index:     idx,
				isList:    true,
			}

		case DictType: // 字典
			if !i.isHashable(index) {
				i.errors = append(i.errors, fmt.Errorf("字典键必须是可哈希类型"))
				return nil
			}
			val, exists := c[index]
			if !exists {
				i.errors = append(i.errors, fmt.Errorf("字典中不存在键: %v", index))
				return nil
			}
			originalValue = val
			target = &indexTarget{
				container: container,
				index:     index,
				isDict:    true,
			}

		default:
			i.errors = append(i.errors, fmt.Errorf("下标操作只支持列表或字典"))
			return nil
		}

	case *ast.Integer, *ast.Float:
		// 数字字面量自增自减
		fmt.Printf("自增自减操作不能用于数字字面量")

	default:
		i.errors = append(i.errors, fmt.Errorf("不支持的左值类型: %T", left))
		return nil
	}

	utils.Debugf("原始值: %v, 操作符: %s", originalValue, expr.Op)

	// 根据操作符计算新值
	var newValue Value
	switch expr.Op {
	case "++":
		newValue = i.increment(originalValue)
	case "--":
		newValue = i.decrement(originalValue)
	default:
		i.errors = append(i.errors, fmt.Errorf("不支持的操作符: %s", expr.Op))
		return nil
	}

	// 如果目标存在，更新值
	if target != nil {
		switch t := target.(type) {
		case *ast.Identifier:
			// 更新变量
			utils.Debugf("%s 更新变量 %s: %v -> %v", ctx.id, t.Name, originalValue, newValue)
			ctx.SetVar(t.Name, newValue)

		case *indexTarget:
			// 更新列表或字典元素
			if t.isList {
				idx := t.index.(int64)
				container := t.container.([]Value)
				container[idx] = newValue
				utils.Debugf("更新列表元素[%d]: %v -> %v", idx, originalValue, newValue)
			} else if t.isDict {
				container := t.container.(DictType)
				container[t.index] = newValue
				utils.Debugf("更新字典元素[%v]: %v -> %v", t.index, originalValue, newValue)
			}
		}
	}

	// 后置操作返回原始值
	return originalValue
}

// 辅助结构，用于存储下标目标
type indexTarget struct {
	container interface{}
	index     interface{}
	isList    bool
	isDict    bool
}

// 添加increment函数
func (i *Interpreter) increment(value Value) Value {
	switch v := value.(type) {
	case int64:
		return v + 1
	case float64:
		return v + 1.0
	default:
		i.errors = append(i.errors, fmt.Errorf("自增操作不支持的类型: %T", value))
		return value
	}
}

// 添加decrement函数
func (i *Interpreter) decrement(value Value) Value {
	switch v := value.(type) {
	case int64:
		return v - 1
	case float64:
		return v - 1.0
	default:
		i.errors = append(i.errors, fmt.Errorf("自减操作不支持的类型: %T", value))
		return value
	}
}

// evaluateForInStmt 执行 for...in 语句
func (i *Interpreter) evaluateForInStmt(stmt *ast.ForInStmt, ctx *Context, hang int) Value {
	utils.Debug("evaluateForInStmt ==> ", stmt)

	// 获取容器
	container := i.evaluateExpr(stmt.Container, ctx, hang)
	if container == nil {
		i.errors = append(i.errors, fmt.Errorf("for...in语句的容器表达式求值为空"))
		return nil
	}

	// 检查变量数量
	if len(stmt.VarNames) > 2 {
		i.errors = append(i.errors,
			fmt.Errorf("for...in语句最多支持2个变量，得到: %d", len(stmt.VarNames)))
		return nil
	}

	utils.Debugf("for...in: 容器类型 = %T, 变量数 = %d", container, len(stmt.VarNames))

	// 遍历容器
	switch c := container.(type) {
	case []Value: // 列表
		if len(stmt.VarNames) == 1 {
			// 单变量模式：elem in list -> elem 是元素值
			for idx := 0; idx < len(c); idx++ {
				if !i.executeForInIteration(stmt, ctx, hang, []Value{c[idx]}) {
					break
				}
			}
		} else if len(stmt.VarNames) == 2 {
			// 双变量模式：i, val in list -> i 是索引，val 是值
			for idx := 0; idx < len(c); idx++ {
				if !i.executeForInIteration(stmt, ctx, hang, []Value{int64(idx), c[idx]}) {
					break
				}
			}
		}

	case DictType: // 字典
		if len(stmt.VarNames) == 1 {
			// 单变量模式：key in dict -> key 是键
			for key := range c {
				if !i.executeForInIteration(stmt, ctx, hang, []Value{key}) {
					break
				}
			}
		} else if len(stmt.VarNames) == 2 {
			// 双变量模式：key, value in dict
			for key, value := range c {
				if !i.executeForInIteration(stmt, ctx, hang, []Value{key, value}) {
					break
				}
			}
		}

	default:
		i.errors = append(i.errors,
			fmt.Errorf("for...in语句只支持列表或字典，得到: %T", container))
		return nil
	}

	return nil
}

// executeForInIteration 执行 for...in 循环的一次迭代
func (i *Interpreter) executeForInIteration(stmt *ast.ForInStmt, ctx *Context, hang int, values []Value) bool {
	// 创建新的作用域
	loopCtx := NewContext(ctx)

	// 设置循环变量
	for idx, varName := range stmt.VarNames {
		if idx < len(values) {
			loopCtx.SetVar(varName.Name, values[idx])
			utils.Debugf("设置循环变量 %s = %v", varName.Name, values[idx])

			// 同时设置到父作用域，以便内层循环可以访问
			ctx.SetVar(varName.Name, values[idx])
		}
	}

	// 执行循环体
	for _, stmtItem := range stmt.Body.Stmts {
		_ = i.evaluateStmt(stmtItem, loopCtx, hang)

		// 检查控制流
		if loopCtx.hasReturn {
			ctx.hasReturn = true
			ctx.returnVal = loopCtx.returnVal
			utils.Debug("检测到 return，停止循环")
			return false
		}
		if loopCtx.hasBreak || loopCtx.hasContinue {
			break
		}
	}

	// 先把本轮修改同步到父作用域，再处理 break（避免 break 前修改的变量丢失）
	for k, v := range loopCtx.variables {
		// 跳过循环变量（已经设置过了）
		isLoopVar := false
		for _, varName := range stmt.VarNames {
			if k == varName.Name {
				isLoopVar = true
				break
			}
		}
		if !isLoopVar {
			ctx.SetVar(k, v)
			utils.Debugf("同步变量到父作用域: %s = %v", k, v)
		}
	}

	// 处理控制流
	if loopCtx.hasReturn {
		ctx.hasReturn = true
		ctx.returnVal = loopCtx.returnVal
		utils.Debug("检测到 return，停止循环")
		return false
	}

	if loopCtx.hasBreak {
		utils.Debug("检测到 break，停止循环")
		return false
	}

	if loopCtx.hasContinue {
		utils.Debug("检测到 continue，跳过本次迭代剩余部分")
	}

	return true
}

// evaluateWhileInStmt 执行 while...in 语句
func (i *Interpreter) evaluateWhileInStmt(stmt *ast.WhileInStmt, ctx *Context, hang int) Value {
	utils.Debug("evaluateWhileInStmt ==> ", stmt)

	// 获取容器
	container := i.evaluateExpr(stmt.Container, ctx, hang)
	if container == nil {
		i.errors = append(i.errors, fmt.Errorf("while...in语句的容器表达式求值为空"))
		return nil
	}

	// 检查变量数量
	if len(stmt.VarNames) > 2 {
		i.errors = append(i.errors,
			fmt.Errorf("while...in语句最多支持2个变量，得到: %d", len(stmt.VarNames)))
		return nil
	}

	// 遍历容器
	switch c := container.(type) {
	case []Value: // 列表
		if len(stmt.VarNames) == 1 {
			// 单变量模式：elem in list -> elem 是元素值
			idx := 0
			for idx < len(c) {
				if !i.executeWhileInIteration(stmt, ctx, hang, []Value{c[idx]}) {
					break
				}
				idx++
			}
		} else if len(stmt.VarNames) == 2 {
			// 双变量模式：i, val in list -> i 是索引，val 是值
			idx := 0
			for idx < len(c) {
				if !i.executeWhileInIteration(stmt, ctx, hang, []Value{int64(idx), c[idx]}) {
					break
				}
				idx++
			}
		}

	case DictType: // 字典
		// 将键收集到切片中，因为map遍历顺序不确定
		keys := make([]Value, 0, len(c))
		for key := range c {
			keys = append(keys, key)
		}

		if len(stmt.VarNames) == 1 {
			// 单变量模式：key in dict -> key 是键
			idx := 0
			for idx < len(keys) {
				if !i.executeWhileInIteration(stmt, ctx, hang, []Value{keys[idx]}) {
					break
				}
				idx++
			}
		} else if len(stmt.VarNames) == 2 {
			// 双变量模式：key, value in dict
			idx := 0
			for idx < len(keys) {
				key := keys[idx]
				value := c[key]
				if !i.executeWhileInIteration(stmt, ctx, hang, []Value{key, value}) {
					break
				}
				idx++
			}
		}

	default:
		i.errors = append(i.errors,
			fmt.Errorf("while...in语句只支持列表或字典，得到: %T", container))
		return nil
	}

	return nil
}

// executeWhileInIteration 执行 while...in 循环的一次迭代
func (i *Interpreter) executeWhileInIteration(stmt *ast.WhileInStmt, ctx *Context, hang int, values []Value) bool {
	// 创建新的作用域
	loopCtx := NewContext(ctx)

	// 设置循环变量
	for idx, varName := range stmt.VarNames {
		if idx < len(values) {
			loopCtx.SetVar(varName.Name, values[idx])
		}
	}

	// 执行循环体
	for _, stmtItem := range stmt.Body.Stmts {
		_ = i.evaluateStmt(stmtItem, loopCtx, hang)

		// 检查控制流
		if loopCtx.hasReturn {
			ctx.hasReturn = true
			ctx.returnVal = loopCtx.returnVal
			return false
		}
		if loopCtx.hasBreak || loopCtx.hasContinue {
			break
		}
	}

	// 先把本轮修改同步到父作用域，再处理 break
	for k, v := range loopCtx.variables {
		ctx.SetVar(k, v)
	}

	// 处理控制流
	if loopCtx.hasReturn {
		ctx.hasReturn = true
		ctx.returnVal = loopCtx.returnVal
		return false
	}
	if loopCtx.hasBreak {
		return false
	}

	return true
}
