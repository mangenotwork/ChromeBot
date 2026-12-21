package parser

import (
	"ChromeBot/dsl/ast"
	"ChromeBot/dsl/lexer"
	"ChromeBot/utils"
	"fmt"
	"strconv"
	"strings"
)

type Parser struct {
	lexer  *lexer.Lexer
	curTok lexer.Token
	errors []string
	depth  int
}

func New(l *lexer.Lexer) *Parser {
	p := &Parser{
		lexer:  l,
		errors: make([]string, 0),
		depth:  0,
	}
	p.nextToken() // 读取第一个token
	return p
}

// 最大递归深度
const maxParseDepth = 1000

func (p *Parser) checkDepth() bool {
	if p.depth > maxParseDepth {
		p.addError("解析递归深度超过限制")
		return false
	}
	return true
}

func (p *Parser) enter() {
	p.depth++
}

func (p *Parser) leave() {
	p.depth--
}

func (p *Parser) nextToken() {
	p.curTok = p.lexer.NextToken()
}

func (p *Parser) curTokenIs(t lexer.TokenType) bool {
	return p.curTok.Type == t
}

func (p *Parser) expect(t lexer.TokenType, msg ...string) bool {
	if !p.checkDepth() {
		return false
	}

	if p.curTokenIs(t) {
		p.nextToken()
		return true
	}

	// 构建错误消息
	errorMsg := fmt.Sprintf("期望 %s", t)
	if len(msg) > 0 {
		errorMsg = msg[0]
	}

	p.addError("%s，得到 %s (%s)", errorMsg, p.curTok.Type, p.curTok.Literal)
	return false
}

func (p *Parser) Errors() []string {
	return p.errors
}

func (p *Parser) addError(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fullMsg := fmt.Sprintf("第%d行第%d列: %s", p.curTok.Line, p.curTok.Column, msg)
	p.errors = append(p.errors, fullMsg)
}

// Cleanup 清理解析器资源
func (p *Parser) Cleanup() {
	p.errors = nil
	p.lexer = nil
}

func (p *Parser) ParseProgram() *ast.Program {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	program := &ast.Program{
		StartPos: ast.Position{Line: 1, Column: 1},
	}

	for !p.curTokenIs(lexer.TokenEOF) {
		// 空语句：语句位置上的单独分号直接跳过。
		// 修复“块语句结束后紧跟分号”时反复在同一 token 上报错的问题。
		if p.curTokenIs(lexer.TokenSemicolon) {
			p.nextToken()
			continue
		}

		stmt := p.parseStatement()
		if stmt != nil {
			program.Statements = append(program.Statements, stmt)
		} else {
			// 如果解析失败，收集错误并尝试恢复
			if len(p.errors) == 0 {
				p.addError("语句解析失败")
			}
			// 如果解析失败，恢复
			//p.recoverFromError()
		}

		// 如果错误太多，提前停止
		if len(p.errors) > 5 {
			break
		}
	}

	return program
}

// recoverFromError 从解析错误中恢复
func (p *Parser) recoverFromError() {
	// 记录开始恢复的位置
	startLine := p.curTok.Line
	startColumn := p.curTok.Column

	// 跳过当前token，直到找到语句边界
	for !p.curTokenIs(lexer.TokenEOF) {
		// 语句边界标记
		if p.curTokenIs(lexer.TokenSemicolon) ||
			p.curTokenIs(lexer.TokenRBrace) ||
			p.curTokenIs(lexer.TokenLBrace) ||
			p.curTokenIs(lexer.TokenIf) ||
			p.curTokenIs(lexer.TokenWhile) ||
			p.curTokenIs(lexer.TokenFor) ||
			p.curTokenIs(lexer.TokenReturn) ||
			p.curTokenIs(lexer.TokenVar) {

			// 找到了语句边界，停止恢复
			utils.Debugf("错误恢复: 在 %d:%d 找到语句边界 %s", p.curTok.Line, p.curTok.Column, p.curTok.Type)
			break
		}

		p.nextToken()
	}

	// 如果跳过了很多token，添加一个信息
	if p.curTok.Line > startLine || (p.curTok.Line == startLine && p.curTok.Column > startColumn+10) {
		utils.Debugf("错误恢复: 从 %d:%d 跳到 %d:%d", startLine, startColumn, p.curTok.Line, p.curTok.Column)
	}
}

// CleanErrors 清理和过滤错误信息
func (p *Parser) CleanErrors() []string {

	if len(p.errors) == 0 {
		return p.errors
	}

	seen := make(map[string]bool)
	cleaned := make([]string, 0, len(p.errors))

	for _, err := range p.errors {
		if !seen[err] {
			seen[err] = true
			cleaned = append(cleaned, err)
		}
	}

	// 如果错误太多，只保留前5个
	if len(cleaned) > 5 {
		cleaned = cleaned[:5]
		cleaned = append(cleaned, "... 还有更多错误")
	}

	return cleaned
}

func (p *Parser) parseStatement() ast.Statement {
	if !p.checkDepth() {
		return nil
	}
	utils.Debug("parseStatement = ", p.curTok)

	p.enter()
	defer p.leave()

	switch p.curTok.Type {
	case lexer.TokenVar:
		return p.parseVarStatement()
	case lexer.TokenIf:
		return p.parseIfStatement()
	case lexer.TokenSwitch:
		return p.parseSwitchStatement()
	case lexer.TokenReturn:
		return p.parseReturnStatement()
	case lexer.TokenLBrace:
		return p.parseBlockStatement()
	case lexer.TokenBreak:
		return p.parseBreakStatement()
	case lexer.TokenContinue:
		return p.parseContinueStatement()
	case lexer.TokenFor:
		return p.parseForOrForIn()
	case lexer.TokenWhile:
		return p.parseWhileOrWhileIn()
	case lexer.TokenChrome:
		return p.parseChromeStatement()
	case lexer.TokenHttp:
		return p.parseHttpStatement()
	case lexer.TokenHost:
		return p.parseHostStatement()
	default:
		return p.parseSimpleStatement()
	}
}

