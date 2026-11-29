package pipeline

import (
    "regexp"
    "strings"
)

// Único uso permitido de expresiones regulares en el sistema (Sección 5.1):
// normalización de separadores de miles, separación de signos y colapso de espacios.
var (
    reThousandSep = regexp.MustCompile(`\b(\d{1,3})\.(\d{3})\b`)
    rePunctPad    = regexp.MustCompile(`([¿?¡!.,;:])`)
    reMultiSpace  = regexp.MustCompile(`\s+`)
)

// NormalizeSpanish convierte a minúsculas, preserva tildes y ñ para análisis
// morfológico exacto, normaliza miles (9.999 -> 9999) y aísla signos de puntuación.
func NormalizeSpanish(raw string) string {
    s := strings.ToLower(strings.TrimSpace(raw))
    s = reThousandSep.ReplaceAllString(s, `${1}${2}`)
    s = rePunctPad.ReplaceAllString(s, ` $1 `)
    s = reMultiSpace.ReplaceAllString(s, " ")
    return strings.TrimSpace(s)
}

// FoldAccentsKeepEnie elimina marcas diacríticas vocálicas (áéíóúü -> aeiouu)
// conservando la letra 'ñ' intacta.
func FoldAccentsKeepEnie(s string) string {
    var b strings.Builder
    b.Grow(len(s))
    for _, r := range s {
        switch r {
        case 'á', 'à', 'ä', 'â':
            b.WriteRune('a')
        case 'é', 'è', 'ë', 'ê':
            b.WriteRune('e')
        case 'í', 'ì', 'ï', 'î':
            b.WriteRune('i')
        case 'ó', 'ò', 'ö', 'ô':
            b.WriteRune('o')
        case 'ú', 'ù', 'ü', 'û':
            b.WriteRune('u')
        default:
            b.WriteRune(r)
        }
    }
    return b.String()
}