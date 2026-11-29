package pipeline

import (
	"fmt"
	"strings"
)

// PipelineTrace almacena la salida intermedia de cada fase para el modo --traza.
type PipelineTrace struct {
	RawInput       string            `json:"raw_input"`
	Normalized     string            `json:"normalized"`
	DFATokens      []Token           `json:"dfa_tokens"`
	Corrections    []SpellCorrection `json:"corrections"`
	PostNumberToks []Token           `json:"post_number_tokens"`
	VerbAnalysis   []VerbCandidate   `json:"verb_analysis"`
	IR             *SentenceIR       `json:"ir"`
	KethariRaw     string            `json:"kethari_raw"`
	KethariValid   bool              `json:"kethari_valid"`
	KethariDetail  string            `json:"kethari_detail"`
	OzhRaw         string            `json:"ozh_raw"`
	OzhValid       bool              `json:"ozh_valid"`
	OzhDetail      string            `json:"ozh_detail"`
}

func formatNP(np *NounPhraseIR) string {
	if np == nil {
		return "—"
	}
	parts := []string{np.ConceptKey}
	if np.IsPronoun {
		parts = append(parts, fmt.Sprintf("pron:%s%s", np.Person, np.Number))
	}
	if np.Clusivity != "" {
		parts = append(parts, "clusividad:"+np.Clusivity)
	}
	if np.Quantity != nil {
		parts = append(parts, fmt.Sprintf("cant=%d", *np.Quantity))
	}
	if np.PossPerson != "" {
		parts = append(parts, fmt.Sprintf("pos=%s%s", np.PossPerson, np.PossNumber))
	}
	if np.Plural {
		parts = append(parts, "pl")
	}
	return strings.Join(parts, " · ")
}

func (t *PipelineTrace) FormatReadable() string {
	var b strings.Builder
	line := strings.Repeat("─", 66)
	b.WriteString("┌" + line + "┐\n")
	b.WriteString(fmt.Sprintf("│ %-64s │\n", "TRAZA INTERNA DEL COMPILADOR AXIOS (8 FASES)"))
	b.WriteString("├" + line + "┤\n")
	b.WriteString(fmt.Sprintf("  [1] Normalizador        : %s\n", t.Normalized))

	var tokStrs []string
	for _, tok := range t.DFATokens {
		if tok.Type == TokEOF {
			continue
		}
		tokStrs = append(tokStrs, fmt.Sprintf("%s(%q)[%d:%d]", tok.Type, tok.Lexeme, tok.StartPos, tok.EndPos))
	}
	b.WriteString(fmt.Sprintf("  [2] AFD Léxico          : %s\n", strings.Join(tokStrs, " ")))

	if len(t.Corrections) == 0 {
		b.WriteString("  [3] Corrector Ortográf. : 0 correcciones (léxico limpio)\n")
	} else {
		b.WriteString(fmt.Sprintf("  [3] Corrector Ortográf. : %d corrección(es) aplicada(s)\n", len(t.Corrections)))
		for _, c := range t.Corrections {
			b.WriteString(fmt.Sprintf("      ▸ %q -> %q (Levenshtein=%d, pos=%d)\n", c.Original, c.Corrected, c.Distance, c.StartPos))
		}
	}

	if len(t.VerbAnalysis) == 0 {
		b.WriteString("  [4] Morfología Verbal   : —\n")
	} else {
		var vStrs []string
		for _, v := range t.VerbAnalysis {
			vStrs = append(vStrs, fmt.Sprintf("%s[lema=%s, tiempo=%s, %s%s]", v.ConceptKey, v.Lemma, v.Tense, v.Person, v.NumberGram))
		}
		b.WriteString(fmt.Sprintf("  [4] Morfología Verbal   : %s\n", strings.Join(vStrs, " | ")))
	}

	if t.IR != nil {
		b.WriteString(fmt.Sprintf("  [5-6] Sintaxis e IR     : tipo=%s | negación=%v | evidencial=%s\n",
			t.IR.Kind, t.IR.Negated, t.IR.Evidential))
		b.WriteString(fmt.Sprintf("      ▸ Verbo             : %s (%s, %s%s)\n",
			t.IR.Verb.ConceptKey, t.IR.Verb.Tense, t.IR.Verb.Person, t.IR.Verb.Number))
		b.WriteString(fmt.Sprintf("      ▸ Sujeto            : %s\n", formatNP(t.IR.Subject)))
		if t.IR.Object != nil {
			b.WriteString(fmt.Sprintf("      ▸ Objeto            : %s\n", formatNP(t.IR.Object)))
		}
		if t.IR.TemporalPhrase != nil {
			b.WriteString(fmt.Sprintf("      ▸ Complemento Temp. : %s\n", formatNP(t.IR.TemporalPhrase)))
		}
		if t.IR.Interrogative != nil {
			b.WriteString(fmt.Sprintf("      ▸ Interrogativo     : %s (sust=%q, obj=%v)\n",
				t.IR.Interrogative.WordConcept, t.IR.Interrogative.NounConcept, t.IR.Interrogative.IsObject))
		}
	}

	b.WriteString(fmt.Sprintf("  [7-8] Kethari           : %q -> válido=%v (%s)\n", t.KethariRaw, t.KethariValid, t.KethariDetail))
	b.WriteString(fmt.Sprintf("  [7-8] Ozh               : %q -> válido=%v (%s)\n", t.OzhRaw, t.OzhValid, t.OzhDetail))
	b.WriteString("└" + line + "┘")
	return b.String()
}