func (p *Parser) parseSimpleStatement() ast.Statement {
	if !p.checkDepth() {
		return nil
	}
	utils.Debug("parseSimpleStatement = ", p.curTok)

	p.enter()
	defer p.leave()

	// 保存当前位置
	line := p.curTok.Line
	column := p.curTok.Column

	// 尝试解析表达式
	expr := p.parseExpression()
	if expr == nil {
		return nil
	}

	// 检查是否是赋值
	if p.curTokenIs(lexer.TokenAssign) {
		// 检查左边是否是标识符或下标表达式
		switch left := expr.(type) {
		case *ast.Identifier:
			// 普通变量赋值
			p.nextToken() // 跳过 =
			right := p.parseExpression()
			if right == nil {
				return nil
			}

			stmt := &ast.AssignStmt{
				StartPos: ast.Position{
					Line:   line,
					Column: column,
				},
				Left: left,
				Expr: right,
			}

			// 跳过分号
			if p.curTokenIs(lexer.TokenSemicolon) {
				p.nextToken()
			}
			return stmt

		case *ast.IndexExpr:
			// 字典或列表元素赋值
			p.nextToken() // 跳过 =
			right := p.parseExpression()
			if right == nil {
				return nil
			}

			stmt := &ast.IndexAssignStmt{
				StartPos: ast.Position{
					Line:   line,
					Column: column,
				},
				Target: left,
				Expr:   right,
			}

			// 跳过分号
			if p.curTokenIs(lexer.TokenSemicolon) {
				p.nextToken()
			}
			return stmt

		default:
			p.addError(fmt.Sprintf("第%d行第%d列: 赋值目标必须是标识符或下标表达式", line, column))
			return nil
		}
	}

	// 如果不是赋值，就是表达式语句
	stmt := &ast.ExpressionStmt{
		StartPos: ast.Position{
			Line:   line,
			Column: column,
		},
		Expr: expr,
	}

	// 跳过分号
	if p.curTokenIs(lexer.TokenSemicolon) {
		p.nextToken() // 跳过 ;
	}

	return stmt
}

func (p *Parser) parseVarStatement() *ast.VarDecl {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.VarDecl{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	p.expect(lexer.TokenVar, "变量声明") // 跳过 var

	if !p.curTokenIs(lexer.TokenIdent) {
		p.addError(fmt.Sprintf("第%d行第%d列: 期望标识符", p.curTok.Line, p.curTok.Column))
		return nil
	}

	stmt.Name = &ast.Identifier{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Name: p.curTok.Literal,
	}

	p.nextToken() // 跳过标识符

	// 可选类型注解
	if p.curTokenIs(lexer.TokenColon) {
		p.nextToken()
		if p.curTokenIs(lexer.TokenIdent) {
			stmt.Type = p.curTok.Literal
			p.nextToken()
		} else {
			p.addError(fmt.Sprintf("第%d行第%d列: 期望类型标识符", p.curTok.Line, p.curTok.Column))
		}
	} else {
		stmt.Type = "auto"
	}

	// 可选初始化
	if p.curTokenIs(lexer.TokenAssign) {
		p.nextToken()
		stmt.Expr = p.parseExpression()
	}

	if p.curTokenIs(lexer.TokenSemicolon) {
		p.nextToken() // 跳过 ;
	}
	return stmt
}

func (p *Parser) parseIfStatement() *ast.IfStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	return p.parseIfOrElifStatement(false)
}

// parseIfOrElifStatement 解析 if 或 elif 语句
// isElif 表示当前解析的是否是 elif 分支
func (p *Parser) parseIfOrElifStatement(isElif bool) *ast.IfStmt {
	stmt := &ast.IfStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	// 如果不是 elif，跳过 if 关键字
	if !isElif {
		p.expect(lexer.TokenIf, "if语句")
	}

	// 检查是否有条件表达式
	if p.curTokenIs(lexer.TokenLBrace) {
		p.addError("if语句缺少条件表达式")
		return nil
	}

	// 解析条件表达式
	stmt.Condition = p.parseExpression()
	if stmt.Condition == nil {
		p.addError("if语句条件表达式解析失败")
		return nil
	}

	// 解析 then 块
	stmt.Then = p.parseBlockStatement()
	if stmt.Then == nil {
		p.addError("if语句需要代码块")
		return nil
	}

	// 解析可选的 else 或 elif
	if p.curTokenIs(lexer.TokenElse) || p.curTokenIs(lexer.TokenElif) {
		// 记录当前 token 类型
		tokType := p.curTok.Type
		p.nextToken() // 跳过 else 或 elif

		if tokType == lexer.TokenElif {
			// 处理 elif
			stmt.Else = p.parseIfOrElifStatement(true)
		} else if p.curTokenIs(lexer.TokenIf) {
			// 处理 else if
			stmt.Else = p.parseIfOrElifStatement(false)
		} else {
			// 处理 else 块
			stmt.Else = p.parseBlockStatement()
		}
	}

	return stmt
}

func (p *Parser) parseWhileStatement() *ast.WhileStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.WhileStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	p.expect(lexer.TokenWhile, "while语句") // 跳过 while

	// 不需要括号，直接解析条件
	stmt.Condition = p.parseExpression()
	if stmt.Condition == nil {
		return nil
	}

	// 解析循环体
	stmt.Body = p.parseBlockStatement()
	if stmt.Body == nil {
		return nil
	}

	return stmt
}

func (p *Parser) parseBreakStatement() *ast.BreakStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.BreakStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	// 跳过 break
	p.nextToken()

	// 跳过分号
	if p.curTokenIs(lexer.TokenSemicolon) {
		p.nextToken() // 跳过 ;
	}

	return stmt
}

func (p *Parser) parseContinueStatement() *ast.ContinueStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.ContinueStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	// 跳过 continue
	p.nextToken()

	// 跳过期待分号
	if p.curTokenIs(lexer.TokenSemicolon) {
		p.nextToken() // 跳过 ;
	}

	return stmt
}

func (p *Parser) parseForStatement() *ast.ForStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.ForStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	// 跳过 for
	if !p.expect(lexer.TokenFor, "for") {
		return nil
	}

	// 情况1: for { ... } 无限循环
	if p.curTokenIs(lexer.TokenLBrace) {
		stmt.Body = p.parseBlockStatement()
		return stmt
	}

	// 检查是否是 var 声明
	if p.curTokenIs(lexer.TokenVar) {
		// 情况: for var i = 0; i < 5; i++
		stmt.Init = p.parseInitStatement() // 解析 var 声明
		// 跳过分号
		if p.curTokenIs(lexer.TokenSemicolon) {
			p.nextToken() // 跳过 ;
		}

		// 继续解析剩余部分
		return p.parseForRemaining(stmt)
	} else if p.curTokenIs(lexer.TokenSemicolon) {
		// 情况: for ; i < 5; i++
		p.nextToken() // 跳过分号
		return p.parseForRemaining(stmt)
	} else {
		expr := p.parseExpression()
		if expr == nil {
			p.addError("for语句解析错误")
			return nil
		}
		// 检查下一个 token
		if p.curTokenIs(lexer.TokenLBrace) {
			// 表达式后面是 {，说明是 for condition { ... } 形式
			stmt.Cond = expr
			stmt.Body = p.parseBlockStatement()
			return stmt
		} else if p.curTokenIs(lexer.TokenSemicolon) {
			// 表达式后面是分号，说明是标准 for 循环
			stmt.Init = &ast.ExpressionStmt{Expr: expr}
			p.nextToken() // 跳过分号
			return p.parseForRemaining(stmt)
		} else {
			p.addError(fmt.Sprintf("for语句语法错误，期望 '{' 或 ';'，得到: %s", p.curTok.Literal))
			return nil
		}
	}
}

