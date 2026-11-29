package pipeline

import (
	"axios-translator/internal/db"
	"fmt"
	"strconv"
)

type numWordInfo struct {
	Kind string
	Val  int
}

// ParseSpanishNumbers convierte cifras (0..9999) y secuencias de números escritos
// en letras ("dos mil quince", "veintiséis") usando únicamente las formas numéricas de SQLite.
func ParseSpanishNumbers(tokens []Token, forms []db.SpanishLexicalForm) ([]Token, error) {
	numWords := make(map[string]numWordInfo)
	indefArt := make(map[string]bool)

	for _, f := range forms {
		if f.Category == "num_word" {
			kind, _ := f.Meta["kind"].(string)
			valF, _ := f.Meta["val"].(float64)
			numWords[f.FoldedForm] = numWordInfo{Kind: kind, Val: int(valF)}
		} else if f.Category == "art" && f.ConceptKey == "art_indef" {
			indefArt[f.FoldedForm] = true
		}
	}

	var out []Token
	i := 0
	for i < len(tokens) {
		tok := tokens[i]

		// 1. Cifras numéricas ya tokenizadas por el AFD
		if tok.Type == TokNumber {
			val, err := strconv.Atoi(tok.Lexeme)
			if err != nil {
				return nil, fmt.Errorf("número inválido %q: %w", tok.Lexeme, err)
			}
			if val < 0 || val > 9999 {
				return nil, fmt.Errorf("cantidad fuera de rango soportado (0 a 9.999): %d", val)
			}
			tok.NumValue = val
			tok.HasNumVal = true
			out = append(out, tok)
			i++
			continue
		}

		// 2. Palabras numéricas en español
		if tok.Type == TokWord {
			info, isNumWord := numWords[tok.Folded]
			if !isNumWord || info.Kind == "conj_y" {
				out = append(out, tok)
				i++
				continue
			}

			// Agrupar secuencia contigua de palabras numéricas (incluyendo 'y' y 'un/una' interno)
			j := i
			var seq []Token
			var infos []numWordInfo
			for j < len(tokens) && tokens[j].Type == TokWord {
				w := tokens[j].Folded
				if nw, ok := numWords[w]; ok {
					// 'y' solo es parte del número si le sigue una unidad
					if nw.Kind == "conj_y" {
						if j+1 < len(tokens) && tokens[j+1].Type == TokWord {
							nextW := tokens[j+1].Folded
							if nextNW, ok2 := numWords[nextW]; ok2 && nextNW.Kind == "unit" {
								seq = append(seq, tokens[j])
								infos = append(infos, nw)
								j++
								continue
							}
							if indefArt[nextW] {
								seq = append(seq, tokens[j])
								infos = append(infos, numWordInfo{Kind: "unit", Val: 1})
								j++
								continue
							}
						}
						break
					}
					seq = append(seq, tokens[j])
					infos = append(infos, nw)
					j++
					continue
				}
				// 'un'/'una' tras centena, millar o 'y' cuenta como unidad 1 (ej. "ciento un ciclos")
				if indefArt[w] && len(infos) > 0 {
					seq = append(seq, tokens[j])
					infos = append(infos, numWordInfo{Kind: "unit", Val: 1})
					j++
					continue
				}
				break
			}

			val, err := evaluateSpanishNumberSequence(infos)
			if err != nil {
				return nil, err
			}
			var rawParts []string
			for _, st := range seq {
				rawParts = append(rawParts, st.Lexeme)
			}
			lex := joinWithSpace(rawParts)
			out = append(out, Token{
				Type:      TokNumber,
				Lexeme:    lex,
				Folded:    FoldAccentsKeepEnie(lex),
				StartPos:  seq[0].StartPos,
				EndPos:    seq[len(seq)-1].EndPos,
				NumValue:  val,
				HasNumVal: true,
			})
			i = j
			continue
		}

		out = append(out, tok)
		i++
	}

	return out, nil
}

func evaluateSpanishNumberSequence(infos []numWordInfo) (int, error) {
	if len(infos) == 1 && infos[0].Kind == "zero" {
		return 0, nil
	}
	total := 0
	current := 0
	for _, info := range infos {
		switch info.Kind {
		case "zero":
			return 0, fmt.Errorf("uso inválido de 'cero' en número compuesto")
		case "thousand":
			if current == 0 {
				current = 1
			}
			total += current * 1000
			current = 0
		case "hundred":
			current += info.Val
		case "ten", "twenty", "teen", "unit":
			current += info.Val
		case "conj_y":
			// conector sumativo
		}
	}
	total += current
	if total < 0 || total > 9999 {
		return 0, fmt.Errorf("cantidad fuera de rango soportado (0 a 9.999): %d", total)
	}
	return total, nil
}

func joinWithSpace(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	res := parts[0]
	for i := 1; i < len(parts); i++ {
		res += " " + parts[i]
	}
	return res
}
