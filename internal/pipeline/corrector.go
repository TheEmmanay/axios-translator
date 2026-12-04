package pipeline

import (
    "axios-translator/internal/db"
    "strings"
)

type SpellCorrection struct {
    Original  string `json:"original"`
    Corrected string `json:"corrected"`
    Distance  int    `json:"distance"`
    StartPos  int    `json:"start_pos"`
}

type vocabCandidate struct {
    Surface       string
    Folded        string
    IsContentWord bool
    IsFiniteVerb  bool
    IsInf         bool
    IsAuxIr       bool
}

// LevenshteinRunes calcula la distancia de edición exacta sobre runas UTF-8.
func LevenshteinRunes(a, b string) int {
    ra := []rune(a)
    rb := []rune(b)
    m, n := len(ra), len(rb)
    dp := make([]int, n+1)
    for j := 0; j <= n; j++ {
        dp[j] = j
    }
    for i := 1; i <= m; i++ {
        prev := dp[0]
        dp[0] = i
        for j := 1; j <= n; j++ {
            cur := dp[j]
            cost := 1
            if ra[i-1] == rb[j-1] {
                cost = 0
            }
            del := dp[j] + 1
            ins := dp[j-1] + 1
            sub := prev + cost
            best := del
            if ins < best {
                best = ins
            }
            if sub < best {
                best = sub
            }
            dp[j] = best
            prev = cur
        }
    }
    return dp[n]
}

// spanishOrthographicDistance aplica equivalencia fonográfica española (k/q sin u ante e/i)
// para evitar falsos positivos como 'keremos' -> 'seremos' o 'qeremos' -> 'veremos'.
func spanishOrthographicDistance(inputFolded, candFolded string) int {
    d := LevenshteinRunes(inputFolded, candFolded)
    alt := inputFolded
    if strings.Contains(alt, "ke") || strings.Contains(alt, "ki") {
        alt = strings.ReplaceAll(alt, "ke", "que")
        alt = strings.ReplaceAll(alt, "ki", "qui")
    }
    if strings.Contains(alt, "qe") || strings.Contains(alt, "qi") {
        alt = strings.ReplaceAll(alt, "qe", "que")
        alt = strings.ReplaceAll(alt, "qi", "qui")
    }
    if alt != inputFolded {
        if dAlt := LevenshteinRunes(alt, candFolded); dAlt < d {
            d = dAlt
        }
    }
    return d
}