// 解析 for 循环的剩余部分（条件和后置）
func (p *Parser) parseForRemaining(stmt *ast.ForStmt) *ast.ForStmt {
	// 解析条件部分
	if p.curTokenIs(lexer.TokenSemicolon) { // 没有条件
		p.nextToken() // 跳过分号
	} else {
		stmt.Cond = p.parseExpression()
		if stmt.Cond == nil {
			p.addError("for语句条件解析错误")
			return nil
		}

		if p.curTokenIs(lexer.TokenSemicolon) {
			p.nextToken() // 跳过 ;
		}
	}

	// 解析后置部分
	if !p.curTokenIs(lexer.TokenLBrace) {
		stmt.Post = p.parsePostStatement()
		if stmt.Post == nil {
			p.addError("for语句后置部分解析错误")
			return nil
		}
	}

	// 解析循环体
	stmt.Body = p.parseBlockStatement()
	if stmt.Body == nil {
		return nil
	}

	return stmt
}

// 解析 for 循环的初始化语句
func (p *Parser) parseInitStatement() ast.Statement {
	// 如果直接是分号，表示没有初始化语句
	if p.curTokenIs(lexer.TokenSemicolon) {
		return nil
	}

	// 可能是 var 声明
	if p.curTokenIs(lexer.TokenVar) {
		return p.parseVarStatement()
	}

	// 保存当前 token 以便回溯
	saveTok := p.curTok
	// 尝试解析为表达式语句
	expr := p.parseExpression()
	if expr == nil {
		// 解析失败，恢复保存的 token
		p.curTok = saveTok
		return nil
	}

	// 检查是否是赋值表达式
	switch expr.(type) {
	case *ast.Identifier:
		if p.curTokenIs(lexer.TokenAssign) {
			p.curTok = saveTok
			return p.parseSimpleStatement()
		}
		return &ast.ExpressionStmt{Expr: expr}
	default:
		// 其他表达式
		return &ast.ExpressionStmt{Expr: expr}
	}
}

// 解析 for 循环的后置语句
func (p *Parser) parsePostStatement() ast.Statement {
	if p.curTokenIs(lexer.TokenLBrace) || p.curTokenIs(lexer.TokenRParen) {
		return nil
	}

	// 解析表达式语句
	return p.parseSimpleStatement()
}

func (p *Parser) parseReturnStatement() *ast.ReturnStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.ReturnStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	p.expect(lexer.TokenReturn, "return语句") // 跳过 return

	if !p.curTokenIs(lexer.TokenSemicolon) {
		stmt.Expr = p.parseExpression()
	}

	if p.curTokenIs(lexer.TokenSemicolon) {
		p.nextToken() // 跳过 ;
	}
	return stmt
}

func (p *Parser) parseBlockStatement() *ast.BlockStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	block := &ast.BlockStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	p.expect(lexer.TokenLBrace, "代码块开始") // 跳过 {

	for !p.curTokenIs(lexer.TokenRBrace) && !p.curTokenIs(lexer.TokenEOF) {
		// 空语句：跳过块内单独的分号。
		// recoverFromError 会把分号视为语句边界原地返回，若不在循环开头消费分号，
		// “块语句/语句结束后紧跟分号”的输入会在此处无限循环。
		if p.curTokenIs(lexer.TokenSemicolon) {
			p.nextToken()
			continue
		}

		before := p.curTok
		stmt := p.parseStatement()
		if stmt != nil {
			block.Stmts = append(block.Stmts, stmt)
		} else {
			// 解析失败，尝试恢复
			p.recoverFromError()
		}

		// 防御性推进：解析失败且当前 token 未前进时强制消费一个 token，保证循环一定收敛
		if p.curTok == before {
			p.addError("代码块中的语句无法解析，跳过: %s", p.curTok.Type)
			p.nextToken()
		}
	}

	p.expect(lexer.TokenRBrace, "代码块结束") // 跳过 }
	return block
}

// 表达式解析
func (p *Parser) parseExpression() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	utils.Debugf("parseExpression: 开始解析表达式，当前token: %v", p.curTok)

	p.enter()
	defer p.leave()

	expr := p.parseLogicalOr()
	if expr == nil {
		// 尝试给出更具体的错误信息
		switch p.curTok.Type {
		case lexer.TokenRBrace, lexer.TokenRParen, lexer.TokenRBracket:
			p.addError("表达式不完整")
		case lexer.TokenSemicolon:
			p.addError("表达式不能以分号开始")
		case lexer.TokenEOF:
			p.addError("表达式不完整，文件已结束")
		default:
			p.addError("无法解析表达式，遇到: %s (%s)",
				p.curTok.Type, p.curTok.Literal)
		}
		return nil
	}
	return expr
}

func (p *Parser) parseLogicalOr() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debug("parseLogicalOr = ", p.curTok)

	expr := p.parseLogicalAnd()
	if expr == nil {
		return nil
	}

	for p.curTokenIs(lexer.TokenOr) {

		op := p.curTok.Literal
		p.nextToken()
		right := p.parseLogicalAnd()
		if right == nil {
			return expr
		}

		expr = &ast.BinaryExpr{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Left:  expr,
			Op:    op,
			Right: right,
		}
	}

	return expr
}

func (p *Parser) parseLogicalAnd() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	expr := p.parseEquality()
	if expr == nil {
		return nil
	}

	for p.curTokenIs(lexer.TokenAnd) {
		op := p.curTok.Literal
		p.nextToken()
		right := p.parseEquality()
		if right == nil {
			return expr
		}
		expr = &ast.BinaryExpr{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Left:  expr,
			Op:    op,
			Right: right,
		}
	}
	return expr
}

func (p *Parser) parseEquality() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	expr := p.parseComparison()
	if expr == nil {
		return nil
	}

	for p.curTokenIs(lexer.TokenEQ) || p.curTokenIs(lexer.TokenNE) {
		op := p.curTok.Literal
		p.nextToken()
		right := p.parseComparison()
		if right == nil {
			return expr
		}

		expr = &ast.BinaryExpr{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Left:  expr,
			Op:    op,
			Right: right,
		}
	}

	return expr
}

func (p *Parser) parseComparison() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	expr := p.parseTerm()
	if expr == nil {
		return nil
	}

	for p.curTokenIs(lexer.TokenLT) || p.curTokenIs(lexer.TokenLE) ||
		p.curTokenIs(lexer.TokenGT) || p.curTokenIs(lexer.TokenGE) {
		op := p.curTok.Literal
		p.nextToken()
		right := p.parseTerm()
		if right == nil {
			return expr
		}

		expr = &ast.BinaryExpr{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Left:  expr,
			Op:    op,
			Right: right,
		}
	}

	return expr
}

