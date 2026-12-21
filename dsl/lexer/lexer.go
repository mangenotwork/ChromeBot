package lexer

/*

词法分析

*/

import (
	"ChromeBot/utils"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TokenType 令牌类型
type TokenType int

const (
	TokenIllegal TokenType = iota
	TokenEOF

	// 标识符和字面量

	TokenIdent
	TokenInt
	TokenFloat
	TokenString
	TokenBool

	// 运算符

	TokenAssign   // =
	TokenPlus     // +
	TokenMinus    // -
	TokenAsterisk // *
	TokenSlash    // /
	TokenMod      // %
	TokenEQ       // ==
	TokenNE       // !=
	TokenLT       // <
	TokenLE       // <=
	TokenGT       // >
	TokenGE       // >=
	TokenAnd      // &&
	TokenOr       // ||
	TokenNot      // !
	TokenInc      // ++
	TokenDec      // --

	// 分隔符

	TokenComma     // ,
	TokenSemicolon // ;
	TokenColon     // :
	TokenLParen    // (
	TokenRParen    // )
	TokenLBrace    // {
	TokenRBrace    // }
	TokenLBracket  // [
	TokenRBracket  // ]
	TokenDot       // .

	// 关键字

	TokenVar      // var
	TokenIf       // if
	TokenElse     // else
	TokenElif     // elif
	TokenSwitch   // switch
	TokenCase     // case
	TokenDefault  // default
	TokenWhile    // while
	TokenReturn   // return
	TokenTrue     // true
	TokenFalse    // false
	TokenBreak    // break
	TokenContinue // continue
	TokenFor      // for
	TokenIn       // in

	// 交互的关键字

	TokenChrome // chrome
	TokenHttp   // http
	TokenHost   // host
)

var tokenTypeStrings = map[TokenType]string{
	TokenIllegal:   "ILLEGAL",
	TokenEOF:       "EOF",
	TokenIdent:     "IDENT",
	TokenInt:       "INT",
	TokenFloat:     "FLOAT",
	TokenString:    "STRING",
	TokenBool:      "BOOL",
	TokenAssign:    "=",
	TokenPlus:      "+",
	TokenMinus:     "-",
	TokenAsterisk:  "*",
	TokenSlash:     "/",
	TokenMod:       "%",
	TokenInc:       "++",
	TokenDec:       "--",
	TokenEQ:        "==",
	TokenNE:        "!=",
	TokenLT:        "<",
	TokenLE:        "<=",
	TokenGT:        ">",
	TokenGE:        ">=",
	TokenAnd:       "&&",
	TokenOr:        "||",
	TokenNot:       "!",
	TokenComma:     ",",
	TokenSemicolon: ";",
	TokenColon:     ":",
	TokenLParen:    "(",
	TokenRParen:    ")",
	TokenLBrace:    "{",
	TokenRBrace:    "}",
	TokenLBracket:  "[",
	TokenRBracket:  "]",
	TokenDot:       ".",
	TokenVar:       "var",
	TokenIf:        "if",
	TokenElse:      "else",
	TokenElif:      "elif",
	TokenSwitch:    "switch",
	TokenCase:      "case",
	TokenDefault:   "default",
	TokenWhile:     "while",
	TokenReturn:    "return",
	TokenTrue:      "true",
	TokenFalse:     "false",
	TokenBreak:     "break",
	TokenContinue:  "continue",
	TokenFor:       "for",
	TokenIn:        "in",
	TokenChrome:    "chrome",
	TokenHttp:      "http",
	TokenHost:      "host",
}

func (t TokenType) String() string {
	if s, ok := tokenTypeStrings[t]; ok {
		return s
	}
	return "UNKNOWN"
}

// Token 令牌
type Token struct {
	Type    TokenType
	Literal string
	Line    int
	Column  int
}

// Lexer 词法分析器
type Lexer struct {
	input        string
	position     int
	readPosition int
	ch           rune
	line         int
	column       int
}

// New 创建词法分析器
func New(input string) *Lexer {
	l := &Lexer{
		input:  input,
		line:   1,
		column: 0,
	}
	l.readChar()
	return l
}

// readChar 按 UTF-8 解码读取下一个字符（rune）。
// position/readPosition 均为字节偏移：position 是当前 rune 的起始字节，
// readPosition 是下一个 rune 的起始字节，因此多字节字符不会被拆成单字节。
func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0
		l.position = len(l.input)
		l.column++
		return
	}

	r, width := utf8.DecodeRuneInString(l.input[l.readPosition:])
	l.ch = r
	l.position = l.readPosition
	l.readPosition += width
	l.column++

	if l.ch == '\n' {
		l.line++
		l.column = 0
	}
}

