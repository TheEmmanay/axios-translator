package pipeline

import (
	"axios-translator/internal/db"
	"fmt"
	"strings"
)

type Parser struct {
	tokens      []Token
	pos         int
	formsByFold map[string][]db.SpanishLexicalForm
	unsupported map[string]string
	lexicon     map[string]db.LexiconEntry
	rulesOzh    map[string]string
	verbAna     *VerbAnalyzer
	lastVerbs   []VerbCandidate
}

func NewParser(
	tokens []Token,
	forms []db.SpanishLexicalForm,
	unsupported map[string]string,
	lexicon map[string]db.LexiconEntry,
	rulesOzh map[string]string,
	verbAna *VerbAnalyzer,
) *Parser {
	byFold := make(map[string][]db.SpanishLexicalForm)
	for _, f := range forms {
		byFold[f.FoldedForm] = append(byFold[f.FoldedForm], f)
	}
	return &Parser{
		tokens:      tokens,
		pos:         0,
		formsByFold: byFold,
		unsupported: unsupported,
		lexicon:     lexicon,
		rulesOzh:    rulesOzh,
		verbAna:     verbAna,
	}
}

func (p *Parser) LastVerbCandidates() []VerbCandidate {
	return p.lastVerbs
}

func (p *Parser) peek() Token {
	if p.pos >= len(p.tokens) {
		return Token{Type: TokEOF}
	}
	return p.tokens[p.pos]
}

func (p *Parser) peekAt(offset int) Token {
	idx := p.pos + offset
	if idx >= len(p.tokens) {
		return Token{Type: TokEOF}
	}
	return p.tokens[idx]
}