func (p *Parser) parseTerm() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()
	utils.Debug("parseTerm =  ", p.curTok)
	expr := p.parseFactor()
	if expr == nil {
		return nil
	}

	for p.curTokenIs(lexer.TokenPlus) || p.curTokenIs(lexer.TokenMinus) {

		op := p.curTok.Literal
		p.nextToken()
		right := p.parseFactor()
		if right == nil {
			return expr
		}

		expr = &ast.BinaryExpr{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Left:  expr,
			Op:    op,
			Right: right,
		}
	}

	return expr
}

func (p *Parser) parseFactor() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()
	utils.Debug("parseFactor =  ", p.curTok)
	expr := p.parseUnary()
	if expr == nil {
		return nil
	}

	for p.curTokenIs(lexer.TokenAsterisk) || p.curTokenIs(lexer.TokenSlash) || p.curTokenIs(lexer.TokenMod) {
		op := p.curTok.Literal
		p.nextToken()
		right := p.parseUnary()
		if right == nil {
			return expr
		}

		expr = &ast.BinaryExpr{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Left:  expr,
			Op:    op,
			Right: right,
		}
	}

	return expr
}

func (p *Parser) parseUnary() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debug("parseUnary =  ", p.curTok)

	if p.curTokenIs(lexer.TokenNot) || p.curTokenIs(lexer.TokenMinus) {

		op := p.curTok.Literal
		p.nextToken()
		expr := p.parseUnary()
		if expr == nil {
			return nil
		}

		return &ast.UnaryExpr{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Op:   op,
			Expr: expr,
		}
	}

	return p.parseCallOrIndex()
}

func (p *Parser) parsePrimary() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debug("parsePrimary =  ", p.curTok)

	switch p.curTok.Type {
	case lexer.TokenIdent:
		return p.parseIdentifierOrCall()
	case lexer.TokenInt:
		// 检查是否是浮点数（包含小数点）
		if strings.Contains(p.curTok.Literal, ".") {
			return p.parseFloat()
		}
		return p.parseInteger()
	case lexer.TokenFloat:
		return p.parseFloat()
	case lexer.TokenString:
		return p.parseString()
	case lexer.TokenTrue, lexer.TokenFalse:
		return p.parseBoolean()
	case lexer.TokenLParen:
		return p.parseGroupedExpression()
	case lexer.TokenLBracket: // 添加列表字面量解析
		return p.parseListLiteral()
	case lexer.TokenLBrace: // 字典字面量
		return p.parseDictLiteral()
	default:
		p.addError("期望表达式，得到: %s (%s)", p.curTok.Type, p.curTok.Literal)
		return nil
	}
}

// 函数解析
func (p *Parser) parseIdentifierOrCall() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debugf("parseIdentifierOrCall: 当前token: %v", p.curTok)

	// 保存标识符位置
	line := p.curTok.Line
	column := p.curTok.Column
	name := p.curTok.Literal

	// 创建标识符
	ident := &ast.Identifier{
		StartPos: ast.Position{
			Line:   line,
			Column: column,
		},
		Name: name,
	}

	// 跳过标识符
	p.nextToken()

	utils.Debugf("parseIdentifierOrCall: 返回标识符: %s", name)
	return ident

}

func (p *Parser) parseInteger() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	// 检查是否是浮点数
	if strings.Contains(p.curTok.Literal, ".") {
		// 这实际上是浮点数，调用 parseFloat
		return p.parseFloat()
	}

	value, err := strconv.ParseInt(p.curTok.Literal, 10, 64)
	if err != nil {
		p.addError(fmt.Sprintf("第%d行第%d列: 无法解析整数: %s", p.curTok.Line, p.curTok.Column, p.curTok.Literal))
		return nil
	}

	expr := &ast.Integer{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Value: value,
	}

	p.nextToken()
	return expr
}

func (p *Parser) parseFloat() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	// 将字符串转换为float64
	value, err := strconv.ParseFloat(p.curTok.Literal, 64)
	if err != nil {
		p.addError(fmt.Sprintf("第%d行第%d列: 无法解析浮点数: %s", p.curTok.Line, p.curTok.Column, p.curTok.Literal))
		return nil
	}

	expr := &ast.Float{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Value: value,
	}

	p.nextToken()
	return expr
}

func (p *Parser) parseString() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	expr := &ast.String{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Value: p.curTok.Literal,
	}

	p.nextToken()
	return expr
}

func (p *Parser) parseBoolean() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	expr := &ast.Boolean{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Value: p.curTok.Type == lexer.TokenTrue,
	}

	p.nextToken()
	return expr
}

func (p *Parser) parseGroupedExpression() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	p.expect(lexer.TokenLParen, "分组表达式开始")
	expr := p.parseExpression()
	p.expect(lexer.TokenRParen, "分组表达式结束")
	return expr
}

func (p *Parser) parseListLiteral() *ast.List {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	list := &ast.List{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
	}

	p.nextToken() // 跳过 [

	// 解析列表元素
	if !p.curTokenIs(lexer.TokenRBracket) {
		for {
			// 解析元素
			element := p.parseExpression()
			if element != nil {
				list.Elements = append(list.Elements, element)
			} else {
				// 元素解析失败
				p.addError("列表元素解析失败")
				return nil
			}

			// 检查是否有更多元素
			if p.curTokenIs(lexer.TokenComma) {
				p.nextToken() // 跳过逗号
				continue
			}

			break
		}
	}

	// 期望右括号
	if !p.expect(lexer.TokenRBracket, "列表字面量后期望是]") {
		return nil
	}

	return list
}

func (p *Parser) parseCallOrIndex() ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debug("parseCallOrIndex: 开始")

	// 先解析基本表达式
	expr := p.parsePrimary()
	if expr == nil {
		return nil
	}

	utils.Debugf("parseCallOrIndex: 基本表达式: %T(%v)", expr, expr)

	// 处理后续的调用、下标或链式调用
	return p.parsePostfix(expr)
}

func (p *Parser) parsePostfix(expr ast.Expression) ast.Expression {
	if !p.checkDepth() {
		return expr
	}

	p.enter()
	defer p.leave()

	utils.Debugf("parsePostfix: 开始，expr=%T(%v), curTok=%v", expr, expr, p.curTok)

	for {
		switch p.curTok.Type {
		case lexer.TokenLParen:
			// 函数调用：被调用者必须是标识符（或已解析出的调用）。
			// 字面量/表达式后紧跟 '('（如 5()、f()()）无法构成调用，必须报错并
			// 消费当前 '('；否则 parseCall 返回 nil 且 token 不前进，此处会无限循环。
			ident, ok := expr.(*ast.Identifier)
			if !ok {
				p.addError("函数调用必须是标识符，得到: %T", expr)
				p.nextToken() // 消费 '('，保证解析推进
				return nil
			}

			call := p.parseCall(ident)
			if call == nil {
				return nil
			}
			expr = call
			utils.Debugf("parsePostfix: 解析调用后，expr=%T(%v)", expr, expr)

		case lexer.TokenLBracket:
			// 下标表达式
			expr = p.parseIndex(expr)
			if expr == nil {
				return nil
			}

		case lexer.TokenDot:
			// 检查是否是数字字面量的一部分
			switch expr.(type) {
			case *ast.Integer, *ast.Float:
				// 数字后面不能跟点号进行链式调用
				return expr
			default:
				chain := p.parseChainCall(expr)
				if chain != nil {
					expr = chain
					utils.Debugf("parsePostfix: 解析链式调用后，expr=%T(%v)", expr, expr)
					continue
				} else {
					return expr
				}
			}
		case lexer.TokenInc, lexer.TokenDec:
			// 自增自减表达式
			expr = p.parsePostfixExpr(expr)
			if expr == nil {
				return nil
			}
		default:
			utils.Debugf("parsePostfix: 返回表达式: %T(%v)", expr, expr)
			return expr
		}
	}
}

