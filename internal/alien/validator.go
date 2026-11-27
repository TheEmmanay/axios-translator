package alien

import (
	"axios-translator/internal/db"
	"strings"
)

type AlienToken struct {
	Lexeme   string
	IsNumber bool
	NumValue int
	StartPos int
	EndPos   int
}

// LexAlienDFA implementa un autómata léxico independiente sobre []rune para Kethari y Ozh.
func LexAlienDFA(text string, rules map[string]string, wordToInt map[string]int) ([]AlienToken, error) {
	extraRunes := rules["extra_runes"]
	sep := rules["numeral_separator"]
	baseStr := rules["numeral_base"]

	isAllowedLetter := func(r rune) bool {
		if r >= 'a' && r <= 'z' {
			return true
		}
		return strings.ContainsRune(extraRunes, r)
	}

	runes := []rune(strings.TrimSpace(text))
	var tokens []AlienToken
	i := 0
	for i < len(runes) {
		r := runes[i]
		if r == ' ' || r == '\t' || r == '\n' {
			i++
			continue
		}
		start := i
		for i < len(runes) && (isAllowedLetter(runes[i]) || string(runes[i]) == sep) {
			i++
		}
		if start == i {
			return nil, &ValidationError{Msg: "carácter inválido en lengua alienígena: " + string(r)}
		}
		lex := string(runes[start:i])
		if strings.HasPrefix(lex, sep) || strings.HasSuffix(lex, sep) {
			return nil, &ValidationError{Msg: "guion mal ubicado en token: " + lex}
		}

		isNum := false
		numVal := 0
		if strings.Contains(lex, sep) {
			v, err := ParseAlienNumber(lex, baseStr, sep, wordToInt)
			if err != nil {
				return nil, &ValidationError{Msg: err.Error()}
			}
			isNum = true
			numVal = v
		} else if v, ok := wordToInt[lex]; ok {
			isNum = true
			numVal = v
		}

		tokens = append(tokens, AlienToken{
			Lexeme:   lex,
			IsNumber: isNum,
			NumValue: numVal,
			StartPos: start,
			EndPos:   i,
		})
	}
	return tokens, nil
}

type ValidationError struct {
	Msg string
}

func (e *ValidationError) Error() string {
	return e.Msg
}

