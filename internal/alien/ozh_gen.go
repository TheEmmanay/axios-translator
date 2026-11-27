package alien

import (
	"axios-translator/internal/db"
	"axios-translator/internal/pipeline"
	"fmt"
	"strings"
)

// GenerateOzh sintetiza la traducción al Ozh aplicando las reglas gramaticales
// y el léxico vigente almacenados en SQLite (orden VSO, partícula obligatoria, ʔoka/venu, ne, ʔa-).
func GenerateOzh(
	ir *pipeline.SentenceIR,
	lexicon map[string]db.LexiconEntry,
	rules map[string]string,
	digits map[int]string,
) (string, bool, string) {
	var tokens []string

	// 1. Marcador temporal inicial (ʔoka para pasado, venu para futuro)
	switch ir.Verb.Tense {
	case pipeline.TensePast:
		if m := rules["past_marker"]; m != "" {
			tokens = append(tokens, m)
		}
	case pipeline.TenseFuture:
		if m := rules["future_marker"]; m != "" {
			tokens = append(tokens, m)
		}
	}

	// 2. Negación delante del verbo ("ne")
	if ir.Negated {
		tokens = append(tokens, rules["neg_word"])
	}

	// 3. Verbo con prefijo interrogativo ʔa- si es pregunta
	vEntry, okV := lexicon[ir.Verb.ConceptKey]
	if !okV || vEntry.OzhTerm == nil {
		return "", false, fmt.Sprintf("el verbo %q no tiene término vigente en Ozh", ir.Verb.ConceptKey)
	}
	verbForm := *vEntry.OzhTerm
	if ir.Kind != pipeline.SentDeclarative {
		verbForm = rules["question_prefix"] + verbForm
	}
	tokens = append(tokens, verbForm)

	// 4. Partícula evidencial obligatoria justo después del verbo (zi | mar | tho)
	particle := ir.Evidential
	if particle == "" {
		particle = rules["default_particle"]
	}
	tokens = append(tokens, particle)

	// 5. Sujeto obligatorio (en orden VSO)
	if ir.Subject == nil {
		return "", false, "Ozh exige sujeto explícito en toda oración"
	}
	if !ir.Subject.IsInterrFill {
		subjTokens, okS, reasonS := renderOzhNounPhrase(ir.Subject, lexicon, rules, digits)
		if !okS {
			return "", false, reasonS
		}
		tokens = append(tokens, subjTokens...)
	}

	// 6. Objeto directo
	if ir.Object != nil {
		objTokens, okO, reasonO := renderOzhNounPhrase(ir.Object, lexicon, rules, digits)
		if !okO {
			return "", false, reasonO
		}
		tokens = append(tokens, objTokens...)
	}

	// 6b. Complemento temporal/locativo opcional ("en <NP>" -> sin preposición en Ozh)
	if ir.TemporalPhrase != nil {
		tempTokens, okT, reasonT := renderOzhNounPhrase(ir.TemporalPhrase, lexicon, rules, digits)
		if !okT {
			return "", false, reasonT
		}
		tokens = append(tokens, tempTokens...)
	}

	// 7. Palabra interrogativa al final de la oración (con sustantivo asociado si aplica)
	if ir.Interrogative != nil {
		if ir.Interrogative.NounConcept != "" {
			nEntry, okN := lexicon[ir.Interrogative.NounConcept]
			if !okN || nEntry.OzhTerm == nil {
				return "", false, fmt.Sprintf("el sustantivo %q no tiene término vigente en Ozh", ir.Interrogative.NounConcept)
			}
			tokens = append(tokens, *nEntry.OzhTerm)
		}
		iEntry, okI := lexicon[ir.Interrogative.WordConcept]
		if !okI || iEntry.OzhTerm == nil {
			return "", false, fmt.Sprintf("el interrogativo %q no tiene término vigente en Ozh", ir.Interrogative.WordConcept)
		}
		tokens = append(tokens, *iEntry.OzhTerm)
	}

	return strings.Join(tokens, " "), true, "OK"
}

func renderOzhNounPhrase(
	np *pipeline.NounPhraseIR,
	lexicon map[string]db.LexiconEntry,
	rules map[string]string,
	digits map[int]string,
) ([]string, bool, string) {
	var out []string

	// Número delante del sustantivo; Ozh no marca plural en sustantivos
	if np.Quantity != nil {
		numStr, err := FormatAlienNumber(*np.Quantity, rules["numeral_base"], rules["numeral_separator"], digits)
		if err != nil {
			return nil, false, err.Error()
		}
		out = append(out, numStr)
	}

	entry, ok := lexicon[np.ConceptKey]
	if !ok || entry.OzhTerm == nil {
		return nil, false, fmt.Sprintf("el concepto %q carece de término vigente en Ozh (manual v%s)", np.ConceptKey, entry.VersionTag)
	}
	out = append(out, *entry.OzhTerm)

	// Poseedor detrás de lo poseído: "thüm sha" = tu mundo
	if np.PossPerson != "" {
		pKey := possKeyFromPN(np.PossPerson, np.PossNumber)
		pEntry, okP := lexicon[pKey]
		if !okP || pEntry.OzhTerm == nil {
			return nil, false, fmt.Sprintf("el poseedor %q no tiene término vigente en Ozh", pKey)
		}
		out = append(out, *pEntry.OzhTerm)
	}

	return out, true, ""
}