func (p *Parser) parseCall(left ast.Expression) ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debugf("parseCall: 开始解析调用，left=%T(%v)", left, left)

	// 检查左边是否是标识符
	ident, ok := left.(*ast.Identifier)
	if !ok {
		p.addError("函数调用必须是标识符")
		return nil
	}

	utils.Debugf("parseCall: 函数名: %s", ident.Name)
	p.nextToken() // 跳过 (

	var args []ast.Expression

	// 解析参数列表
	if !p.curTokenIs(lexer.TokenRParen) {
		for {
			// 解析参数
			arg := p.parseExpression()
			utils.Debugf("parseCall: 解析参数: %v", arg)
			if arg != nil {
				args = append(args, arg)
			} else {
				// 参数解析失败
				break
			}

			// 检查是否有更多参数
			if p.curTokenIs(lexer.TokenComma) {
				p.nextToken() // 跳过逗号
				continue
			}

			break
		}
	}

	// 期望右括号
	if !p.expect(lexer.TokenRParen, "函数调用参数列表后") {
		return nil
	}

	return &ast.CallExpr{
		StartPos: ast.Position{
			Line:   ident.StartPos.Line,
			Column: ident.StartPos.Column,
		},
		Function: ident,
		Args:     args,
	}
}

func (p *Parser) parseIndex(left ast.Expression) ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debug("parseIndex: 开始解析下标，当前token:", p.curTok)

	// 跳过 [
	p.nextToken()
	utils.Debug("parseIndex: 跳过[后，当前token:", p.curTok)

	// 解析索引表达式
	index := p.parseExpression()
	if index == nil {
		p.addError(fmt.Sprintf("第%d行第%d列: 下标表达式解析失败", p.curTok.Line, p.curTok.Column))

		// 尝试恢复：跳过直到遇到 ] 或文件结束
		for p.curTok.Type != lexer.TokenRBracket && p.curTok.Type != lexer.TokenEOF {
			p.nextToken()
		}

		// 跳过 ]
		if p.curTokenIs(lexer.TokenRBracket) {
			p.nextToken()
		}

		return nil
	}

	utils.Debug("parseIndex: 索引表达式解析成功:", index)

	// 期望 ]
	if !p.curTokenIs(lexer.TokenRBracket) {
		p.addError(fmt.Sprintf("第%d行第%d列: 下标表达式后期望]，得到 %s", p.curTok.Line, p.curTok.Column, p.curTok.Type))

		// 尝试恢复：跳过直到遇到 ] 或文件结束
		for p.curTok.Type != lexer.TokenRBracket && p.curTok.Type != lexer.TokenEOF {
			p.nextToken()
		}

		// 跳过 ]
		if p.curTokenIs(lexer.TokenRBracket) {
			p.nextToken()
		}

		return nil
	}

	// 跳过 ]
	p.nextToken()

	return &ast.IndexExpr{
		StartPos: left.Pos(),
		Left:     left,
		Index:    index,
	}
}

func (p *Parser) parseDictLiteral() *ast.Dict {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	dict := &ast.Dict{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Pairs: make(map[ast.Expression]ast.Expression),
	}

	// 记录当前位置以便调试
	currentLine := p.curTok.Line
	currentColumn := p.curTok.Column

	// 跳过 {
	if !p.expect(lexer.TokenLBrace, "字典开始") {
		return nil
	}

	// 如果立即遇到 }，返回空字典
	if p.curTokenIs(lexer.TokenRBrace) {
		p.nextToken() // 跳过 }
		return dict
	}

	// 解析字典键值对
	for {
		// 调试：记录当前位置
		utils.Debugf("解析字典键，当前位置: 行=%d, 列=%d, token=%v, literal=%q",
			p.curTok.Line, p.curTok.Column, p.curTok.Type, p.curTok.Literal)

		// 解析键
		key := p.parseExpression()
		if key == nil {
			p.addError(fmt.Sprintf("第%d行第%d列: 字典键解析失败", p.curTok.Line, p.curTok.Column))
			return nil
		}

		// 检查键类型：不允许布尔值作为键
		switch key.String() {
		case "true:", "false:":
			p.addError(fmt.Sprintf("第%d行第%d列: 布尔值不能作为字典键", p.curTok.Line, p.curTok.Column))
			return nil
		}

		utils.Debugf("键解析成功: %v", key)

		// 期望冒号
		if !p.expect(lexer.TokenColon, "字典键后期望冒号") {
			p.addError(fmt.Sprintf("第%d行第%d列: 字典键后期望冒号，得到 %s", currentLine, currentColumn, p.curTok.Type))
			return nil
		}

		// 解析值
		value := p.parseExpression()
		if value == nil {
			p.addError(fmt.Sprintf("第%d行第%d列: 字典值解析失败", p.curTok.Line, p.curTok.Column))
			return nil
		}

		// 将键值对添加到字典
		dict.Pairs[key] = value

		// 检查是否有更多键值对
		if !p.curTokenIs(lexer.TokenComma) {
			break
		}

		// 跳过逗号
		p.nextToken()

		// 如果逗号后立即遇到 }，这是语法错误
		if p.curTokenIs(lexer.TokenRBrace) {
			p.addError(fmt.Sprintf("第%d行第%d列: 字典中多余的逗号", p.curTok.Line, p.curTok.Column))
			return nil
		}
	}

	// 期望右花括号
	if !p.expect(lexer.TokenRBrace, "字典字面量后") {
		return nil
	}

	return dict
}