// CorrectTokens corrige errores tipográficos contra el vocabulario español almacenado
// en SQLite, preservando palabras válidas y respetando palabras fuera de dominio.
func CorrectTokens(
    tokens []Token,
    forms []db.SpanishLexicalForm,
    stems []db.VerbStem,
    suffixes []db.VerbSuffixRule,
    irregulars []db.VerbIrregular,
    unsupported map[string]string,
) ([]Token, []SpellCorrection) {
    exactSet := make(map[string]bool)
    foldedSet := make(map[string]bool)
    var candidates []vocabCandidate
    seenCand := make(map[string]bool)

    addVocab := func(surface, folded string, isContent, isFinite, isInf, isAuxIr bool) {
        if strings.Contains(surface, " ") {
            return
        }
        exactSet[surface] = true
        foldedSet[folded] = true
        if !seenCand[folded] {
            seenCand[folded] = true
            candidates = append(candidates, vocabCandidate{
                Surface:       surface,
                Folded:        folded,
                IsContentWord: isContent,
                IsFiniteVerb:  isFinite,
                IsInf:         isInf,
                IsAuxIr:       isAuxIr,
            })
        }
    }

    for _, f := range forms {
        addVocab(f.SurfaceForm, f.FoldedForm, f.IsContentWord, false, false, false)
    }
    for _, irr := range irregulars {
        isInf := irr.Tense == "inf"
        addVocab(irr.SurfaceForm, irr.FoldedForm, !irr.IsAuxIr, !isInf, isInf, irr.IsAuxIr)
    }
    for _, st := range stems {
        for _, suf := range suffixes {
            if st.VerbClass != suf.VerbClass {
                continue
            }
            activeStem := st.Stem
            activeFolded := st.FoldedStem
            if suf.Tense == "past" && suf.Person == "1" && suf.NumberGram == "s" && st.AltPreterite1sStem != "" {
                activeStem = st.AltPreterite1sStem
                activeFolded = FoldAccentsKeepEnie(st.AltPreterite1sStem)
            }
            isInf := suf.Tense == "inf"
            addVocab(activeStem+suf.Ending, activeFolded+suf.FoldedEnding, true, !isInf, isInf, false)
        }
    }

    var out []Token
    var corrections []SpellCorrection

    for _, tok := range tokens {
        if tok.Type != TokWord {
            out = append(out, tok)
            continue
        }

        // 1. No alterar palabras válidas exactas o plegadas
        if exactSet[tok.Lexeme] || foldedSet[tok.Folded] {
            out = append(out, tok)
            continue
        }

        // 2. No mutar palabras reales conocidas fuera del manual (ej. "armas", "tienen")
        if _, isUnsup := unsupported[tok.Folded]; isUnsup {
            out = append(out, tok)
            continue
        }

        runeLen := len([]rune(tok.Folded))
        if runeLen <= 2 {
            out = append(out, tok)
            continue
        }
        maxDist := 1
        if runeLen >= 7 {
            maxDist = 2
        }

        bestDist := maxDist + 1
        var bestCand *vocabCandidate

        for i := range candidates {
            cand := &candidates[i]
            candLen := len([]rune(cand.Folded))
            diffLen := runeLen - candLen
            if diffLen < 0 {
                diffLen = -diffLen
            }
            if diffLen > maxDist {
                continue
            }

            dist := spanishOrthographicDistance(tok.Folded, cand.Folded)
            if dist > maxDist {
                continue
            }

            isBetter := false
            if bestCand == nil || dist < bestDist {
                isBetter = true
            } else if dist == bestDist {
                if cand.IsContentWord != bestCand.IsContentWord {
                    isBetter = cand.IsContentWord
                } else if bestCand.IsInf && cand.IsFiniteVerb {
                    isBetter = true
                } else if strings.HasSuffix(tok.Folded, "rn") && strings.HasSuffix(cand.Folded, "ran") && !strings.HasSuffix(bestCand.Folded, "ran") {
                    isBetter = true
                } else if strings.HasPrefix(cand.Folded, tok.Folded) && !strings.HasPrefix(bestCand.Folded, tok.Folded) {
                    // Letras omitidas al final (error frecuente: "ustede" → "ustedes", no "usted").
                    isBetter = true
                }
            }
            if isBetter {
                bestDist = dist
                bestCand = cand
            }
        }

        if bestCand != nil {
            correctedTok := tok
            correctedTok.OrigLexeme = tok.Lexeme
            correctedTok.Lexeme = bestCand.Surface
            correctedTok.Folded = bestCand.Folded
            correctedTok.Corrected = true
            out = append(out, correctedTok)

            corrections = append(corrections, SpellCorrection{
                Original:  tok.Lexeme,
                Corrected: bestCand.Surface,
                Distance:  bestDist,
                StartPos:  tok.StartPos,
            })
        } else {
            out = append(out, tok)
        }
    }

    out = mergeMultiWordForms(out, forms)
    return out, corrections
}

func mergeMultiWordForms(tokens []Token, forms []db.SpanishLexicalForm) []Token {
    multiMap := make(map[string]db.SpanishLexicalForm)
    maxWords := 1
    for _, f := range forms {
        parts := strings.Fields(f.FoldedForm)
        if len(parts) > 1 {
            multiMap[f.FoldedForm] = f
            if len(parts) > maxWords {
                maxWords = len(parts)
            }
        }
    }
    if maxWords == 1 {
        return tokens
    }

    var merged []Token
    i := 0
    for i < len(tokens) {
        matched := false
        for span := maxWords; span >= 2; span-- {
            if i+span > len(tokens) {
                continue
            }
            allWords := true
            var parts []string
            for k := 0; k < span; k++ {
                if tokens[i+k].Type != TokWord {
                    allWords = false
                    break
                }
                parts = append(parts, tokens[i+k].Folded)
            }
            if !allWords {
                continue
            }
            phrase := strings.Join(parts, " ")
            if f, ok := multiMap[phrase]; ok {
                merged = append(merged, Token{
                    Type:     TokWord,
                    Lexeme:   f.SurfaceForm,
                    Folded:   f.FoldedForm,
                    StartPos: tokens[i].StartPos,
                    EndPos:   tokens[i+span-1].EndPos,
                })
                i += span
                matched = true
                break
            }
        }
        if !matched {
            merged = append(merged, tokens[i])
            i++
        }
    }
    return merged
}