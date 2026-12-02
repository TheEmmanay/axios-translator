package tests

import (
	"axios-translator/internal/alien"
	"axios-translator/internal/db"
	"axios-translator/internal/loader"
	"axios-translator/internal/pipeline"
	"context"
	"path/filepath"
	"testing"
)

type translationTestCase struct {
	id          int
	week        int
	input       string
	expectValid bool
	wantKethari string
	wantOzh     string
}

func runFullPipeline(t *testing.T, ctx context.Context, repo *db.Repository, input string) (string, bool, string, string, bool, string) {
	t.Helper()
	lexicon, err := repo.GetActiveLexicon(ctx)
	if err != nil {
		t.Fatalf("GetActiveLexicon: %v", err)
	}
	forms, err := repo.GetSpanishLexicalForms(ctx)
	if err != nil {
		t.Fatalf("GetSpanishLexicalForms: %v", err)
	}
	stems, err := repo.GetVerbStems(ctx)
	if err != nil {
		t.Fatalf("GetVerbStems: %v", err)
	}
	suffixes, err := repo.GetVerbSuffixRules(ctx)
	if err != nil {
		t.Fatalf("GetVerbSuffixRules: %v", err)
	}
	irregulars, err := repo.GetVerbIrregulars(ctx)
	if err != nil {
		t.Fatalf("GetVerbIrregulars: %v", err)
	}
	unsupported, err := repo.GetUnsupportedWords(ctx)
	if err != nil {
		t.Fatalf("GetUnsupportedWords: %v", err)
	}
	kRules, err := repo.GetGrammarRules(ctx, "kethari")
	if err != nil {
		t.Fatalf("GetGrammarRules kethari: %v", err)
	}
	oRules, err := repo.GetGrammarRules(ctx, "ozh")
	if err != nil {
		t.Fatalf("GetGrammarRules ozh: %v", err)
	}
	kIntToW, kWToInt, err := repo.GetNumeralDigits(ctx, "kethari")
	if err != nil {
		t.Fatalf("GetNumeralDigits kethari: %v", err)
	}
	oIntToW, oWToInt, err := repo.GetNumeralDigits(ctx, "ozh")
	if err != nil {
		t.Fatalf("GetNumeralDigits ozh: %v", err)
	}

	norm := pipeline.NormalizeSpanish(input)
	toks := pipeline.LexSpanishDFA(norm)
	corrToks, _ := pipeline.CorrectTokens(toks, forms, stems, suffixes, irregulars, unsupported)
	numToks, err := pipeline.ParseSpanishNumbers(corrToks, forms)
	if err != nil {
		return "", false, err.Error(), "", false, err.Error()
	}

	verbAna := pipeline.NewVerbAnalyzer(stems, suffixes, irregulars)
	parser := pipeline.NewParser(numToks, forms, unsupported, lexicon, oRules, verbAna)
	ir, err := parser.ParseOracion()
	if err != nil {
		return "", false, err.Error(), "", false, err.Error()
	}

	kOut, kGenOK, kReason := alien.GenerateKethari(ir, lexicon, kRules, kIntToW)
	kValid, kDetail := false, kReason
	if kGenOK {
		kValid, kDetail = alien.ValidateKethari(kOut, lexicon, kRules, kWToInt)
	}

	oOut, oGenOK, oReason := alien.GenerateOzh(ir, lexicon, oRules, oIntToW)
	oValid, oDetail := false, oReason
	if oGenOK {
		oValid, oDetail = alien.ValidateOzh(oOut, lexicon, oRules, oWToInt)
	}

	return kOut, kValid, kDetail, oOut, oValid, oDetail
}