// ValidateKethari vuelve a leer y analizar léxica y sintácticamente una cadena Kethari
// antes de autorizar su transmisión (Condición 2 y Criterio 13).
func ValidateKethari(
	sentence string,
	lexicon map[string]db.LexiconEntry,
	rules map[string]string,
	wordToInt map[string]int,
) (bool, string) {
	if strings.TrimSpace(sentence) == "" {
		return false, "cadena Kethari vacía"
	}
	tokens, err := LexAlienDFA(sentence, rules, wordToInt)
	if err != nil {
		return false, err.Error()
	}
	if len(tokens) == 0 {
		return false, "sin tokens en Kethari"
	}

	prons := make(map[string]bool)
	nouns := make(map[string]bool)
	verbs := make(map[string]bool)
	interrs := make(map[string]bool)

	for _, e := range lexicon {
		if e.KethariTerm == nil {
			continue
		}
		switch e.Category {
		case "pron":
			prons[*e.KethariTerm] = true
		case "noun":
			nouns[*e.KethariTerm] = true
		case "verb":
			verbs[*e.KethariTerm] = true
		case "interr":
			interrs[*e.KethariTerm] = true
		}
	}

	idx := 0
	hasInitialInterr := false
	interrCanBeSubject := false
	if interrs[tokens[idx].Lexeme] {
		hasInitialInterr = true
		interrWord := tokens[idx].Lexeme
		idx++
		if interrWord == "kai" {
			interrCanBeSubject = true
			if idx < len(tokens) && isKethariNoun(tokens[idx].Lexeme, nouns, rules["plural_suffix"]) {
				idx++
			}
		} else if interrWord == "sem" {
			interrCanBeSubject = true
		}
	}

	hasFinalKa := false
	end := len(tokens)
	if end > idx && tokens[end-1].Lexeme == rules["question_particle"] {
		hasFinalKa = true
		end--
	}

	if hasInitialInterr && !hasFinalKa {
		return false, "pregunta Kethari con interrogativo inicial sin partícula final 'ka'"
	}
	if end-idx < 1 {
		return false, "oración Kethari incompleta: falta verbo conjugado en orden SOV"
	}

	// Último token antes de 'ka' debe ser un verbo válido en Kethari
	verbTok := tokens[end-1].Lexeme
	if !isValidKethariVerb(verbTok, verbs, rules) {
		return false, "el constituyente final de Kethari no es un verbo válido (violación de orden SOV): " + verbTok
	}

	// Validar constituyentes de sujeto y objeto entre idx y end-1
	argTokens := tokens[idx : end-1]
	if len(argTokens) == 0 && !interrCanBeSubject {
		return false, "sujeto obligatorio ausente en Kethari"
	}

	i := 0
	constituents := 0
	standaloneProns := 0
	for i < len(argTokens) {
		tok := argTokens[i]
		if tok.IsNumber {
			if i+1 >= len(argTokens) {
				return false, "numeral sin sustantivo en Kethari: " + tok.Lexeme
			}
			nextTok := argTokens[i+1].Lexeme
			if !isKethariNoun(nextTok, nouns, rules["plural_suffix"]) {
				return false, "el numeral en Kethari debe preceder a un sustantivo válido: " + nextTok
			}
			if tok.NumValue >= 2 && !strings.HasSuffix(nextTok, rules["plural_suffix"]) {
				return false, "violación gramatical Kethari: sustantivo plural con número requiere sufijo -" + rules["plural_suffix"]
			}
			i += 2
			constituents++
			continue
		}
		if prons[tok.Lexeme] {
			// Si el pronombre precede inmediatamente a un sustantivo y hay más argumentos, actúa como poseedor
			if i+1 < len(argTokens) && isKethariNoun(argTokens[i+1].Lexeme, nouns, rules["plural_suffix"]) && len(argTokens) >= 3 {
				i += 2
				constituents++
				continue
			}
			standaloneProns++
			if standaloneProns > 2 {
				return false, "exceso de pronombres independientes sin núcleo nominal en Kethari"
			}
			i++
			constituents++
			continue
		}
		if isKethariNoun(tok.Lexeme, nouns, rules["plural_suffix"]) {
			i++
			constituents++
			continue
		}
		return false, "token desconocido o fuera de léxico vigente en Kethari: " + tok.Lexeme
	}

	if constituents == 0 && !interrCanBeSubject {
		return false, "sujeto obligatorio ausente en Kethari"
	}
	if constituents > 3 {
		return false, "exceso de constituyentes nominales en cláusula Kethari (máximo Sujeto, Objeto y Complemento temporal)"
	}
	return true, "válido (SOV Kethari verificado)"
}

func isKethariNoun(word string, nouns map[string]bool, pluralSuffix string) bool {
	if nouns[word] {
		return true
	}
	if pluralSuffix != "" && strings.HasSuffix(word, pluralSuffix) {
		stem := strings.TrimSuffix(word, pluralSuffix)
		return nouns[stem]
	}
	return false
}

func isValidKethariVerb(word string, verbs map[string]bool, rules map[string]string) bool {
	w := word
	if neg := rules["neg_prefix"]; neg != "" && strings.HasPrefix(w, neg) {
		cand := strings.TrimPrefix(w, neg)
		if cand != "" {
			w = cand
		}
	}
	if verbs[w] {
		return true
	}
	for _, sufKey := range []string{"past_suffix", "future_suffix"} {
		suf := rules[sufKey]
		if suf != "" && strings.HasSuffix(w, suf) {
			stem := strings.TrimSuffix(w, suf)
			if verbs[stem] {
				return true
			}
		}
	}
	return false
}