func (p *Parser) parseChainCall(left ast.Expression) ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debug("parseChainCall 开始 ====> ")
	utils.Debugf("左边表达式: %T(%v)", left, left)
	utils.Debugf("当前token: %v", p.curTok)

	// 创建一个链式调用节点
	chain := &ast.ChainCallExpr{
		StartPos: left.Pos(),
		Calls:    make([]*ast.CallExpr, 0),
	}

	// 处理左边表达式
	if existingChain, ok := left.(*ast.ChainCallExpr); ok {
		// 如果左边已经是链式调用，复用它的调用列表
		chain.Calls = existingChain.Calls
		utils.Debugf("parseChainCall: 复用已有链式调用，包含 %d 个调用", len(chain.Calls))
	} else {
		// 左边不是链式调用
		firstCall := p.createFirstChainCall(left)
		if firstCall == nil {
			utils.Debug("parseChainCall: 无法创建第一个调用")
			return nil
		}
		chain.Calls = append(chain.Calls, firstCall)
		utils.Debugf("parseChainCall: 添加第一个调用: %s", firstCall.Function.Name)
	}

	// 当前token应该是点号（调用者应该已经确保）
	if !p.curTokenIs(lexer.TokenDot) {
		utils.Debugf("parseChainCall: 当前token不是点号: %v", p.curTok)
		// 但可能我们只有一个调用
		if len(chain.Calls) == 1 {
			if chain.Calls[0].Function.Name == "_value" {
				return chain.Calls[0].Args[0]
			}
			return chain.Calls[0]
		}
	}

	// 解析链式调用的每个部分
	for p.curTokenIs(lexer.TokenDot) {
		utils.Debug("parseChainCall: 处理点号")

		// 跳过当前点号
		p.nextToken()
		utils.Debugf("parseChainCall: 跳过了点号，当前token: %v", p.curTok)

		// 解析方法名
		if !p.curTokenIs(lexer.TokenIdent) {
			p.addError("期望方法名")
			return nil
		}

		methodName := p.curTok.Literal
		utils.Debugf("parseChainCall: 方法名: %s", methodName)

		// 创建方法标识符
		methodIdent := &ast.Identifier{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Name: methodName,
		}

		// 跳过方法名
		p.nextToken()

		// 检查是否有括号
		if !p.curTokenIs(lexer.TokenLParen) {
			p.addError("期望 '(' 开始方法调用")
			return nil
		}

		// 解析方法调用
		methodCall := p.parseCall(methodIdent)
		if methodCall == nil {
			utils.Debug("parseChainCall: 方法调用解析失败")
			return nil
		}

		// 添加到链中
		if callExpr, ok := methodCall.(*ast.CallExpr); ok {
			chain.Calls = append(chain.Calls, callExpr)
			utils.Debugf("parseChainCall: 添加方法调用: %s", callExpr.Function.Name)
		} else {
			p.addError("链式调用中的元素必须是函数调用")
			return nil
		}

		utils.Debugf("parseChainCall: 当前链有 %d 个调用", len(chain.Calls))
	}

	// 如果只有一个调用，直接返回它
	if len(chain.Calls) == 1 {
		utils.Debug("parseChainCall: 只有一个调用，直接返回")
		// 如果是虚拟调用，返回原始表达式
		if chain.Calls[0].Function.Name == "_value" {
			return chain.Calls[0].Args[0]
		}
		return chain.Calls[0]
	}

	utils.Debugf("parseChainCall: 返回链式调用，包含 %d 个调用", len(chain.Calls))
	return chain
}

// 创建链式调用的第一个调用
func (p *Parser) createFirstChainCall(expr ast.Expression) *ast.CallExpr {
	utils.Debugf("createFirstChainCall: expr=%T(%v)", expr, expr)

	switch v := expr.(type) {
	case *ast.CallExpr: // 已经是函数调用
		return v

	case *ast.Identifier: // 标识符（变量），创建虚拟调用
		return &ast.CallExpr{
			StartPos: v.Pos(),
			Function: &ast.Identifier{
				StartPos: v.Pos(),
				Name:     "_value",
			},
			Args: []ast.Expression{v},
		}

	case *ast.String, *ast.Integer, *ast.Float, *ast.Boolean: // 字面量，创建虚拟调用
		return &ast.CallExpr{
			StartPos: v.Pos(),
			Function: &ast.Identifier{
				StartPos: v.Pos(),
				Name:     "_value",
			},
			Args: []ast.Expression{v},
		}

	default: // 其他表达式，也创建虚拟调用
		return &ast.CallExpr{
			StartPos: v.Pos(),
			Function: &ast.Identifier{
				StartPos: v.Pos(),
				Name:     "_value",
			},
			Args: []ast.Expression{v},
		}
	}
}

// 解析方法调用
func (p *Parser) parseMethodCall(methodName string) ast.Expression {
	// 期望当前位置是左括号
	if !p.curTokenIs(lexer.TokenLParen) {
		p.addError("期望 '(' 开始方法调用")
		return nil
	}

	// 创建方法名标识符
	methodIdent := &ast.Identifier{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Name: methodName,
	}

	// 解析调用
	return p.parseCall(methodIdent)
}

// parseSwitchStatement 解析 switch 语句
func (p *Parser) parseSwitchStatement() *ast.SwitchStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.SwitchStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Cases: []*ast.CaseClause{},
	}

	p.expect(lexer.TokenSwitch, "switch语句")

	// 解析 switch 表达式
	stmt.Expr = p.parseExpression()
	if stmt.Expr == nil {
		return nil
	}

	// 跳过左大括号
	if !p.expect(lexer.TokenLBrace, "switch语句需要 {") {
		return nil
	}

	// 解析 case 和 default
	for !p.curTokenIs(lexer.TokenRBrace) && !p.curTokenIs(lexer.TokenEOF) {
		if p.curTokenIs(lexer.TokenCase) {
			caseClause := p.parseCaseClause()
			if caseClause == nil {
				// 即使解析失败也继续，尝试恢复
				utils.Debug("case子句解析失败")
				// 尝试跳过直到下一个 case, default 或 }
				p.skipToNextCaseOrDefault()
				continue
			}
			stmt.Cases = append(stmt.Cases, caseClause)
		} else if p.curTokenIs(lexer.TokenDefault) {
			if stmt.Default != nil {
				utils.Debug("switch语句只能有一个default子句")
				return nil
			}
			stmt.Default = p.parseDefaultClause()
			if stmt.Default == nil {
				// 即使解析失败也继续
				utils.Debug("default子句解析失败")
				p.skipToNextCaseOrDefault()
				continue
			}
		} else {
			// 遇到意外的 token，尝试跳过
			utils.Debug(fmt.Sprintf("在switch语句中期望 'case' 或 'default', 得到: %s", p.curTok.Literal))
			p.nextToken()
		}
	}

	// 跳过右大括号
	if !p.expect(lexer.TokenRBrace, "switch语句需要 }") {
		return nil
	}

	return stmt
}

// skipToNextCaseOrDefault 跳过 token 直到遇到 case, default 或 }
func (p *Parser) skipToNextCaseOrDefault() {
	for !p.curTokenIs(lexer.TokenCase) &&
		!p.curTokenIs(lexer.TokenDefault) &&
		!p.curTokenIs(lexer.TokenRBrace) &&
		!p.curTokenIs(lexer.TokenEOF) {
		p.nextToken()
	}
}

