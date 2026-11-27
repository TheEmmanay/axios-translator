package alien

import (
	"axios-translator/internal/db"
	"fmt"
	"strings"
)

// RetrotranslateToSpanish reconstruye el significado en español a partir de una frase
// válida en Kethari o en Ozh usando el léxico vigente en SQLite (Bonus Criterio 25).
func RetrotranslateToSpanish(
	lang string,
	sentence string,
	lexicon map[string]db.LexiconEntry,
	rules map[string]string,
	wordToInt map[string]int,
) (string, error) {
	lang = strings.ToLower(strings.TrimSpace(lang))
	switch lang {
	case "kethari":
		ok, detail := ValidateKethari(sentence, lexicon, rules, wordToInt)
		if !ok {
			return "", fmt.Errorf("frase Kethari inválida: %s", detail)
		}
		return retroKethari(sentence, lexicon, rules, wordToInt)
	case "ozh":
		ok, detail := ValidateOzh(sentence, lexicon, rules, wordToInt)
		if !ok {
			return "", fmt.Errorf("frase Ozh inválida: %s", detail)
		}
		return retroOzh(sentence, lexicon, rules, wordToInt)
	default:
		return "", fmt.Errorf("lengua no soportada para retrotraducción: %q (use kethari u ozh)", lang)
	}
}

func retroKethari(sentence string, lexicon map[string]db.LexiconEntry, rules map[string]string, wordToInt map[string]int) (string, error) {
	tokens, _ := LexAlienDFA(sentence, rules, wordToInt)

	byTerm := make(map[string]db.LexiconEntry)
	for _, e := range lexicon {
		if e.KethariTerm != nil {
			byTerm[*e.KethariTerm] = e
		}
	}

	idx := 0
	var interrEs string
	if e, ok := byTerm[tokens[idx].Lexeme]; ok && e.Category == "interr" {
		interrEs = e.SpanishCanonical
		idx++
	}

	isQ := false
	end := len(tokens)
	if tokens[end-1].Lexeme == rules["question_particle"] {
		isQ = true
		end--
	}

	verbTok := tokens[end-1].Lexeme
	negated := false
	if neg := rules["neg_prefix"]; neg != "" && strings.HasPrefix(verbTok, neg) {
		cand := strings.TrimPrefix(verbTok, neg)
		if _, ok := byTerm[cand]; ok || strings.HasSuffix(cand, rules["past_suffix"]) || strings.HasSuffix(cand, rules["future_suffix"]) {
			negated = true
			verbTok = cand
		}
	}
	tense := "presente"
	if suf := rules["past_suffix"]; suf != "" && strings.HasSuffix(verbTok, suf) {
		tense = "pasado"
		verbTok = strings.TrimSuffix(verbTok, suf)
	} else if suf := rules["future_suffix"]; suf != "" && strings.HasSuffix(verbTok, suf) {
		tense = "futuro"
		verbTok = strings.TrimSuffix(verbTok, suf)
	}
	vEntry := byTerm[verbTok]

	var argParts []string
	for i := idx; i < end-1; i++ {
		tok := tokens[i]
		if tok.IsNumber {
			argParts = append(argParts, fmt.Sprintf("%d", tok.NumValue))
			continue
		}
		w := tok.Lexeme
		plural := false
		if suf := rules["plural_suffix"]; suf != "" && strings.HasSuffix(w, suf) {
			if _, ok := byTerm[w]; !ok {
				w = strings.TrimSuffix(w, suf)
				plural = true
			}
		}
		if e, ok := byTerm[w]; ok {
			es := e.SpanishCanonical
			if plural {
				es += "(pl)"
			}
			argParts = append(argParts, es)
		}
	}

	negStr := ""
	if negated {
		negStr = "no "
	}
	body := strings.Join(strings.Fields(fmt.Sprintf("%s %s %s%s [%s]", interrEs, strings.Join(argParts, " "), negStr, vEntry.SpanishCanonical, tense)), " ")
	if isQ {
		return "¿" + body + "?", nil
	}
	return body + ".", nil
}

func retroOzh(sentence string, lexicon map[string]db.LexiconEntry, rules map[string]string, wordToInt map[string]int) (string, error) {
	tokens, _ := LexAlienDFA(sentence, rules, wordToInt)

	byTerm := make(map[string]db.LexiconEntry)
	for _, e := range lexicon {
		if e.OzhTerm != nil {
			byTerm[*e.OzhTerm] = e
		}
	}

	idx := 0
	tense := "presente"
	if tokens[idx].Lexeme == rules["past_marker"] {
		tense = "pasado"
		idx++
	} else if tokens[idx].Lexeme == rules["future_marker"] {
		tense = "futuro"
		idx++
	}

	negated := false
	if tokens[idx].Lexeme == rules["neg_word"] {
		negated = true
		idx++
	}

	verbTok := tokens[idx].Lexeme
	isQ := false
	if qPref := rules["question_prefix"]; qPref != "" && strings.HasPrefix(verbTok, qPref) {
		isQ = true
		verbTok = strings.TrimPrefix(verbTok, qPref)
	}
	vEntry := byTerm[verbTok]
	idx++

	particle := tokens[idx].Lexeme
	idx++

	end := len(tokens)
	var interrEs string
	if end > idx {
		if e, ok := byTerm[tokens[end-1].Lexeme]; ok && e.Category == "interr" {
			interrEs = e.SpanishCanonical
			end--
		}
	}

	var argParts []string
	for i := idx; i < end; i++ {
		tok := tokens[i]
		if tok.IsNumber {
			argParts = append(argParts, fmt.Sprintf("%d", tok.NumValue))
			continue
		}
		if e, ok := byTerm[tok.Lexeme]; ok {
			argParts = append(argParts, e.SpanishCanonical)
		}
	}

	negStr := ""
	if negated {
		negStr = "no "
	}
	body := strings.Join(strings.Fields(fmt.Sprintf("%s %s%s %s [%s, partícula:%s]", interrEs, negStr, vEntry.SpanishCanonical, strings.Join(argParts, " "), tense, particle)), " ")
	if isQ {
		return "¿" + body + "?", nil
	}
	return body + ".", nil
}
