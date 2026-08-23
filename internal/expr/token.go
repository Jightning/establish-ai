package expr

// TokenKind identifies the lexical category of a Token.
type TokenKind int

const (
	TokenEOF TokenKind = iota
	TokenIdent
	TokenNumber
	TokenAnd
	TokenOr
	TokenNot
	TokenLParen
	TokenRParen
	TokenGE
	TokenLE
	TokenGT
	TokenLT
	TokenEQ
	TokenNE
	TokenString
	TokenIn
)

// Token is one lexical unit produced by the lexer.
type Token struct {
	Kind TokenKind
	Text string // literal source text (ident name, number digits, operator symbol)
	Num  int    // parsed value, valid only when Kind == TokenNumber
	Pos  int    // byte offset in the source where the token begins
}