// parseCaseClause 解析 case 子句
func (p *Parser) parseCaseClause() *ast.CaseClause {
	caseClause := &ast.CaseClause{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Values: []ast.Expression{},
	}

	p.expect(lexer.TokenCase, "case子句")

	// 解析第一个值
	firstValue := p.parseExpression()
	if firstValue == nil {
		return nil
	}
	caseClause.Values = append(caseClause.Values, firstValue)

	// 解析逗号分隔的其他值
	for p.curTokenIs(lexer.TokenComma) {
		p.nextToken() // 跳过逗号
		value := p.parseExpression()
		if value == nil {
			return nil
		}
		caseClause.Values = append(caseClause.Values, value)
	}

	// 期待冒号
	if !p.expect(lexer.TokenColon, "case子句需要 :") {
		return nil
	}

	// 解析 case 块
	caseClause.Body = p.parseStatementBlock()
	if caseClause.Body == nil {
		// 创建空块而不是返回 nil
		caseClause.Body = &ast.BlockStmt{
			Stmts: []ast.Statement{},
		}
	}

	return caseClause
}

// parseStatementBlock 解析语句块（没有大括号）
func (p *Parser) parseStatementBlock() *ast.BlockStmt {
	block := &ast.BlockStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Stmts: []ast.Statement{},
	}

	// 解析语句直到遇到 case, default, } 或遇到与起始行相同缩进的 token
	for !p.curTokenIs(lexer.TokenCase) &&
		!p.curTokenIs(lexer.TokenDefault) &&
		!p.curTokenIs(lexer.TokenRBrace) &&
		!p.curTokenIs(lexer.TokenEOF) {

		// 检查是否应该结束（遇到 switch 块结束）
		if p.curTokenIs(lexer.TokenEOF) {
			break
		}

		// 尝试解析一个语句
		stmt := p.parseStatement()
		if stmt == nil {
			// 如果解析失败，可能遇到了不期望的 token
			// 跳过它并继续
			p.nextToken()
			continue
		}

		block.Stmts = append(block.Stmts, stmt)

		// 如果语句是 return, break, continue 等控制流语句，可能后面就没有了
		switch stmt.(type) {
		case *ast.ReturnStmt, *ast.BreakStmt, *ast.ContinueStmt:
			// 控制流语句通常是块的结束
			return block
		}
	}

	return block
}

// parseDefaultClause 解析 default 子句
func (p *Parser) parseDefaultClause() *ast.BlockStmt {
	p.expect(lexer.TokenDefault, "default子句")

	// 期待冒号
	if !p.expect(lexer.TokenColon, "default子句需要 :") {
		return nil
	}

	// 解析 default 块
	block := p.parseStatementBlock()
	if block == nil {
		// 创建空块而不是返回 nil
		block = &ast.BlockStmt{
			Stmts: []ast.Statement{},
		}
	}

	return block
}

// 添加parsePostfixExpr函数
func (p *Parser) parsePostfixExpr(left ast.Expression) ast.Expression {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debugf("parsePostfixExpr: 开始解析，left=%T(%v), op=%s", left, left, p.curTok.Literal)

	// 保存操作符
	op := p.curTok.Literal
	opLine := p.curTok.Line
	opColumn := p.curTok.Column

	// 跳过操作符
	p.nextToken()

	// 检查左边表达式是否有效
	switch left.(type) {
	case *ast.Identifier, *ast.IndexExpr:
		// 变量或下标表达式是有效的
		return &ast.PostfixExpr{
			StartPos: ast.Position{
				Line:   opLine,
				Column: opColumn,
			},
			Left: left,
			Op:   op,
		}
	case *ast.Integer, *ast.Float:
		// 数字字面量不允许自增自减
		p.addError(fmt.Sprintf("第%d行第%d列: 自增自减操作不能用于数字字面量", opLine, opColumn))
		return nil
	default:
		p.addError(fmt.Sprintf("第%d行第%d列: 自增自减操作只支持变量、下标表达式或数字字面量，得到: %T", opLine, opColumn, left))
		return nil
	}
}

// parseForInStatement 解析 for...in 语句
func (p *Parser) parseForInStatement() *ast.ForInStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debugf("parseForInStatement: 开始，当前token = %v", p.curTok)

	stmt := &ast.ForInStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		VarNames: []*ast.Identifier{},
	}

	// 跳过 for
	p.expect(lexer.TokenFor, "for...in语句开始")
	utils.Debugf("parseForInStatement: 跳过for后，当前token = %v", p.curTok)

	// 解析第一个变量名
	if !p.curTokenIs(lexer.TokenIdent) {
		p.addError(fmt.Sprintf("第%d行第%d列: 期望标识符作为循环变量，得到: %s", p.curTok.Line, p.curTok.Column, p.curTok.Type))
		return nil
	}

	// 添加第一个变量
	stmt.VarNames = append(stmt.VarNames, &ast.Identifier{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Name: p.curTok.Literal,
	})

	utils.Debugf("parseForInStatement: 第一个变量名 = %s", p.curTok.Literal)
	p.nextToken() // 跳过第一个变量名
	utils.Debugf("parseForInStatement: 跳过第一个变量名后，当前token = %v", p.curTok)

	// 检查是否有第二个变量（逗号分隔）
	if p.curTokenIs(lexer.TokenComma) {
		p.nextToken() // 跳过逗号
		utils.Debugf("parseForInStatement: 跳过逗号后，当前token = %v", p.curTok)

		if !p.curTokenIs(lexer.TokenIdent) {
			p.addError(fmt.Sprintf("第%d行第%d列: 期望第二个标识符作为循环变量，得到: %s", p.curTok.Line, p.curTok.Column, p.curTok.Type))
			return nil
		}

		// 添加第二个变量
		stmt.VarNames = append(stmt.VarNames, &ast.Identifier{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Name: p.curTok.Literal,
		})

		utils.Debugf("parseForInStatement: 第二个变量名 = %s", p.curTok.Literal)
		p.nextToken() // 跳过第二个变量名
		utils.Debugf("parseForInStatement: 跳过第二个变量名后，当前token = %v", p.curTok)
	}

	// 期望 in
	if !p.curTokenIs(lexer.TokenIn) {
		p.addError(fmt.Sprintf("第%d行第%d列: for...in语句需要'in'关键字，得到: %s (字面量: %s)",
			p.curTok.Line, p.curTok.Column, p.curTok.Type, p.curTok.Literal))
		return nil
	}

	p.nextToken() // 跳过 in
	utils.Debugf("parseForInStatement: 跳过in后，当前token = %v", p.curTok)

	// 解析容器表达式
	stmt.Container = p.parseExpression()
	if stmt.Container == nil {
		p.addError(fmt.Sprintf("第%d行第%d列: for...in语句需要容器表达式", p.curTok.Line, p.curTok.Column))
		return nil
	}

	utils.Debugf("parseForInStatement: 容器表达式 = %v", stmt.Container)
	utils.Debugf("parseForInStatement: 解析容器后，当前token = %v", p.curTok)

	// 解析循环体
	stmt.Body = p.parseBlockStatement()
	if stmt.Body == nil {
		p.addError(fmt.Sprintf("第%d行第%d列: for...in语句需要循环体", p.curTok.Line, p.curTok.Column))
		return nil
	}

	utils.Debugf("parseForInStatement: 解析成功，变量数 = %d", len(stmt.VarNames))
	return stmt
}