func TestAxios34PairsAndWeekTransition(t *testing.T) {
	ctx := context.Background()
	migrationsDir := filepath.Join("..", "migrations")
	dataDir := filepath.Join("..", "data")

	sqlDB, err := db.OpenAndMigrate(ctx, ":memory:", migrationsDir)
	if err != nil {
		t.Fatalf("OpenAndMigrate: %v", err)
	}
	defer sqlDB.Close()

	// Cargar señales de la Semana 1 (Manual v0.7)
	sum1, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana1.txt"))
	if err != nil {
		t.Fatalf("LoadSignalFile semana 1: %v", err)
	}
	if sum1.SignalsAdd != 15 {
		t.Fatalf("esperadas 15 señales en semana 1, obtenidas %d", sum1.SignalsAdd)
	}

	repo := db.NewRepository(sqlDB)

	week1Cases := []translationTestCase{
		{1, 1, "Queremos paz.", true, "anul parn thal", "lom tho ʔenka ilu"},
		{2, 1, "Nosotros enviamos mensajes.", true, "anul ombraesh sal", "dra tho ʔenka vesh"},
		{3, 1, "Quince naves llegaron.", true, "ra-sel kumesh vinok", "ʔoka sur tho ois-ulo gor"},
		{4, 1, "Nosotros no los vimos a ustedes.", true, "anir ulesh nukorok", "ʔoka ne ʔim zi ʔenka shavi"},
		{5, 1, "¿Cuándo vendrán ustedes?", true, "kom ulesh vinime ka", "venu ʔasur mar shavi wem"},
		{6, 1, "¿Quién envió el mensaje?", true, "sem ombra salok ka", "ʔoka ʔadra mar vesh wis"},
		{7, 1, "Nosotros esperaremos seis ciclos.", true, "anul ti-vo lunesh tepime", "venu bo tho ʔenka sab drüm"},
		{8, 1, "¿Cuándo llegan?", true, "kom ulesh vin ka", "ʔasur mar shavi wem"},
		{9, 1, "¿Nos escuchan?", true, "ulesh anul rhu ka", "ʔanem mar shavi ʔenka"},
		{10, 1, "¿Van a venir?", true, "ulesh vinime ka", "venu ʔasur mar shavi"},
		{11, 1, "Vamos a enviar un mensaje.", true, "anul ombra salime", "venu dra tho ʔenka vesh"},
		{12, 1, "¿Quieren ustedes agua?", true, "ulesh dahl thal ka", "ʔalom mar shavi naʔ"},
		{13, 1, "¿Vieron nuestro planeta?", true, "ulesh anul vael korok ka", "ʔoka ʔaʔim mar shavi thüm ʔenka"},
		{14, 1, "Tu planeta es luz.", true, "ul vael zett mi", "ha tho thüm sha osk"},
		{15, 1, "Su nave visitó la estrella.", true, "ir kum sorin dunok", "ʔoka kesh tho gor oru ral"},
		{16, 1, "¿Dónde está tu hogar?", true, "dor ul hosk mi ka", "ʔaha mar beth sha wor"},
		{17, 1, "¿Qué quieren ellos?", true, "kel iresh thal ka", "ʔalom mar oruvi wu"},
		{18, 1, "¿Cuántas naves llegaron?", true, "kai kumesh vinok ka", "ʔoka ʔasur mar gor wak"},
		{19, 1, "¿A quién escuchan ustedes?", true, "sem ulesh rhu ka", "ʔanem mar shavi wis"},
		{20, 1, "Ellos no hablan.", true, "iresh nular", "ne tal tho oruvi"},
		{21, 1, "No vimos ninguna nave.", true, "anul kum nukorok", "ʔoka ne ʔim zi ʔenka gor"},
		{22, 1, "Esperaremos dos mil quince ciclos.", true, "anul ti-sel-ti-pai-pai lunesh tepime", "venu bo tho ʔenka dav-zu-ois-ulo drüm"},
		{23, 1, "Vimos veintiséis estrellas.", true, "anul mok-ra sorinesh korok", "ʔoka ʔim zi ʔenka dav-sab ral"},
		{24, 1, "9.999 naves vendrán.", true, "ti-ti-mok-ti-mok-sel kumesh vinime", "venu sur tho hev-hev-hev-hev gor"},
		{25, 1, "Llegaron cero criaturas.", true, "vo yorresh vinok", "ʔoka sur tho zu fen"},
		{26, 1, "¿Cuantos anos tienen?", false, "", ""},
		{27, 1, "¿Kuando bienen?", true, "kom ulesh vin ka", "ʔasur mar shavi wem"},
		{28, 1, "Nosotro qeremos pas.", true, "anul parn thal", "lom tho ʔenka ilu"},
		{29, 1, "¿Visitaron el pnaneta?", true, "ulesh vael dunok ka", "ʔoka ʔakesh mar shavi thüm"},
		{30, 1, "¿Quieren armas?", false, "", ""},
		{31, 1, "¿Quieren tierra?", true, "ulesh teka thal ka", "ʔalom mar shavi mak"},
	}

	for _, tc := range week1Cases {
		kOut, kOK, kDet, oOut, oOK, oDet := runFullPipeline(t, ctx, repo, tc.input)
		if !tc.expectValid {
			if kOK || oOK {
				t.Errorf("Caso #%d (%q): se esperaba rechazo, pero obtuvo K=%q (%v), O=%q (%v)", tc.id, tc.input, kOut, kOK, oOut, oOK)
			}
			continue
		}
		if !kOK || kOut != tc.wantKethari {
			t.Errorf("Caso #%d (%q) Kethari: got %q (valid=%v, %s), want %q", tc.id, tc.input, kOut, kOK, kDet, tc.wantKethari)
		}
		if !oOK || oOut != tc.wantOzh {
			t.Errorf("Caso #%d (%q) Ozh: got %q (valid=%v, %s), want %q", tc.id, tc.input, oOut, oOK, oDet, tc.wantOzh)
		}
	}

	// Incorporar archivo de señales de la Semana 2 (Manual v0.8) SIN recompilar
	sum2, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana2.txt"))
	if err != nil {
		t.Fatalf("LoadSignalFile semana 2: %v", err)
	}
	if sum2.SignalsAdd != 6 || sum2.Corrections != 1 {
		t.Fatalf("esperadas 6 señales y 1 corrección en semana 2, obtenidas %+v", sum2)
	}

	// Caso #32: Tras v0.8, "tierra" ya no tiene término vigente en Kethari, pero Ozh mantiene "mak"
	kOut32, kOK32, _, oOut32, oOK32, _ := runFullPipeline(t, ctx, repo, "¿Quieren tierra?")
	if kOK32 {
		t.Errorf("Caso #32: Kethari debía bloquear 'tierra' tras corrección v0.8 de teka, pero emitió %q", kOut32)
	}
	if !oOK32 || oOut32 != "ʔalom mar shavi mak" {
		t.Errorf("Caso #32 Ozh: got %q (valid=%v), want 'ʔalom mar shavi mak'", oOut32, oOK32)
	}

	// Caso #33: "Ellos no quieren territorios reclamados." -> Kethari válido ("iresh tekaesh nuthal"), Ozh sin término vigente
	kOut33, kOK33, kDet33, oOut33, oOK33, _ := runFullPipeline(t, ctx, repo, "Ellos no quieren territorios reclamados.")
	if !kOK33 || kOut33 != "iresh tekaesh nuthal" {
		t.Errorf("Caso #33 Kethari: got %q (valid=%v, %s), want 'iresh tekaesh nuthal'", kOut33, kOK33, kDet33)
	}
	if oOK33 {
		t.Errorf("Caso #33: Ozh debía retener 'territorios reclamados' sin inventar palabra, pero emitió %q", oOut33)
	}

	// Caso #34: "Antes ellos visitaron nuestro mundo."
	kOut34, kOK34, _, oOut34, oOK34, _ := runFullPipeline(t, ctx, repo, "Antes ellos visitaron nuestro mundo.")
	if !kOK34 || kOut34 != "iresh anul vael dunok" {
		t.Errorf("Caso #34 Kethari: got %q, want 'iresh anul vael dunok'", kOut34)
	}
	if !oOK34 || oOut34 != "ʔoka kesh tho oruvi thüm ʔenka" {
		t.Errorf("Caso #34 Ozh: got %q, want 'ʔoka kesh tho oruvi thüm ʔenka'", oOut34)
	}

	// Verificar consulta temporal histórica de "teka" (Criterio 18)
	lookup, err := repo.LookupWord(ctx, "teka")
	if err != nil {
		t.Fatalf("LookupWord teka: %v", err)
	}
	if len(lookup.Entries) < 2 || len(lookup.Corrections) != 1 {
		t.Errorf("se esperaba historial completo de 'teka' (v0.7 y v0.8) con 1 corrección, obtenido: %+v", lookup)
	}
}