func (p *Parser) advance() Token {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *Parser) formsFor(tok Token) []db.SpanishLexicalForm {
	if tok.Type != TokWord {
		return nil
	}
	forms := p.formsByFold[tok.Folded]
	if len(forms) <= 1 {
		return forms
	}
	var exact []db.SpanishLexicalForm
	for _, f := range forms {
		if f.SurfaceForm == tok.Lexeme {
			exact = append(exact, f)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return forms
}

func (p *Parser) hasCategory(tok Token, cat string) (db.SpanishLexicalForm, bool) {
	for _, f := range p.formsFor(tok) {
		if f.Category == cat {
			return f, true
		}
	}
	return db.SpanishLexicalForm{}, false
}

// ParseOracion implementa la regla inicial de la gramática BNF:
// <Oracion> ::= <Pregunta> | <Declarativa>
func (p *Parser) ParseOracion() (*SentenceIR, error) {
	if p.peek().Type == TokEOF {
		return nil, fmt.Errorf("entrada vacía: no se recibió ninguna pregunta u oración")
	}

	for _, tok := range p.tokens {
		if tok.Type == TokUnknown {
			return nil, fmt.Errorf("símbolo no reconocido %q en posición %d", tok.Lexeme, tok.StartPos)
		}
		if tok.Type == TokWord {
			if reason, bad := p.unsupported[tok.Folded]; bad {
				return nil, fmt.Errorf("palabra fuera de dominio %q: %s", tok.Lexeme, reason)
			}
			if len(p.formsFor(tok)) == 0 && len(p.verbAna.AnalyzeWord(tok)) == 0 {
				return nil, fmt.Errorf("palabra desconocida %q: no tiene respaldo en el manual ni en las señales", tok.Lexeme)
			}
		}
	}

	hasOpenInterr := false
	if p.peek().Type == TokInterr && p.peek().Lexeme == "¿" {
		hasOpenInterr = true
		p.advance()
	}

	hasCloseInterr := false
	for _, t := range p.tokens {
		if t.Type == TokInterr && t.Lexeme == "?" {
			hasCloseInterr = true
			break
		}
	}

	startsWithInterr := p.isStartOfInterrogativeGroup()
	isQuestion := hasOpenInterr || hasCloseInterr || startsWithInterr

	var ir *SentenceIR
	var err error
	if isQuestion {
		ir, err = p.parseCuerpoPregunta()
	} else {
		ir, err = p.parseDeclarativa()
	}
	if err != nil {
		return nil, err
	}

	for p.peek().Type == TokInterr || p.peek().Type == TokPunct {
		p.advance()
	}
	if p.peek().Type != TokEOF {
		return nil, fmt.Errorf("tokens inesperados al final de la oración cerca de %q (pos %d)", p.peek().Lexeme, p.peek().StartPos)
	}

	return ir, nil
}

func (p *Parser) isStartOfInterrogativeGroup() bool {
	tok := p.peek()
	if _, ok := p.hasCategory(tok, "interr"); ok {
		return true
	}
	if prep, ok := p.hasCategory(tok, "prep"); ok && prep.ConceptKey == "prep_a" {
		if _, ok2 := p.hasCategory(p.peekAt(1), "interr"); ok2 {
			return true
		}
	}
	return false
}

// <CuerpoPregunta> ::= <GrupoInterrogativo> <Clausula> | <Clausula>
func (p *Parser) parseCuerpoPregunta() (*SentenceIR, error) {
	var interr *InterrogativeIR
	if p.isStartOfInterrogativeGroup() {
		ig, err := p.parseGrupoInterrogativo()
		if err != nil {
			return nil, err
		}
		interr = ig
	}

	kind := SentYesNoQ
	if interr != nil {
		kind = SentWhQ
	}
	return p.parseClausula(kind, interr)
}

// <Declarativa> ::= [ <AdvTiempo> ] <Clausula> [ "." | "!" ]
func (p *Parser) parseDeclarativa() (*SentenceIR, error) {
	return p.parseClausula(SentDeclarative, nil)
}

// <GrupoInterrogativo> ::= [ "a" ] ( "qué" | "cuándo" | "dónde" | "quién" )
//                        | ( "cuántos" | "cuántas" ) [ <Sustantivo> ]
func (p *Parser) parseGrupoInterrogativo() (*InterrogativeIR, error) {
	hasPrepA := false
	if prep, ok := p.hasCategory(p.peek(), "prep"); ok && prep.ConceptKey == "prep_a" {
		hasPrepA = true
		p.advance()
	}

	interrForm, ok := p.hasCategory(p.peek(), "interr")
	if !ok {
		return nil, fmt.Errorf("se esperaba palabra interrogativa, se encontró %q", p.peek().Lexeme)
	}
	p.advance()

	ig := &InterrogativeIR{
		WordConcept: interrForm.ConceptKey,
		IsObject:    hasPrepA || interrForm.ConceptKey == "que",
		NounPlural:  strings.HasPrefix(interrForm.FoldedForm, "quienes"),
	}

	if interrForm.ConceptKey == "cuantos" {
		if nounForm, isNoun := p.hasCategory(p.peek(), "noun"); isNoun {
			p.advance()
			ig.NounConcept = nounForm.ConceptKey
			if pl, okPl := nounForm.Meta["plural"].(bool); okPl {
				ig.NounPlural = pl
			}
		}
	}

	return ig, nil
}

// <Clausula> ::= [ <AdvTiempo> ] [ <PrepEn> <SintagmaNP> ] [ <SujetoNP> ] [ <AdvNeg> ] [ <Clitico> ] <GrupoVerbal> [ <PostVerbalArgs> ]
func (p *Parser) parseClausula(kind SentenceType, interr *InterrogativeIR) (*SentenceIR, error) {
	negated := false
	advTimeTense := ""
	var prepEnNPs []*NounPhraseIR

	consumePreModifiers := func() error {
		for {
			tok := p.peek()
			if adv, ok := p.hasCategory(tok, "adv_time"); ok {
				if t, okT := adv.Meta["tense"].(string); okT {
					advTimeTense = t
				}
				p.advance()
				continue
			}
			if _, ok := p.hasCategory(tok, "neg"); ok {
				negated = true
				p.advance()
				continue
			}
			if prep, ok := p.hasCategory(tok, "prep"); ok && prep.ConceptKey == "prep_en" {
				p.advance()
				np, err := p.parseSintagmaNP(&negated)
				if err != nil {
					return err
				}
				prepEnNPs = append(prepEnNPs, np)
				continue
			}
			break
		}
		return nil
	}

	if err := consumePreModifiers(); err != nil {
		return nil, err
	}

	var preNP *NounPhraseIR
	if p.canStartNP() && !p.isVerbStart() && !p.isCliticBeforeVerb() {
		np, err := p.parseSintagmaNP(&negated)
		if err != nil {
			return nil, err
		}
		preNP = np
	}

	if err := consumePreModifiers(); err != nil {
		return nil, err
	}

	var cliticNP *NounPhraseIR
	if clitic, ok := p.hasCategory(p.peek(), "clitic"); ok {
		p.advance()
		person, _ := clitic.Meta["person"].(string)
		number, _ := clitic.Meta["number"].(string)
		cliticNP = &NounPhraseIR{
			IsPronoun:  true,
			Person:     person,
			Number:     number,
			ConceptKey: clitic.ConceptKey,
			Plural:     number == "p",
		}
	}

	if err := consumePreModifiers(); err != nil {
		return nil, err
	}

	verbCands, err := p.parseGrupoVerbal()
	if err != nil {
		return nil, err
	}
	p.lastVerbs = verbCands

	var postNPs []*NounPhraseIR
	var postPrepANPs []*NounPhraseIR

	for p.peek().Type != TokEOF && p.peek().Type != TokInterr && p.peek().Type != TokPunct {
		if adv, ok := p.hasCategory(p.peek(), "adv_time"); ok {
			if t, okT := adv.Meta["tense"].(string); okT {
				advTimeTense = t
			}
			p.advance()
			continue
		}
		if _, ok := p.hasCategory(p.peek(), "neg"); ok {
			negated = true
			p.advance()
			continue
		}
		if prep, ok := p.hasCategory(p.peek(), "prep"); ok && prep.ConceptKey == "prep_a" {
			p.advance()
			np, err := p.parseSintagmaNP(&negated)
			if err != nil {
				return nil, err
			}
			postPrepANPs = append(postPrepANPs, np)
			continue
		}
		if prep, ok := p.hasCategory(p.peek(), "prep"); ok && prep.ConceptKey == "prep_en" {
			p.advance()
			np, err := p.parseSintagmaNP(&negated)
			if err != nil {
				return nil, err
			}
			prepEnNPs = append(prepEnNPs, np)
			continue
		}
		if p.canStartNP() {
			np, err := p.parseSintagmaNP(&negated)
			if err != nil {
				return nil, err
			}
			postNPs = append(postNPs, np)
			continue
		}
		return nil, fmt.Errorf("constituyente sintáctico inesperado %q en posición %d", p.peek().Lexeme, p.peek().StartPos)
	}

	if len(prepEnNPs) > 1 {
		return nil, fmt.Errorf("no se permiten múltiples complementos con 'en' en la misma cláusula")
	}
	var temporalNP *NounPhraseIR
	if len(prepEnNPs) == 1 {
		temporalNP = prepEnNPs[0]
	}

	return p.resolveClause(kind, negated, advTimeTense, interr, preNP, cliticNP, verbCands, postNPs, postPrepANPs, temporalNP)
}

func (p *Parser) isVerbStart() bool {
	tok := p.peek()
	if tok.Type != TokWord {
		return false
	}
	if len(p.formsFor(tok)) > 0 {
		return false
	}
	return len(p.verbAna.AnalyzeWord(tok)) > 0
}

// isCliticBeforeVerb resuelve la ambigüedad artículo/clítico de "lo, la, los, las":
// si la palabra puede ser clítico y el token siguiente es un verbo (no un sustantivo),
// se trata como pronombre objeto ("Ya los escuchamos", "Los vimos") y no como artículo.
func (p *Parser) isCliticBeforeVerb() bool {
	if _, ok := p.hasCategory(p.peek(), "clitic"); !ok {
		return false
	}
	next := p.peekAt(1)
	if next.Type != TokWord {
		return false
	}
	if len(p.formsFor(next)) > 0 {
		return false
	}
	return len(p.verbAna.AnalyzeWord(next)) > 0
}

func (p *Parser) canStartNP() bool {
	tok := p.peek()
	if tok.Type == TokNumber {
		return true
	}
	for _, f := range p.formsFor(tok) {
		switch f.Category {
		case "pron", "art", "poss", "noun", "neg":
			return true
		}
	}
	return false
}

// <SintagmaNP> ::= <Pronombre> | [ <Articulo> ] [ <Posesivo> | <Numero> ] <Sustantivo>
func (p *Parser) parseSintagmaNP(negated *bool) (*NounPhraseIR, error) {
	if negForm, ok := p.hasCategory(p.peek(), "neg"); ok && negForm.ConceptKey == "neg_det" {
		*negated = true
		p.advance()
	}

	if pronForm, ok := p.hasCategory(p.peek(), "pron"); ok {
		p.advance()
		person, _ := pronForm.Meta["person"].(string)
		number, _ := pronForm.Meta["number"].(string)
		return &NounPhraseIR{
			IsPronoun:  true,
			Person:     person,
			Number:     number,
			ConceptKey: pronForm.ConceptKey,
			Plural:     number == "p",
		}, nil
	}

	if _, ok := p.hasCategory(p.peek(), "art"); ok {
		p.advance()
	}

	var possPerson, possNumber string
	if possForm, ok := p.hasCategory(p.peek(), "poss"); ok {
		p.advance()
		possPerson, _ = possForm.Meta["person"].(string)
		possNumber, _ = possForm.Meta["number"].(string)
	}

	var qty *int
	if p.peek().Type == TokNumber {
		val := p.peek().NumValue
		qty = &val
		p.advance()
	}

	nounForm, ok := p.hasCategory(p.peek(), "noun")
	if !ok {
		return nil, fmt.Errorf("se esperaba un sustantivo en el sintagma nominal, se encontró %q", p.peek().Lexeme)
	}
	p.advance()

	plural := false
	if pl, okPl := nounForm.Meta["plural"].(bool); okPl {
		plural = pl
	}

	return &NounPhraseIR{
		IsPronoun:  false,
		Person:     "3",
		Number:     map[bool]string{true: "p", false: "s"}[plural],
		ConceptKey: nounForm.ConceptKey,
		Plural:     plural,
		Quantity:   qty,
		PossPerson: possPerson,
		PossNumber: possNumber,
	}, nil
}

// <GrupoVerbal> ::= <AuxIr> "a" <Infinitivo> | <VerboConjugado>
func (p *Parser) parseGrupoVerbal() ([]VerbCandidate, error) {
	tok := p.peek()
	cands := p.verbAna.AnalyzeWord(tok)
	if len(cands) == 0 {
		if tok.Type == TokEOF {
			return nil, fmt.Errorf("la oración terminó sin un verbo conjugado (posición %d)", tok.StartPos)
		}
		return nil, fmt.Errorf("se esperaba un verbo conjugado en posición %d, se encontró %q", tok.StartPos, tok.Lexeme)
	}

	var auxIrCands []VerbCandidate
	for _, c := range cands {
		if c.IsAuxIr && c.Tense == TensePresent {
			auxIrCands = append(auxIrCands, c)
		}
	}

	if len(auxIrCands) > 0 {
		next1 := p.peekAt(1)
		if prep, ok := p.hasCategory(next1, "prep"); ok && prep.ConceptKey == "prep_a" {
			next2 := p.peekAt(2)
			infCands := p.verbAna.AnalyzeWord(next2)
			var infOnly []VerbCandidate
			for _, ic := range infCands {
				if ic.IsInf && !ic.IsAuxIr {
					infOnly = append(infOnly, ic)
				}
			}
			if len(infOnly) > 0 {
				p.advance()
				p.advance()
				p.advance()
				var futCands []VerbCandidate
				for _, aux := range auxIrCands {
					for _, inf := range infOnly {
						futCands = append(futCands, VerbCandidate{
							ConceptKey: inf.ConceptKey,
							Lemma:      inf.Lemma,
							Tense:      TenseFuture,
							Person:     aux.Person,
							NumberGram: aux.NumberGram,
						})
					}
				}
				return futCands, nil
			}
		}
	}

	var finite []VerbCandidate
	for _, c := range cands {
		if !c.IsInf && !c.IsAuxIr {
			finite = append(finite, c)
		}
	}
	if len(finite) == 0 {
		return nil, fmt.Errorf("forma verbal no finita inesperada %q sin auxiliar", tok.Lexeme)
	}
	p.advance()
	return finite, nil
}

func npAgreesWithVerb(np *NounPhraseIR, v VerbCandidate) bool {
	if np == nil {
		return false
	}
	if np.Number != v.NumberGram {
		return false
	}
	if np.ConceptKey == "2s" && v.Person == "3" {
		return true
	}
	if np.ConceptKey == "2p" && v.Person == "3" {
		return true
	}
	return np.Person == v.Person
}

func selectBestVerbCandidate(cands []VerbCandidate, advTense string, subjHint *NounPhraseIR) VerbCandidate {
	filtered := cands
	if advTense != "" {
		var byTense []VerbCandidate
		for _, c := range filtered {
			if string(c.Tense) == advTense {
				byTense = append(byTense, c)
			}
		}
		if len(byTense) > 0 {
			filtered = byTense
		}
	}
	if subjHint != nil {
		var bySubj []VerbCandidate
		for _, c := range filtered {
			if npAgreesWithVerb(subjHint, c) {
				bySubj = append(bySubj, c)
			}
		}
		if len(bySubj) > 0 {
			filtered = bySubj
		}
	}
	for _, c := range filtered {
		if c.Tense == TensePresent {
			return c
		}
	}
	return filtered[0]
}

func (p *Parser) reconstructOmittedSubject(kind SentenceType, v VerbCandidate) *NounPhraseIR {
	switch v.Person + v.NumberGram {
	case "1s":
		return &NounPhraseIR{IsPronoun: true, Person: "1", Number: "s", ConceptKey: "1s"}
	case "2s":
		return &NounPhraseIR{IsPronoun: true, Person: "2", Number: "s", ConceptKey: "2s"}
	case "3s":
		return &NounPhraseIR{IsPronoun: true, Person: "3", Number: "s", ConceptKey: "3s"}
	case "1p":
		return &NounPhraseIR{IsPronoun: true, Person: "1", Number: "p", Clusivity: "incl", ConceptKey: "1p_incl", Plural: true}
	case "2p":
		return &NounPhraseIR{IsPronoun: true, Person: "2", Number: "p", ConceptKey: "2p", Plural: true}
	default:
		if kind != SentDeclarative {
			return &NounPhraseIR{IsPronoun: true, Person: "2", Number: "p", ConceptKey: "2p", Plural: true}
		}
		return &NounPhraseIR{IsPronoun: true, Person: "3", Number: "p", ConceptKey: "3p", Plural: true}
	}
}

func (p *Parser) resolveClause(
	kind SentenceType,
	negated bool,
	advTimeTense string,
	interr *InterrogativeIR,
	preNP *NounPhraseIR,
	cliticNP *NounPhraseIR,
	verbCands []VerbCandidate,
	postNPs []*NounPhraseIR,
	postPrepANPs []*NounPhraseIR,
	temporalNP *NounPhraseIR,
) (*SentenceIR, error) {
	var subjHint *NounPhraseIR
	if preNP != nil {
		subjHint = preNP
	} else if interr != nil && interr.WordConcept == "quien" && !interr.IsObject {
		num := "s"
		if interr.NounPlural {
			num = "p"
		}
		subjHint = &NounPhraseIR{IsInterrFill: true, Person: "3", Number: num, ConceptKey: "quien", Plural: num == "p"}
	} else if len(postNPs) > 0 {
		subjHint = postNPs[0]
	}

	verb := selectBestVerbCandidate(verbCands, advTimeTense, subjHint)
	verbEntry, hasVerbEntry := p.lexicon[verb.ConceptKey]
	isTransitive := true
	if hasVerbEntry {
		if tr, ok := verbEntry.GrammaticalMeta["transitive"].(bool); ok {
			isTransitive = tr
		}
	}

	var subject *NounPhraseIR
	var object *NounPhraseIR

	if preNP != nil {
		subject = preNP
		if !isTransitive && len(postNPs) > 0 {
			return nil, fmt.Errorf("el verbo %q no admite objeto directo", verb.Lemma)
		}
		if len(postNPs) > 0 {
			object = postNPs[0]
		} else if len(postPrepANPs) > 0 {
			object = postPrepANPs[0]
		} else if cliticNP != nil {
			object = cliticNP
		}
	} else {
		if interr != nil && interr.WordConcept == "quien" && !interr.IsObject {
			subject = &NounPhraseIR{
				IsInterrFill: true,
				Person:       "3",
				Number:       verb.NumberGram,
				ConceptKey:   "quien",
				Plural:       verb.NumberGram == "p",
			}
			if len(postNPs) > 0 {
				object = postNPs[0]
			} else if len(postPrepANPs) > 0 {
				object = postPrepANPs[0]
			} else if cliticNP != nil {
				object = cliticNP
			}
		} else if interr != nil && interr.WordConcept == "cuantos" && interr.NounConcept != "" && !isTransitive && len(postNPs) == 0 {
			subject = &NounPhraseIR{
				IsInterrFill: true,
				Person:       "3",
				Number:       "p",
				ConceptKey:   interr.NounConcept,
				Plural:       interr.NounPlural,
			}
		} else if interr != nil && interr.WordConcept == "cuantos" && interr.NounConcept == "" && len(postNPs) == 0 {
			subject = &NounPhraseIR{
				IsInterrFill: true,
				Person:       "3",
				Number:       "p",
				ConceptKey:   "cuantos",
				Plural:       false,
			}
		} else if len(postNPs) > 0 && npAgreesWithVerb(postNPs[0], verb) {
			subject = postNPs[0]
			if len(postNPs) > 1 {
				object = postNPs[1]
			} else if len(postPrepANPs) > 0 {
				object = postPrepANPs[0]
			} else if cliticNP != nil {
				object = cliticNP
			}
		} else {
			// Un verbo intransitivo (venir, llegar, hablar) no admite objeto directo: si el
			// sintagma posverbal tampoco concuerda como sujeto, la oración es agramatical.
			if !isTransitive && len(postNPs) > 0 {
				return nil, fmt.Errorf("el verbo %q no admite objeto directo y el sintagma posverbal no concuerda con él como sujeto (%s%s)", verb.Lemma, postNPs[0].Person, postNPs[0].Number)
			}
			subject = p.reconstructOmittedSubject(kind, verb)
			if len(postNPs) > 0 {
				object = postNPs[0]
			} else if len(postPrepANPs) > 0 {
				object = postPrepANPs[0]
			} else if cliticNP != nil {
				object = cliticNP
			}
		}
	}

	if subject != nil && subject.Person == "1" && subject.Number == "p" {
		if object != nil && object.Person == "2" {
			subject.Clusivity = "excl"
			subject.ConceptKey = "1p_excl"
		} else {
			subject.Clusivity = "incl"
			subject.ConceptKey = "1p_incl"
		}
	}

	evidential := p.rulesOzh["default_particle"]
	if evidential == "" {
		evidential = "tho"
	}
	if kind != SentDeclarative {
		if qp := p.rulesOzh["question_particle"]; qp != "" {
			evidential = qp
		}
	} else if verb.ConceptKey == "ver" {
		if pp := p.rulesOzh["perception_particle"]; pp != "" {
			evidential = pp
		}
	}

	return &SentenceIR{
		Kind:           kind,
		Negated:        negated,
		Evidential:     evidential,
		Interrogative:  interr,
		Verb: VerbIR{
			ConceptKey: verb.ConceptKey,
			Tense:      verb.Tense,
			Person:     verb.Person,
			Number:     verb.NumberGram,
		},
		Subject:        subject,
		Object:         object,
		TemporalPhrase: temporalNP,
	}, nil
}

func possConceptKey(person, number string) string {
	switch person + number {
	case "1s":
		return "1s"
	case "2s":
		return "2s"
	case "3s":
		return "3s"
	case "1p":
		return "1p_incl"
	case "2p":
		return "2p"
	default:
		return "3p"
	}
}

func JoinWordsClean(parts []string) string {
	var clean []string
	for _, s := range parts {
		if t := strings.TrimSpace(s); t != "" {
			clean = append(clean, t)
		}
	}
	return strings.Join(clean, " ")
}
