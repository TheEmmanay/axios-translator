package alien

import (
	"axios-translator/internal/db"
	"axios-translator/internal/pipeline"
	"fmt"
	"strings"
)

// GenerateKethari sintetiza la traducción al Kethari aplicando las reglas gramaticales
// y el léxico vigente almacenados en SQLite (orden SOV, prefijo nu-, sufijos -ok/-ime, -esh, ka).
func GenerateKethari(
	ir *pipeline.SentenceIR,
	lexicon map[string]db.LexiconEntry,
	rules map[string]string,
	digits map[int]string,
) (string, bool, string) {
	var tokens []string

	// 1. Palabra interrogativa inicial (si aplica)
	if ir.Interrogative != nil && !ir.Subject.IsInterrFill {
		iEntry, ok := lexicon[ir.Interrogative.WordConcept]
		if !ok || iEntry.KethariTerm == nil {
			return "", false, fmt.Sprintf("el interrogativo %q no tiene término vigente en Kethari", ir.Interrogative.WordConcept)
		}
		tokens = append(tokens, *iEntry.KethariTerm)

		if ir.Interrogative.NounConcept != "" {
			nTok, okN, reason := renderKethariNounPhrase(&pipeline.NounPhraseIR{
				ConceptKey: ir.Interrogative.NounConcept,
				Plural:     ir.Interrogative.NounPlural,
			}, lexicon, rules, digits)
			if !okN {
				return "", false, reason
			}
			tokens = append(tokens, nTok...)
		}
	}

	// 2. Sujeto obligatorio
	if ir.Subject == nil {
		return "", false, "Kethari exige sujeto explícito en toda oración"
	}
	if ir.Subject.IsInterrFill {
		if ir.Interrogative != nil && ir.Interrogative.WordConcept == "cuantos" && ir.Subject.ConceptKey != "cuantos" {
			iEntry, ok := lexicon["cuantos"]
			if !ok || iEntry.KethariTerm == nil {
				return "", false, "el cuantificador 'cuántos' no tiene término vigente en Kethari"
			}
			tokens = append(tokens, *iEntry.KethariTerm)
		}
	}
	subjTokens, okS, reasonS := renderKethariNounPhrase(ir.Subject, lexicon, rules, digits)
	if !okS {
		return "", false, reasonS
	}
	tokens = append(tokens, subjTokens...)

	// 3. Objeto directo (antes del verbo en orden SOV)
	if ir.Object != nil {
		objTokens, okO, reasonO := renderKethariNounPhrase(ir.Object, lexicon, rules, digits)
		if !okO {
			return "", false, reasonO
		}
		tokens = append(tokens, objTokens...)
	}

	// 3b. Complemento temporal/locativo opcional ("en <NP>" -> sin preposición en Kethari)
	if ir.TemporalPhrase != nil {
		tempTokens, okT, reasonT := renderKethariNounPhrase(ir.TemporalPhrase, lexicon, rules, digits)
		if !okT {
			return "", false, reasonT
		}
		tokens = append(tokens, tempTokens...)
	}

	// 4. Verbo conjugado: [nu-]Raíz[-ok|-ime]
	vEntry, okV := lexicon[ir.Verb.ConceptKey]
	if !okV || vEntry.KethariTerm == nil {
		return "", false, fmt.Sprintf("el verbo %q no tiene término vigente en Kethari", ir.Verb.ConceptKey)
	}
	verbForm := *vEntry.KethariTerm
	if ir.Negated {
		verbForm = rules["neg_prefix"] + verbForm
	}
	switch ir.Verb.Tense {
	case pipeline.TensePast:
		verbForm += rules["past_suffix"]
	case pipeline.TenseFuture:
		verbForm += rules["future_suffix"]
	case pipeline.TensePresent:
		verbForm += rules["present_suffix"]
	}
	tokens = append(tokens, verbForm)

	// 5. Partícula interrogativa final ka
	if ir.Kind != pipeline.SentDeclarative {
		tokens = append(tokens, rules["question_particle"])
	}

	return strings.Join(tokens, " "), true, "OK"
}

func renderKethariNounPhrase(
	np *pipeline.NounPhraseIR,
	lexicon map[string]db.LexiconEntry,
	rules map[string]string,
	digits map[int]string,
) ([]string, bool, string) {
	var out []string

	if np.PossPerson != "" {
		pKey := possKeyFromPN(np.PossPerson, np.PossNumber)
		pEntry, ok := lexicon[pKey]
		if !ok || pEntry.KethariTerm == nil {
			return nil, false, fmt.Sprintf("el poseedor %q no tiene término vigente en Kethari", pKey)
		}
		out = append(out, *pEntry.KethariTerm)
	}

	if np.Quantity != nil {
		numStr, err := FormatAlienNumber(*np.Quantity, rules["numeral_base"], rules["numeral_separator"], digits)
		if err != nil {
			return nil, false, err.Error()
		}
		out = append(out, numStr)
	}

	entry, ok := lexicon[np.ConceptKey]
	if !ok || entry.KethariTerm == nil {
		return nil, false, fmt.Sprintf("el concepto %q carece de término vigente en Kethari (manual v%s)", np.ConceptKey, entry.VersionTag)
	}

	head := *entry.KethariTerm
	isPluralKethari := np.Plural || (np.Quantity != nil && *np.Quantity >= 2)
	if !np.IsPronoun && !np.IsInterrFill && isPluralKethari {
		head += rules["plural_suffix"]
	} else if np.IsInterrFill && np.ConceptKey != "quien" && np.ConceptKey != "cuantos" && isPluralKethari {
		head += rules["plural_suffix"]
	}
	out = append(out, head)

	return out, true, ""
}

func possKeyFromPN(person, number string) string {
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