func TestIndependentValidatorsRejectInvalidAlienSentences(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.OpenAndMigrate(ctx, ":memory:", filepath.Join("..", "migrations"))
	if err != nil {
		t.Fatalf("OpenAndMigrate: %v", err)
	}
	defer sqlDB.Close()

	repo := db.NewRepository(sqlDB)
	lexicon, _ := repo.GetActiveLexicon(ctx)
	kRules, _ := repo.GetGrammarRules(ctx, "kethari")
	oRules, _ := repo.GetGrammarRules(ctx, "ozh")
	_, kWToInt, _ := repo.GetNumeralDigits(ctx, "kethari")
	_, oWToInt, _ := repo.GetNumeralDigits(ctx, "ozh")

	invalidKethari := []string{
		"vinok",                 // falta sujeto obligatorio
		"anir salok ombraesh",   // orden SVO inválido (debe ser SOV)
		"ra-sel kum vinok",      // falta sufijo plural -esh tras número >= 2
		"kom ulesh vinime",      // interrogativo inicial sin partícula final ka
		"anul gor thal",         // palabra Ozh 'gor' mezclada en Kethari
	}
	for _, s := range invalidKethari {
		if ok, _ := alien.ValidateKethari(s, lexicon, kRules, kWToInt); ok {
			t.Errorf("Validador Kethari debía rechazar frase inválida: %q", s)
		}
	}

	invalidOzh := []string{
		"sur oruvi ilu",         // falta partícula obligatoria (zi/mar/tho) tras verbo
		"lom tho oruvi iluesh",  // Ozh prohíbe plural -esh
		"sur mar shavi wem",     // interrogativo final 'wem' sin prefijo verbal ʔa-
		"tho oruvi ilu",         // falta verbo
		"lom tho oruvi parn",    // palabra Kethari 'parn' mezclada en Ozh
	}
	for _, s := range invalidOzh {
		if ok, _ := alien.ValidateOzh(s, lexicon, oRules, oWToInt); ok {
			t.Errorf("Validador Ozh debía rechazar frase inválida: %q", s)
		}
	}

	// Bonus Criterio 25: Retrotraducción
	esK, err := alien.RetrotranslateToSpanish("kethari", "anul parn thal", lexicon, kRules, kWToInt)
	if err != nil || esK == "" {
		t.Errorf("Retrotraducción Kethari falló: %v", err)
	}
	esO, err := alien.RetrotranslateToSpanish("ozh", "lom tho oruvi ilu", lexicon, oRules, oWToInt)
	if err != nil || esO == "" {
		t.Errorf("Retrotraducción Ozh falló: %v", err)
	}
}