func (l *Lexer) peekChar() rune {
	if l.readPosition >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.readPosition:])
	return r
}

// NextToken 获取下一个令牌
func (l *Lexer) NextToken() Token {
	var tok Token

	l.skipWhitespace()

	tok.Line = l.line
	tok.Column = l.column

	utils.Debug("NextToken -> ", string(l.ch))

	switch l.ch {
	case '=':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = TokenEQ
			tok.Literal = "=="
		} else {
			tok.Type = TokenAssign
			tok.Literal = string(l.ch)
		}
	case '+':
		if l.peekChar() == '+' {
			l.readChar()
			tok.Type = TokenInc
			tok.Literal = "++"
		} else {
			tok.Type = TokenPlus
			tok.Literal = string(l.ch)
		}
	case '-':
		if l.peekChar() == '-' {
			l.readChar()
			tok.Type = TokenDec
			tok.Literal = "--"
		} else {
			tok.Type = TokenMinus
			tok.Literal = string(l.ch)
		}
	case '*':
		tok.Type = TokenAsterisk
		tok.Literal = string(l.ch)
	case '/':
		if l.peekChar() == '/' {
			l.skipComment()
			return l.NextToken()
		}
		tok.Type = TokenSlash
		tok.Literal = string(l.ch)
	case '#':
		l.skipComment()
		return l.NextToken()
	case '%':
		tok.Type = TokenMod
		tok.Literal = string(l.ch)
	case '!':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = TokenNE
			tok.Literal = "!="
		} else {
			tok.Type = TokenNot
			tok.Literal = string(l.ch)
		}
	case '<':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = TokenLE
			tok.Literal = "<="
		} else {
			tok.Type = TokenLT
			tok.Literal = string(l.ch)
		}
	case '>':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = TokenGE
			tok.Literal = ">="
		} else {
			tok.Type = TokenGT
			tok.Literal = string(l.ch)
		}
	case '&':
		if l.peekChar() == '&' {
			l.readChar()
			tok.Type = TokenAnd
			tok.Literal = "&&"
		} else {
			tok.Type = TokenIllegal
			tok.Literal = string(l.ch)
		}
	case '|':
		if l.peekChar() == '|' {
			l.readChar()
			tok.Type = TokenOr
			tok.Literal = "||"
		} else {
			tok.Type = TokenIllegal
			tok.Literal = string(l.ch)
		}
	case ',':
		tok.Type = TokenComma
		tok.Literal = string(l.ch)
	case ';':
		tok.Type = TokenSemicolon
		tok.Literal = string(l.ch)
	case ':':
		tok.Type = TokenColon
		tok.Literal = string(l.ch)
	case '(':
		tok.Type = TokenLParen
		tok.Literal = string(l.ch)
	case ')':
		tok.Type = TokenRParen
		tok.Literal = string(l.ch)
	case '{':
		tok.Type = TokenLBrace
		tok.Literal = string(l.ch)
	case '}':
		tok.Type = TokenRBrace
		tok.Literal = string(l.ch)
	case '[':
		tok.Type = TokenLBracket
		tok.Literal = string(l.ch)
	case ']':
		tok.Type = TokenRBracket
		tok.Literal = string(l.ch)
	case '"', '\'', '`':
		tok.Type = TokenString
		tok.Literal = l.readString()
	case '.':
		// 检查是否是浮点数的一部分
		if isDigit(l.ch) || (l.ch == '.' && isDigit(l.peekChar())) {
			// 读取数字，可能是整数或浮点数
			number := l.readNumber()
			// 检查是否包含小数点
			if strings.Contains(number, ".") {
				tok.Type = TokenFloat
				tok.Literal = number
			} else {
				tok.Type = TokenInt
				tok.Literal = number
			}
		} else {
			// 这是链式调用操作符
			tok.Type = TokenDot
			tok.Literal = string(l.ch)
		}
	case 0:
		tok.Type = TokenEOF
		tok.Literal = ""
	default:
		if isLetter(l.ch) {
			tok.Literal = l.readIdentifier()
			tok.Type = l.lookupIdent(tok.Literal)
			return tok
		} else if isDigit(l.ch) {
			tok.Type = TokenInt
			tok.Literal = l.readNumber()
			return tok
		} else {
			tok.Type = TokenIllegal
			tok.Literal = string(l.ch)
		}
	}

	l.readChar()
	return tok
}

