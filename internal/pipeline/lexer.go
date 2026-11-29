package pipeline

import "unicode"

type TokenType string

const (
	TokWord    TokenType = "WORD"
	TokNumber  TokenType = "NUMBER"
	TokInterr  TokenType = "INTERR_SIGN"
	TokPunct   TokenType = "PUNCT"
	TokUnknown TokenType = "UNKNOWN_CHAR"
	TokEOF     TokenType = "EOF"
)

type Token struct {
	Type       TokenType `json:"type"`
	Lexeme     string    `json:"lexeme"`
	Folded     string    `json:"folded"`
	StartPos   int       `json:"start_pos"`
	EndPos     int       `json:"end_pos"`
	NumValue   int       `json:"num_value,omitempty"`
	HasNumVal  bool      `json:"has_num_val,omitempty"`
	Corrected  bool      `json:"corrected,omitempty"`
	OrigLexeme string    `json:"orig_lexeme,omitempty"`
}

type lexState int

const (
	stateStart lexState = iota
	stateWord
	stateNumber
)

// LexSpanishDFA implementa un Autómata Finito Determinista (AFD) escrito a mano
// sobre []rune que produce tokens con sus posiciones lógicas exactas en UTF-8.
func LexSpanishDFA(normText string) []Token {
	runes := []rune(normText)
	n := len(runes)
	var tokens []Token

	i := 0
	state := stateStart
	start := 0

	for i < n {
		r := runes[i]
		switch state {
		case stateStart:
			if unicode.IsSpace(r) {
				i++
				continue
			}
			if r == '¿' || r == '?' {
				tokens = append(tokens, Token{
					Type:     TokInterr,
					Lexeme:   string(r),
					Folded:   string(r),
					StartPos: i,
					EndPos:   i + 1,
				})
				i++
				continue
			}
			if r == '¡' || r == '!' || r == '.' || r == ',' || r == ';' || r == ':' {
				tokens = append(tokens, Token{
					Type:     TokPunct,
					Lexeme:   string(r),
					Folded:   string(r),
					StartPos: i,
					EndPos:   i + 1,
				})
				i++
				continue
			}
			if r >= '0' && r <= '9' {
				start = i
				state = stateNumber
				i++
				continue
			}
			if unicode.IsLetter(r) {
				start = i
				state = stateWord
				i++
				continue
			}
			tokens = append(tokens, Token{
				Type:     TokUnknown,
				Lexeme:   string(r),
				Folded:   string(r),
				StartPos: i,
				EndPos:   i + 1,
			})
			i++

		case stateNumber:
			if r >= '0' && r <= '9' {
				i++
			} else {
				lex := string(runes[start:i])
				tokens = append(tokens, Token{
					Type:     TokNumber,
					Lexeme:   lex,
					Folded:   lex,
					StartPos: start,
					EndPos:   i,
				})
				state = stateStart
			}

		case stateWord:
			if unicode.IsLetter(r) {
				i++
			} else {
				lex := string(runes[start:i])
				tokens = append(tokens, Token{
					Type:     TokWord,
					Lexeme:   lex,
					Folded:   FoldAccentsKeepEnie(lex),
					StartPos: start,
					EndPos:   i,
				})
				state = stateStart
			}
		}
	}

	if state == stateNumber {
		lex := string(runes[start:n])
		tokens = append(tokens, Token{
			Type:     TokNumber,
			Lexeme:   lex,
			Folded:   lex,
			StartPos: start,
			EndPos:   n,
		})
	} else if state == stateWord {
		lex := string(runes[start:n])
		tokens = append(tokens, Token{
			Type:     TokWord,
			Lexeme:   lex,
			Folded:   FoldAccentsKeepEnie(lex),
			StartPos: start,
			EndPos:   n,
		})
	}

	tokens = append(tokens, Token{
		Type:     TokEOF,
		StartPos: n,
		EndPos:   n,
	})
	return tokens
}
