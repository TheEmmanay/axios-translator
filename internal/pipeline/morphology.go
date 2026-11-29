package pipeline

import (
    "axios-translator/internal/db"
    "strings"
)

type VerbCandidate struct {
    ConceptKey string `json:"concept_key"`
    Lemma      string `json:"lemma"`
    Tense      Tense  `json:"tense"`
    Person     string `json:"person"`
    NumberGram string `json:"number"`
    IsInf      bool   `json:"is_inf"`
    IsAuxIr    bool   `json:"is_aux_ir"`
    ExactMatch bool   `json:"exact_match"`
}

type VerbAnalyzer struct {
    stems      []db.VerbStem
    suffixes   []db.VerbSuffixRule
    irregulars []db.VerbIrregular
}

func NewVerbAnalyzer(stems []db.VerbStem, suffixes []db.VerbSuffixRule, irregulars []db.VerbIrregular) *VerbAnalyzer {
    return &VerbAnalyzer{
        stems:      stems,
        suffixes:   suffixes,
        irregulars: irregulars,
    }
}

// AnalyzeWord obtiene los posibles análisis morfológicos (raíz/concepto, persona, número, tiempo)
// dando prioridad a coincidencias exactas cuando el usuario escribió tildes explícitas.
func (va *VerbAnalyzer) AnalyzeWord(tok Token) []VerbCandidate {
    if tok.Type != TokWord {
        return nil
    }

    var exactCands []VerbCandidate
    var foldedCands []VerbCandidate

    for _, irr := range va.irregulars {
        if irr.SurfaceForm == tok.Lexeme {
            exactCands = append(exactCands, VerbCandidate{
                ConceptKey: irr.ConceptKey,
                Lemma:      irr.Lemma,
                Tense:      Tense(irr.Tense),
                Person:     irr.Person,
                NumberGram: irr.NumberGram,
                IsInf:      irr.Tense == "inf",
                IsAuxIr:    irr.IsAuxIr,
                ExactMatch: true,
            })
        } else if irr.FoldedForm == tok.Folded {
            foldedCands = append(foldedCands, VerbCandidate{
                ConceptKey: irr.ConceptKey,
                Lemma:      irr.Lemma,
                Tense:      Tense(irr.Tense),
                Person:     irr.Person,
                NumberGram: irr.NumberGram,
                IsInf:      irr.Tense == "inf",
                IsAuxIr:    irr.IsAuxIr,
                ExactMatch: false,
            })
        }
    }

    for _, st := range va.stems {
        for _, suf := range va.suffixes {
            if st.VerbClass != suf.VerbClass {
                continue
            }
            activeStem := st.Stem
            activeFolded := st.FoldedStem
            if suf.Tense == "past" && suf.Person == "1" && suf.NumberGram == "s" && st.AltPreterite1sStem != "" {
                activeStem = st.AltPreterite1sStem
                activeFolded = FoldAccentsKeepEnie(st.AltPreterite1sStem)
            }

            fullExact := activeStem + suf.Ending
            fullFolded := activeFolded + suf.FoldedEnding
            lemma := st.Stem + st.VerbClass

            if fullExact == tok.Lexeme {
                exactCands = append(exactCands, VerbCandidate{
                    ConceptKey: st.ConceptKey,
                    Lemma:      lemma,
                    Tense:      Tense(suf.Tense),
                    Person:     suf.Person,
                    NumberGram: suf.NumberGram,
                    IsInf:      suf.Tense == "inf",
                    ExactMatch: true,
                })
            } else if fullFolded == tok.Folded {
                foldedCands = append(foldedCands, VerbCandidate{
                    ConceptKey: st.ConceptKey,
                    Lemma:      lemma,
                    Tense:      Tense(suf.Tense),
                    Person:     suf.Person,
                    NumberGram: suf.NumberGram,
                    IsInf:      suf.Tense == "inf",
                    ExactMatch: false,
                })
            }
        }
    }

    // Si el token contiene tilde explícita, exigir coincidencia exacta; si omitió tildes (ej. "envio"),
    // conservar ambos análisis (1s presente "envío" y 3s pasado "envió") para desambiguar con el sujeto.
    if tok.Lexeme != tok.Folded && len(exactCands) > 0 {
        return dedupVerbCandidates(exactCands)
    }
    combined := append(exactCands, foldedCands...)
    return dedupVerbCandidates(combined)
}

func dedupVerbCandidates(in []VerbCandidate) []VerbCandidate {
    seen := make(map[string]bool)
    var out []VerbCandidate
    for _, c := range in {
        key := strings.Join([]string{c.ConceptKey, string(c.Tense), c.Person, c.NumberGram}, "|")
        if !seen[key] {
            seen[key] = true
            out = append(out, c)
        }
    }
    return out
}