func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

func (l *Lexer) skipComment() {
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
	l.readChar() // 跳过换行符
}

// readIdentifier 读取标识符：Unicode 字母、数字与下划线组成的连续字符。
// 标识符由 rune 组成（中文等 Unicode 字母可作标识符），引号等其它字符直接终止标识符。
func (l *Lexer) readIdentifier() string {
	position := l.position

	for isLetter(l.ch) || isDigit(l.ch) || l.ch == '_' {
		l.readChar()
	}

	return l.input[position:l.position]
}

func (l *Lexer) readNumber() string {
	position := l.position
	for isDigit(l.ch) {
		l.readChar()
	}

	// 检查是否有小数点
	if l.ch == '.' {
		// 读取小数点
		l.readChar()
		// 读取小数部分
		for isDigit(l.ch) {
			l.readChar()
		}
		return l.input[position:l.position]
	}

	// 读取整数部分
	for isDigit(l.ch) {
		l.readChar()
	}

	// 检查是否有小数点
	if l.ch == '.' && isDigit(l.peekChar()) {
		// 读取小数点
		l.readChar()
		// 读取小数部分
		for isDigit(l.ch) {
			l.readChar()
		}
	}

	return l.input[position:l.position]
}

func (l *Lexer) readFloat() string {
	position := l.position

	// 如果以小数点开头，添加前导0
	if l.ch == '.' {
		l.readChar()
	}

	// 读取小数部分
	for isDigit(l.ch) {
		l.readChar()
	}

	number := l.input[position:l.position]
	// 如果以小数点开头，添加前导0
	if number[0] == '.' {
		number = "0" + number
	}

	return number
}

// readString 读取字符串字面量。只有与起始引号相同类型的引号才结束字符串，
// 因此双引号串里的单引号（如 "it's"）不会被当作结束符；反斜杠转义统一跳过。
func (l *Lexer) readString() string {
	quote := l.ch              // 记住起始引号：' " 或 `
	position := l.position + 1 // 跳过开始的引号

	for {
		l.readChar()

		if l.ch == 0 {
			// 文件结束（未闭合字符串）
			break
		}

		if l.ch == quote {
			break
		}

		if l.ch == '\\' {
			// 跳过转义符和它后面的字符（包含转义后的引号）
			l.readChar()
			if l.ch == 0 {
				break
			}
			continue
		}
	}

	if l.ch == quote {
		// 正常结束，有右引号
		return unescapeString(l.input[position:l.position])
	}

	// 字符串没有正确结束
	return l.input[position:l.position]
}

func unescapeString(s string) string {
	var result strings.Builder
	result.Grow(len(s))

	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) {
			i++ // 跳过反斜杠

			// 只处理这些特定的转义序列
			switch s[i] {
			case '\\':
				result.WriteByte('\\')
			case '"':
				result.WriteByte('"')
			case '\'':
				result.WriteByte('\'')
			case '`':
				result.WriteByte('`')
			case 'n':
				result.WriteByte('\n')
			case 't':
				result.WriteByte('\t')
			case 'r':
				result.WriteByte('\r')
			case '0':
				result.WriteByte('\x00')
			default:
				// 非转义序列：原样写回反斜杠和字符
				result.WriteByte('\\')
				result.WriteByte(s[i])
			}

		} else {
			result.WriteByte(s[i])

		}
		i++
	}

	return result.String()
}

func (l *Lexer) lookupIdent(ident string) TokenType {
	switch ident {
	case "var":
		return TokenVar
	case "if":
		return TokenIf
	case "else":
		return TokenElse
	case "elif":
		return TokenElif
	case "switch": // 新增
		return TokenSwitch
	case "case": // 新增
		return TokenCase
	case "default": // 新增
		return TokenDefault
	case "while":
		return TokenWhile
	case "return":
		return TokenReturn
	case "true":
		return TokenTrue
	case "false":
		return TokenFalse
	case "break":
		return TokenBreak
	case "continue":
		return TokenContinue
	case "for":
		return TokenFor
	case "in":
		return TokenIn
	case "chrome":
		return TokenChrome
	case "http":
		return TokenHttp
	case "host":
		return TokenHost
	default:
		return TokenIdent
	}
}

func isLetter(ch rune) bool {
	return unicode.IsLetter(ch) || ch == '_'
}

func isDigit(ch rune) bool {
	return unicode.IsDigit(ch)
}
