package tests

import (
	"context"
	"testing"
)

// Regresiones corregidas antes de la sustentación:
//   - clíticos lo/la/los/las ante verbo sin sujeto explícito ("Ya los escuchamos", señal del día 6)
//   - adverbio "mañana" (forma plegada con ñ)
func TestRegressionCliticsAndManana(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	cases := []struct {
		input string
		wantK string
		wantO string
	}{
		{"Ya los escuchamos.", "anul iresh rhuok", "ʔoka nem tho ʔenka oruvi"},
		{"Los vimos.", "anul iresh korok", "ʔoka ʔim zi ʔenka oruvi"},
		{"La quieren.", "iresh ir thal", "lom tho oruvi oru"},
		{"Mañana vendrán.", "iresh vinime", "venu sur tho oruvi"},
		{"manana vendran", "iresh vinime", "venu sur tho oruvi"},
		// El artículo sigue funcionando cuando va seguido de un sustantivo
		{"La nave llegó.", "kum vinok", "ʔoka sur tho gor"},
		{"Los mensajes llegaron.", "ombraesh vinok", "ʔoka sur tho vesh"},
	}
	for _, tc := range cases {
		kOut, kOK, kDet, oOut, oOK, oDet := runFullPipeline(t, ctx, repo, tc.input)
		if !kOK || kOut != tc.wantK {
			t.Errorf("%q Kethari: got %q (valid=%v, %s), want %q", tc.input, kOut, kOK, kDet, tc.wantK)
		}
		if !oOK || oOut != tc.wantO {
			t.Errorf("%q Ozh: got %q (valid=%v, %s), want %q", tc.input, oOut, oOK, oDet, tc.wantO)
		}
	}
}

// Criterio 18: qué significaba "teka" en una fecha anterior y posterior a la corrección v0.8.
func TestLexiconMeaningAtDate(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, true)
	defer cleanup()
	ctx := context.Background()

	before, err := repo.LookupLexiconAtDate(ctx, "teka", "2026-03-10T23:59:59Z")
	if err != nil {
		t.Fatalf("LookupLexiconAtDate antes: %v", err)
	}
	if len(before) != 1 || before[0].ConceptKey != "tierra" {
		t.Errorf("antes de v0.8 'teka' debía significar 'tierra', obtenido %+v", before)
	}

	after, err := repo.LookupLexiconAtDate(ctx, "teka", "2999-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("LookupLexiconAtDate después: %v", err)
	}
	if len(after) != 1 || after[0].ConceptKey != "territorio_reclamado" {
		t.Errorf("después de v0.8 'teka' debía significar 'territorio reclamado', obtenido %+v", after)
	}
}

// Errores reportados en pruebas manuales:
//   - "ustede" se corregía a "usted" (empate) y terminaba como objeto de "venir"
//   - un verbo intransitivo aceptaba un objeto que no concuerda
func TestRegressionTruncatedTypoAndIntransitive(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	kOut, kOK, _, oOut, oOK, _ := runFullPipeline(t, ctx, repo, "¿Cuándo vendrán ustede?")
	if !kOK || kOut != "kom ulesh vinime ka" || !oOK || oOut != "venu ʔasur mar shavi wem" {
		t.Errorf("ustede: got K=%q(%v) O=%q(%v)", kOut, kOK, oOut, oOK)
	}

	for _, in := range []string{"¿Cuándo vendrán tú?", "Ellos llegan usted."} {
		kOut, kOK, _, oOut, oOK, _ := runFullPipeline(t, ctx, repo, in)
		if kOK || oOK {
			t.Errorf("%q debía bloquearse (intransitivo con objeto), got K=%q O=%q", in, kOut, oOut)
		}
	}
}
