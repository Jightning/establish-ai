package expr

import (
	"fmt"
	"unicode"
)

// ParseError describes a malformed condition: the byte offset where the
// problem was found and what the parser expected instead.
type ParseError struct {
	Offset int
	Msg    string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("expr: at offset %d: %s", e.Offset, e.Msg)
}

// Parse parses a condition. Empty/whitespace-only input returns (nil, nil),
// meaning "always true". Parse never panics: every malformed input returns
// a *ParseError.
func Parse(src string) (Node, error) {
	if isBlank(src) {
		return nil, nil
	}

	toks, err := lex(src)
	if err != nil {
		return nil, err
	}

	p := &parser{toks: toks}
	n, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if !p.at(TokenEOF) {
		return nil, p.errorf("unexpected %s", p.describe(p.cur()))
	}
	return n, nil
}

func isBlank(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// parser is a recursive-descent parser over a fixed token slice, implementing
// exactly the grammar in docs/architecture.md §4.2:
//
//	expr       := or
//	or         := and ( "or" and )*
//	and        := unary ( "and" unary )*
//	unary      := "not" unary | primary
//	primary    := "(" expr ")" | membership | comparison
//	membership := STRING "in" IDENT
//	comparison := IDENT ( ">=" | "<=" | ">" | "<" | "==" | "!=" ) NUMBER
//	            | IDENT ( "==" | "!=" ) STRING
//	            | IDENT
type parser struct {
	toks []Token
	pos  int
}

func (p *parser) cur() Token { return p.toks[p.pos] }

func (p *parser) at(k TokenKind) bool { return p.cur().Kind == k }

// advance returns the current token and moves forward, except past EOF
// which is sticky so callers can never read out of bounds.
func (p *parser) advance() Token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *parser) errorf(format string, args ...any) error {
	return &ParseError{Offset: p.cur().Pos, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) describe(t Token) string {
	if t.Kind == TokenEOF {
		return "end of input"
	}
	return fmt.Sprintf("%q", t.Text)
}

// expr := or
func (p *parser) parseExpr() (Node, error) {
	return p.parseOr()
}

// or := and ( "or" and )*
func (p *parser) parseOr() (Node, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.at(TokenOr) {
		p.advance()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &Or{X: left, Y: right}
	}
	return left, nil
}

// and := unary ( "and" unary )*
func (p *parser) parseAnd() (Node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.at(TokenAnd) {
		p.advance()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &And{X: left, Y: right}
	}
	return left, nil
}

// unary := "not" unary | primary
func (p *parser) parseUnary() (Node, error) {
	if p.at(TokenNot) {
		p.advance()
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Not{X: x}, nil
	}
	return p.parsePrimary()
}

// primary := "(" expr ")" | membership | comparison
func (p *parser) parsePrimary() (Node, error) {
	if p.at(TokenString) {
		return p.parseMembership()
	}
	if p.at(TokenLParen) {
		p.advance()
		n, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if !p.at(TokenRParen) {
			return nil, p.errorf("expected \")\", got %s", p.describe(p.cur()))
		}
		p.advance()
		return n, nil
	}
	return p.parseComparison()
}

// membership := STRING "in" IDENT
func (p *parser) parseMembership() (Node, error) {
	value := p.advance()

	if !p.at(TokenIn) {
		return nil, p.errorf("expected \"in\" after string literal, got %s", p.describe(p.cur()))
	}
	p.advance()

	if !p.at(TokenIdent) {
		return nil, p.errorf("expected identifier after \"in\", got %s", p.describe(p.cur()))
	}
	ident := p.advance()

	return &Membership{Value: value.Text, Ident: ident.Text}, nil
}

// comparison := IDENT relop NUMBER | IDENT ( "==" | "!=" ) STRING | IDENT
//
// A bare identifier is a bool choice. It is accepted here and type-checked at
// registry load, where the axis and choice sets are known.
func (p *parser) parseComparison() (Node, error) {
	if !p.at(TokenIdent) {
		return nil, p.errorf("expected identifier, got %s", p.describe(p.cur()))
	}
	ident := p.advance()

	op, ok := compareOp(p.cur().Kind)
	if !ok {
		return &BoolRef{Ident: ident.Text}, nil
	}
	p.advance()

	switch {
	case p.at(TokenNumber):
		return &Comparison{Ident: ident.Text, Op: op, Value: p.advance().Num}, nil

	case p.at(TokenString):
		if op != OpEQ && op != OpNE {
			return nil, p.errorf("only == and != may compare against a string")
		}
		return &StringCompare{Ident: ident.Text, Op: op, Value: p.advance().Text}, nil

	default:
		return nil, p.errorf("expected number or string, got %s", p.describe(p.cur()))
	}
}

// compareOp maps a token kind to its operator, reporting whether the token is
// a comparison operator at all.
func compareOp(k TokenKind) (CompareOp, bool) {
	switch k {
	case TokenGE:
		return OpGE, true
	case TokenLE:
		return OpLE, true
	case TokenGT:
		return OpGT, true
	case TokenLT:
		return OpLT, true
	case TokenEQ:
		return OpEQ, true
	case TokenNE:
		return OpNE, true
	default:
		return 0, false
	}
}