// ValidateOzh vuelve a leer y analizar léxica y sintácticamente una cadena Ozh
// antes de autorizar su transmisión (Condición 2 y Criterio 13).
func ValidateOzh(
	sentence string,
	lexicon map[string]db.LexiconEntry,
	rules map[string]string,
	wordToInt map[string]int,
) (bool, string) {
	if strings.TrimSpace(sentence) == "" {
		return false, "cadena Ozh vacía"
	}
	tokens, err := LexAlienDFA(sentence, rules, wordToInt)
	if err != nil {
		return false, err.Error()
	}
	if len(tokens) == 0 {
		return false, "sin tokens en Ozh"
	}

	prons := make(map[string]bool)
	nouns := make(map[string]bool)
	verbs := make(map[string]bool)
	interrs := make(map[string]bool)
	cuantosOzh := make(map[string]bool)

	for k, e := range lexicon {
		if e.OzhTerm == nil {
			continue
		}
		switch e.Category {
		case "pron":
			prons[*e.OzhTerm] = true
		case "noun":
			nouns[*e.OzhTerm] = true
		case "verb":
			verbs[*e.OzhTerm] = true
		case "interr":
			interrs[*e.OzhTerm] = true
			kl := strings.ToLower(k)
			if strings.HasPrefix(kl, "cuant") || strings.HasPrefix(kl, "cuánt") {
				cuantosOzh[*e.OzhTerm] = true
			}
		}
	}

	particles := make(map[string]bool)
	for _, p := range strings.Split(rules["particles"], ",") {
		if t := strings.TrimSpace(p); t != "" {
			particles[t] = true
		}
	}

	idx := 0
	if tokens[idx].Lexeme == rules["past_marker"] || tokens[idx].Lexeme == rules["future_marker"] {
		idx++
	}
	if idx >= len(tokens) {
		return false, "oración Ozh incompleta tras marcador temporal"
	}

	if tokens[idx].Lexeme == rules["neg_word"] {
		idx++
	}
	if idx >= len(tokens) {
		return false, "oración Ozh incompleta tras negación"
	}

	verbTok := tokens[idx].Lexeme
	hasQPrefix := false
	qPref := rules["question_prefix"]
	rawVerb := verbTok
	if qPref != "" && strings.HasPrefix(verbTok, qPref) {
		hasQPrefix = true
		rawVerb = strings.TrimPrefix(verbTok, qPref)
	}
	if !verbs[rawVerb] {
		return false, "se esperaba verbo válido en posición VSO de Ozh, se encontró: " + verbTok
	}
	idx++

	if idx >= len(tokens) || !particles[tokens[idx].Lexeme] {
		return false, "violación gramatical Ozh: falta partícula obligatoria (zi/mar/tho) tras el verbo"
	}
	idx++

	end := len(tokens)
	hasFinalInterr := false
	if end > idx && interrs[tokens[end-1].Lexeme] {
		hasFinalInterr = true
		interrWord := tokens[end-1].Lexeme
		end--
		isNounOfNumeral := end-2 >= idx && tokens[end-2].IsNumber
		isCuantos := len(cuantosOzh) == 0 || cuantosOzh[interrWord]
		if end > idx && nouns[tokens[end-1].Lexeme] && end-1 > idx && !isNounOfNumeral && isCuantos {
			end--
		}
	}

	if hasFinalInterr && !hasQPrefix {
		return false, "pregunta Ozh con interrogativo final sin prefijo verbal " + qPref
	}

	argTokens := tokens[idx:end]
	if len(argTokens) == 0 && !(hasFinalInterr && (tokens[len(tokens)-1].Lexeme == "wis" || tokens[len(tokens)-1].Lexeme == "wak")) {
		return false, "sujeto obligatorio ausente tras partícula en Ozh"
	}

	i := 0
	standaloneProns := 0
	for i < len(argTokens) {
		tok := argTokens[i]
		if tok.IsNumber {
			if i+1 >= len(argTokens) || !nouns[argTokens[i+1].Lexeme] {
				return false, "numeral sin sustantivo válido en Ozh: " + tok.Lexeme
			}
			i += 2
			continue
		}
		if nouns[tok.Lexeme] {
			// En Ozh, un pronombre inmediatamente después de un sustantivo actúa como poseedor ("thüm sha")
			if i+1 < len(argTokens) && prons[argTokens[i+1].Lexeme] && len(argTokens) >= 3 {
				i += 2
				continue
			}
			i++
			continue
		}
		if prons[tok.Lexeme] {
			standaloneProns++
			if standaloneProns > 2 {
				return false, "exceso de pronombres independientes sin núcleo nominal en Ozh"
			}
			i++
			continue
		}
		if strings.HasSuffix(tok.Lexeme, "esh") {
			return false, "violación gramatical Ozh: los sustantivos en Ozh no llevan plural (-esh): " + tok.Lexeme
		}
		return false, "token desconocido o fuera de léxico vigente en Ozh: " + tok.Lexeme
	}

	return true, "válido (VSO Ozh verificado)"
}
