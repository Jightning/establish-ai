package expr

import (
	"fmt"
	"strconv"
)

// lex converts source text into a token stream, terminated by a TokenEOF.
// It never panics: every malformed byte sequence is reported as a *ParseError.
func lex(src string) ([]Token, error) {
	var toks []Token
	i := 0
	n := len(src)

	for i < n {
		c := src[i]

		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++

		case c == '(':
			toks = append(toks, Token{Kind: TokenLParen, Text: "(", Pos: i})
			i++

		case c == ')':
			toks = append(toks, Token{Kind: TokenRParen, Text: ")", Pos: i})
			i++

		case c == '>':
			if i+1 < n && src[i+1] == '=' {
				toks = append(toks, Token{Kind: TokenGE, Text: ">=", Pos: i})
				i += 2
			} else {
				toks = append(toks, Token{Kind: TokenGT, Text: ">", Pos: i})
				i++
			}

		case c == '<':
			if i+1 < n && src[i+1] == '=' {
				toks = append(toks, Token{Kind: TokenLE, Text: "<=", Pos: i})
				i += 2
			} else {
				toks = append(toks, Token{Kind: TokenLT, Text: "<", Pos: i})
				i++
			}

		case c == '=':
			if i+1 < n && src[i+1] == '=' {
				toks = append(toks, Token{Kind: TokenEQ, Text: "==", Pos: i})
				i += 2
			} else {
				return nil, &ParseError{Offset: i, Msg: fmt.Sprintf("unexpected character %q", string(c))}
			}

		case c == '!':
			if i+1 < n && src[i+1] == '=' {
				toks = append(toks, Token{Kind: TokenNE, Text: "!=", Pos: i})
				i += 2
			} else {
				return nil, &ParseError{Offset: i, Msg: fmt.Sprintf("unexpected character %q", string(c))}
			}

		case c == '"':
			start := i
			i++
			for i < n && src[i] != '"' {
				if src[i] == '\n' {
					return nil, &ParseError{Offset: start, Msg: "string literal is not closed before end of line"}
				}
				i++
			}
			if i >= n {
				return nil, &ParseError{Offset: start, Msg: "string literal is not closed"}
			}
			text := src[start+1 : i]
			i++
			toks = append(toks, Token{Kind: TokenString, Text: text, Pos: start})

		case c >= '0' && c <= '9':
			start := i
			for i < n && src[i] >= '0' && src[i] <= '9' {
				i++
			}
			text := src[start:i]
			val, err := strconv.Atoi(text)
			if err != nil || val < 0 {
				return nil, &ParseError{Offset: start, Msg: fmt.Sprintf("number %q is out of range", text)}
			}
			toks = append(toks, Token{Kind: TokenNumber, Text: text, Num: val, Pos: start})

		case isIdentStart(c):
			start := i
			for i < n && isIdentCont(src[i]) {
				i++
			}
			text := src[start:i]
			toks = append(toks, Token{Kind: keywordOrIdent(text), Text: text, Pos: start})

		default:
			return nil, &ParseError{Offset: i, Msg: fmt.Sprintf("unexpected character %q", string(c))}
		}
	}

	toks = append(toks, Token{Kind: TokenEOF, Text: "", Pos: n})
	return toks, nil
}

// keywordOrIdent classifies a scanned identifier-shaped word. The keywords
// lex as themselves and never as TokenIdent, so no axis or choice may be
// named after one.
func keywordOrIdent(text string) TokenKind {
	switch text {
	case "and":
		return TokenAnd
	case "or":
		return TokenOr
	case "not":
		return TokenNot
	case "in":
		return TokenIn
	default:
		return TokenIdent
	}
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentCont(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9') || c == '-'
}
