package alien

import (
	"fmt"
	"strconv"
	"strings"
)

// FormatAlienNumber convierte un entero (0..9999) a la representación posicional
// de la lengua indicada usando exclusivamente la base, separador y dígitos de SQLite.
func FormatAlienNumber(val int, baseStr string, sep string, intToWord map[int]string) (string, error) {
	if val < 0 || val > 9999 {
		return "", fmt.Errorf("número fuera de rango (0..9999): %d", val)
	}
	base, err := strconv.Atoi(baseStr)
	if err != nil || base < 2 {
		return "", fmt.Errorf("base numérica inválida %q: %w", baseStr, err)
	}
	if val == 0 {
		w, ok := intToWord[0]
		if !ok {
			return "", fmt.Errorf("dígito 0 no definido en BD")
		}
		return w, nil
	}

	var digits []int
	cur := val
	for cur > 0 {
		digits = append(digits, cur%base)
		cur /= base
	}

	parts := make([]string, len(digits))
	for i := len(digits) - 1; i >= 0; i-- {
		w, ok := intToWord[digits[i]]
		if !ok {
			return "", fmt.Errorf("dígito %d no definido en BD para base %d", digits[i], base)
		}
		parts[len(digits)-1-i] = w
	}
	return strings.Join(parts, sep), nil
}

// ParseAlienNumber convierte una cadena numérica alienígena (ej. "mok-ra", "ois-ulo")
// de vuelta a entero decimal y verifica validez de cada dígito.
func ParseAlienNumber(token string, baseStr string, sep string, wordToInt map[string]int) (int, error) {
	base, err := strconv.Atoi(baseStr)
	if err != nil || base < 2 {
		return 0, fmt.Errorf("base numérica inválida %q", baseStr)
	}
	parts := strings.Split(token, sep)
	total := 0
	for _, p := range parts {
		if p == "" {
			return 0, fmt.Errorf("numeral mal formado con separador vacío: %q", token)
		}
		d, ok := wordToInt[p]
		if !ok {
			return 0, fmt.Errorf("dígito desconocido %q en numeral %q", p, token)
		}
		total = total*base + d
	}
	return total, nil
}