// parseWhileInStatement 解析 while...in 语句
func (p *Parser) parseWhileInStatement() *ast.WhileInStmt {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	stmt := &ast.WhileInStmt{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		VarNames: []*ast.Identifier{},
	}

	// 跳过 while
	p.expect(lexer.TokenWhile, "while...in语句开始")

	// 解析第一个变量名
	if !p.curTokenIs(lexer.TokenIdent) {
		p.addError(fmt.Sprintf("第%d行第%d列: 期望标识符作为循环变量，得到: %s", p.curTok.Line, p.curTok.Column, p.curTok.Type))
		return nil
	}

	// 添加第一个变量
	stmt.VarNames = append(stmt.VarNames, &ast.Identifier{
		StartPos: ast.Position{
			Line:   p.curTok.Line,
			Column: p.curTok.Column,
		},
		Name: p.curTok.Literal,
	})

	p.nextToken() // 跳过第一个变量名

	// 检查是否有第二个变量（逗号分隔）
	if p.curTokenIs(lexer.TokenComma) {
		p.nextToken() // 跳过逗号

		if !p.curTokenIs(lexer.TokenIdent) {
			p.addError(fmt.Sprintf("第%d行第%d列: 期望第二个标识符作为循环变量，得到: %s", p.curTok.Line, p.curTok.Column, p.curTok.Type))
			return nil
		}

		// 添加第二个变量
		stmt.VarNames = append(stmt.VarNames, &ast.Identifier{
			StartPos: ast.Position{
				Line:   p.curTok.Line,
				Column: p.curTok.Column,
			},
			Name: p.curTok.Literal,
		})

		p.nextToken() // 跳过第二个变量名
	}

	// 期望 in
	if !p.curTokenIs(lexer.TokenIn) {
		p.addError(fmt.Sprintf("第%d行第%d列: while...in语句需要'in'关键字，得到: %s", p.curTok.Line, p.curTok.Column, p.curTok.Type))
		return nil
	}

	p.nextToken() // 跳过 in

	// 解析容器表达式
	stmt.Container = p.parseExpression()
	if stmt.Container == nil {
		p.addError(fmt.Sprintf("第%d行第%d列: while...in语句需要容器表达式", p.curTok.Line, p.curTok.Column))
		return nil
	}

	// 解析循环体
	stmt.Body = p.parseBlockStatement()
	if stmt.Body == nil {
		p.addError(fmt.Sprintf("第%d行第%d列: while...in语句需要循环体", p.curTok.Line, p.curTok.Column))
		return nil
	}

	return stmt
}

// parseForOrForIn 解析 for 或 for...in 语句
func (p *Parser) parseForOrForIn() ast.Statement {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debugf("parseForOrForIn: 开始，当前token = %v", p.curTok)

	// 保存当前位置
	savedLexer := *p.lexer
	savedCurTok := p.curTok
	savedDepth := p.depth

	// 1. 跳过 for
	p.nextToken()

	// 2. 尝试解析 for...in 模式
	isForIn := false
	tokenCount := 0
	maxTokens := 5 // 最多向前看5个token

	for tokenCount < maxTokens && !p.curTokenIs(lexer.TokenEOF) {
		tokenCount++

		utils.Debugf("parseForOrForIn: 检查token[%d] = %v", tokenCount, p.curTok)

		// 检查是否遇到 in
		if p.curTokenIs(lexer.TokenIn) {
			isForIn = true
			utils.Debug("parseForOrForIn: 发现 in 关键字，是 for...in 语句")
			break
		}

		// 检查是否遇到 {，说明是普通 for 循环
		if p.curTokenIs(lexer.TokenLBrace) {
			utils.Debug("parseForOrForIn: 发现 {，是普通 for 循环")
			break
		}

		// 检查是否遇到 ;，说明是普通 for 循环
		if p.curTokenIs(lexer.TokenSemicolon) {
			utils.Debug("parseForOrForIn: 发现 ;，是普通 for 循环")
			break
		}

		// 继续读取下一个token
		p.nextToken()
	}

	// 3. 恢复状态
	*p.lexer = savedLexer
	p.curTok = savedCurTok
	p.depth = savedDepth

	// 4. 根据检测结果调用相应的解析函数
	if isForIn {
		utils.Debug("parseForOrForIn: 调用 parseForInStatement")
		return p.parseForInStatement()
	} else {
		utils.Debug("parseForOrForIn: 调用 parseForStatement")
		return p.parseForStatement()
	}
}

// parseWhileOrWhileIn 解析 while 或 while...in 语句
func (p *Parser) parseWhileOrWhileIn() ast.Statement {
	if !p.checkDepth() {
		return nil
	}

	p.enter()
	defer p.leave()

	utils.Debugf("parseWhileOrWhileIn: 开始，当前token = %v", p.curTok)

	// 保存当前位置
	savedLexer := *p.lexer
	savedCurTok := p.curTok
	savedDepth := p.depth

	// 1. 跳过 while
	p.nextToken()

	// 2. 尝试解析 while...in 模式
	isWhileIn := false
	tokenCount := 0
	maxTokens := 5 // 最多向前看5个token

	for tokenCount < maxTokens && !p.curTokenIs(lexer.TokenEOF) {
		tokenCount++

		utils.Debugf("parseWhileOrWhileIn: 检查token[%d] = %v", tokenCount, p.curTok)

		// 检查是否遇到 in
		if p.curTokenIs(lexer.TokenIn) {
			isWhileIn = true
			utils.Debug("parseWhileOrWhileIn: 发现 in 关键字，是 while...in 语句")
			break
		}

		// 检查是否遇到 {，说明是普通 while 循环
		if p.curTokenIs(lexer.TokenLBrace) {
			utils.Debug("parseWhileOrWhileIn: 发现 {，是普通 while 循环")
			break
		}

		// 继续读取下一个token
		p.nextToken()
	}

	// 3. 恢复状态
	*p.lexer = savedLexer
	p.curTok = savedCurTok
	p.depth = savedDepth

	// 4. 根据检测结果调用相应的解析函数
	if isWhileIn {
		utils.Debug("parseWhileOrWhileIn: 调用 parseWhileInStatement")
		return p.parseWhileInStatement()
	} else {
		utils.Debug("parseWhileOrWhileIn: 调用 parseWhileStatement")
		return p.parseWhileStatement()
	}
}
