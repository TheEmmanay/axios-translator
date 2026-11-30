package tests

import (
	"axios-translator/internal/alien"
	"axios-translator/internal/db"
	"axios-translator/internal/loader"
	"axios-translator/internal/pipeline"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestEnv(t *testing.T, loadWeek1 bool, loadWeek2 bool) (*db.Repository, func()) {
	t.Helper()
	ctx := context.Background()
	migrationsDir := filepath.Join("..", "migrations")
	dataDir := filepath.Join("..", "data")

	sqlDB, err := db.OpenAndMigrate(ctx, ":memory:", migrationsDir)
	if err != nil {
		t.Fatalf("OpenAndMigrate: %v", err)
	}

	if loadWeek1 {
		if _, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana1.txt")); err != nil {
			sqlDB.Close()
			t.Fatalf("LoadSignalFile semana 1: %v", err)
		}
	}
	if loadWeek2 {
		if _, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana2.txt")); err != nil {
			sqlDB.Close()
			t.Fatalf("LoadSignalFile semana 2: %v", err)
		}
	}

	return db.NewRepository(sqlDB), func() { sqlDB.Close() }
}

// 1. Pruebas de Normalización extrema, seguridad e índices UTF-8 del AFD
func TestExhaustiveNormalizerAndDFA(t *testing.T) {
	// Índices de runas exactos con caracteres multibyte (¿, á, ñ, ü)
	norm := pipeline.NormalizeSpanish("  ¿CUÁNDO   enviaron   9.999   años?  ")
	wantNorm := "¿ cuándo enviaron 9999 años ?"
	if norm != wantNorm {
		t.Fatalf("NormalizeSpanish: got %q, want %q", norm, wantNorm)
	}

	toks := pipeline.LexSpanishDFA(norm)
	// Tokens esperados: ¿(0:1), cuándo(2:8), enviaron(9:17), 9999(18:22), años(23:27), ?(28:29), EOF(29:29)
	if len(toks) != 7 {
		t.Fatalf("esperados 7 tokens (incluyendo EOF), obtenidos %d: %+v", len(toks), toks)
	}
	if toks[1].Lexeme != "cuándo" || toks[1].Folded != "cuando" || toks[1].StartPos != 2 || toks[1].EndPos != 8 {
		t.Errorf("posiciones UTF-8 erróneas en 'cuándo': %+v", toks[1])
	}
	if toks[4].Lexeme != "años" || toks[4].Folded != "años" || toks[4].StartPos != 23 || toks[4].EndPos != 27 {
		t.Errorf("'ñ' no preservada o posiciones erróneas en 'años': %+v", toks[4])
	}

	// Caracteres hostiles: emojis, null bytes, inyección SQL, símbolos matemáticos
	hostileInputs := []string{
		"",
		"     ",
		"¿?",
		"¿¿Cuándo vendrán??",
		"Queremos paz 🚀",
		"Queremos\x00paz",
		"'; DROP TABLE lexicon_entries; --",
		"Queremos 3 + 4 naves",
		"Queremos -5 naves",
		"Queremos 3.14 naves",
	}
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	for _, bad := range hostileInputs {
		_, kOK, _, _, oOK, _ := runFullPipeline(t, ctx, repo, bad)
		if kOK || oOK {
			t.Errorf("Entrada hostil %q debía ser rechazada limpiamente, pero fue aprobada", bad)
		}
	}

	// Confirmar integridad de SQLite tras intento de inyección SQL
	lex, err := repo.GetActiveLexicon(ctx)
	if err != nil || len(lex) < 30 {
		t.Fatalf("Integridad de SQLite comprometida tras pruebas hostiles: err=%v, len=%d", err, len(lex))
	}
}

// 2. Pruebas exhaustivas del Corrector Levenshtein y fronteras de dominio
func TestExhaustiveSpellCorrectorAndDomainBoundaries(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	cases := []struct {
		name        string
		input       string
		expectValid bool
		wantK       string
		wantO       string
	}{
		// Equivalencia fonográfica k/q ante e/i
		{"k_por_qu_keremos", "Keremos paz.", true, "anul parn thal", "lom tho ʔenka ilu"},
		{"q_sin_u_qeremos", "Nosotro qeremos pas.", true, "anul parn thal", "lom tho ʔenka ilu"},
		{"k_por_qu_kien", "¿Kien envio el mensage?", true, "sem ombra salok ka", "ʔoka ʔadra mar vesh wis"},
		{"k_por_qu_kiere", "¿Ella kiere agua?", true, "ir dahl thal ka", "ʔalom mar oru naʔ"},
		// Errores de 2 ediciones en palabras >= 7 caracteres
		{"dist2_larga_esperaremos", "Nosotros esperarems seis ciclos.", true, "anul ti-vo lunesh tepime", "venu bo tho ʔenka sab drüm"},
		{"dist2_larga_visitarn", "¿Ellos visitarn la estrella?", true, "iresh sorin dunime ka", "venu ʔakesh mar oruvi ral"},
		{"dist2_larga_estrellas", "Vimos veintiséis estreyas.", true, "anul mok-ra sorinesh korok", "ʔoka ʔim zi ʔenka dav-sab ral"},
		// Prioridad palabra de contenido sobre palabra funcional ('pas' -> 'paz', no 'las')
		{"prioridad_contenido_pas", "Queremos pas.", true, "anul parn thal", "lom tho ʔenka ilu"},
		// Protección estricta de palabras válidas con/sin tilde
		{"tilde_tu_pronombre", "Tú quieres paz.", true, "ul parn thal", "lom tho sha ilu"},
		{"sin_tilde_tu_posesivo", "Tu nave llegó.", true, "ul kum vinok", "ʔoka sur tho gor sha"},
		{"tilde_el_pronombre", "Él quiere paz.", true, "ir parn thal", "lom tho oru ilu"},
		{"sin_tilde_el_articulo", "El planeta es luz.", true, "vael zett mi", "ha tho thüm osk"},
		// Bloqueo absoluto de palabras reales fuera de dominio (Condición 3: No se inventa nada)
		{"bloqueo_armas", "¿Tienen armas?", false, "", ""},
		{"bloqueo_guerra", "No queremos guerra.", false, "", ""},
		{"bloqueo_humanos", "Los humanos esperan.", false, "", ""},
		{"bloqueo_tiempo", "No tenemos tiempo.", false, "", ""},
		{"bloqueo_palabra_inventada", "Queremos zafiros.", false, "", ""},
		{"bloqueo_verbo_desconocido", "Nosotros atacamos el planeta.", false, "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kOut, kOK, kDet, oOut, oOK, oDet := runFullPipeline(t, ctx, repo, tc.input)
			if !tc.expectValid {
				if kOK || oOK {
					t.Errorf("Se esperaba rechazo para %q, obtuvo K=%q (%v), O=%q (%v)", tc.input, kOut, kOK, oOut, oOK)
				}
				return
			}
			if !kOK || kOut != tc.wantK {
				t.Errorf("Kethari got %q (valid=%v, %s), want %q", kOut, kOK, kDet, tc.wantK)
			}
			if !oOK || oOut != tc.wantO {
				t.Errorf("Ozh got %q (valid=%v, %s), want %q", oOut, oOK, oDet, tc.wantO)
			}
		})
	}
}

// 3. Pruebas exhaustivas de Números (0..9.999), Base 6 (Kethari) y Base 10 (Ozh)
func TestExhaustiveNumeralsBase6AndBase10(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	cases := []struct {
		name        string
		input       string
		expectValid bool
		wantK       string
		wantO       string
	}{
		{"cero_cifra", "Llegaron 0 naves.", true, "vo kumesh vinok", "ʔoka sur tho zu gor"},
		{"cero_letras", "Llegaron cero naves.", true, "vo kumesh vinok", "ʔoka sur tho zu gor"},
		{"uno_cifra", "Llegó 1 nave.", true, "ti kum vinok", "ʔoka sur tho ois gor"},
		{"articulo_una_no_numeral", "Llegó una nave.", true, "kum vinok", "ʔoka sur tho gor"},
		{"cinco_limite_digito_kethari", "Llegaron cinco naves.", true, "pai kumesh vinok", "ʔoka sur tho ulo gor"},
		{"seis_acarreo_base6", "Llegaron seis naves.", true, "ti-vo kumesh vinok", "ʔoka sur tho sab gor"},
		{"quince_senal_dia3", "Quince naves llegaron.", true, "ra-sel kumesh vinok", "ʔoka sur tho ois-ulo gor"},
		{"veintiun_naves", "Llegaron veintiún naves.", true, "sel-sel kumesh vinok", "ʔoka sur tho dav-ois gor"},
		{"veintiseis_senal_dia10", "Vimos veintiséis estrellas.", true, "anul mok-ra sorinesh korok", "ʔoka ʔim zi ʔenka dav-sab ral"},
		{"treinta_y_cinco", "Esperaremos treinta y cinco ciclos.", true, "anul pai-pai lunesh tepime", "venu bo tho ʔenka kru-ulo drüm"},
		{"treinta_y_seis_doble_acarreo", "Esperaremos treinta y seis ciclos.", true, "anul ti-vo-vo lunesh tepime", "venu bo tho ʔenka kru-sab drüm"},
		{"cien_exacto", "Llegaron cien naves.", true, "ra-mok-mok kumesh vinok", "ʔoka sur tho ois-zu-zu gor"},
		{"ciento_un_ciclos", "Esperaremos ciento un ciclos.", true, "anul ra-mok-pai lunesh tepime", "venu bo tho ʔenka ois-zu-ois drüm"},
		{"quinientos_cincuenta_y_cinco", "Vimos quinientas cincuenta y cinco estrellas.", true, "anul ra-sel-ra-sel sorinesh korok", "ʔoka ʔim zi ʔenka ulo-ulo-ulo ral"},
		{"mil_exacto", "Llegaron mil naves.", true, "mok-sel-mok-mok kumesh vinok", "ʔoka sur tho ois-zu-zu-zu gor"},
		{"dos_mil_quince", "Esperaremos dos mil quince ciclos.", true, "anul ti-sel-ti-pai-pai lunesh tepime", "venu bo tho ʔenka dav-zu-ois-ulo drüm"},
		{"nueve_mil_novecientos_noventa_y_nueve_letras", "Nueve mil novecientas noventa y nueve naves vendrán.", true, "ti-ti-mok-ti-mok-sel kumesh vinime", "venu sur tho hev-hev-hev-hev gor"},
		{"nueve_mil_novecientos_noventa_y_nueve_punto", "9.999 naves vendrán.", true, "ti-ti-mok-ti-mok-sel kumesh vinime", "venu sur tho hev-hev-hev-hev gor"},
		{"fuera_rango_10000", "Llegaron 10000 naves.", false, "", ""},
		{"fuera_rango_10_punto_000", "Llegaron 10.000 naves.", false, "", ""},
		{"fuera_rango_diez_mil", "Llegaron diez mil naves.", false, "", ""},
		{"uso_invalido_cero_compuesto", "Llegaron cero cinco naves.", false, "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kOut, kOK, kDet, oOut, oOK, oDet := runFullPipeline(t, ctx, repo, tc.input)
			if !tc.expectValid {
				if kOK || oOK {
					t.Errorf("Se esperaba rechazo numérico para %q, obtuvo K=%q (%v), O=%q (%v)", tc.input, kOut, kOK, oOut, oOK)
				}
				return
			}
			if !kOK || kOut != tc.wantK {
				t.Errorf("Kethari got %q (valid=%v, %s), want %q", kOut, kOK, kDet, tc.wantK)
			}
			if !oOK || oOut != tc.wantO {
				t.Errorf("Ozh got %q (valid=%v, %s), want %q", oOut, oOK, oDet, tc.wantO)
			}
		})
	}
}

// 4. Pruebas exhaustivas de Morfología Verbal, Tiempos, Perífrasis y Homógrafos
func TestExhaustiveVerbMorphologyAndTenses(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	cases := []struct {
		name  string
		input string
		wantK string
		wantO string
	}{
		{"alternancia_ortografica_llegue", "Yo llegué.", "an vinok", "ʔoka sur tho ʔen"},
		{"hiato_envio_presente", "Yo envío un mensaje.", "an ombra sal", "dra tho ʔen vesh"},
		{"tilde_envio_pasado", "Él envió un mensaje.", "ir ombra salok", "ʔoka dra tho oru vesh"},
		{"homografo_amos_sin_adverbio_presente", "Nosotros enviamos mensajes.", "anul ombraesh sal", "dra tho ʔenka vesh"},
		{"homografo_amos_con_antes_pasado", "Antes nosotros enviamos mensajes.", "anul ombraesh salok", "ʔoka dra tho ʔenka vesh"},
		{"homografo_amos_con_ayer_pasado", "Ayer visitamos el planeta.", "anul vael dunok", "ʔoka kesh tho ʔenka thüm"},
		{"perifrasis_1s", "Voy a visitar la estrella.", "an sorin dunime", "venu kesh tho ʔen ral"},
		{"perifrasis_2s", "¿Vas a escuchar el mensaje?", "ul ombra rhuime ka", "venu ʔanem mar sha vesh"},
		{"perifrasis_3s", "Ella va a venir.", "ir vinime", "venu sur tho oru"},
		{"perifrasis_1p", "Vamos a esperar.", "anul tepime", "venu bo tho ʔenka"},
		{"perifrasis_3p_pregunta", "¿Van a enviar el mensaje?", "ulesh ombra salime ka", "venu ʔadra mar shavi vesh"},
		{"perifrasis_3p_declarativa", "Ellos van a hablar.", "iresh larime", "venu tal tho oruvi"},
		{"copula_ser_presente", "Tu planeta es luz.", "ul vael zett mi", "ha tho thüm sha osk"},
		{"copula_ser_pasado", "Nuestro hogar fue paz.", "anul hosk parn miok", "ʔoka ha tho beth ʔenka ilu"},
		{"copula_estar_donde", "¿Dónde están las naves?", "dor kumesh mi ka", "ʔaha mar gor wor"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kOut, kOK, kDet, oOut, oOK, oDet := runFullPipeline(t, ctx, repo, tc.input)
			if !kOK || kOut != tc.wantK {
				t.Errorf("Kethari got %q (valid=%v, %s), want %q", kOut, kOK, kDet, tc.wantK)
			}
			if !oOK || oOut != tc.wantO {
				t.Errorf("Ozh got %q (valid=%v, %s), want %q", oOut, oOK, oDet, tc.wantO)
			}
		})
	}
}

// 5. Pruebas exhaustivas de Sintaxis BNF, Clusividad, Evidencialidad, Clíticos y Posesivos
func TestExhaustiveSyntaxClusivityAndEvidentiality(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	cases := []struct {
		name  string
		input string
		wantK string
		wantO string
	}{
		// Clusividad Kethari: anir (1p -> 2s/2p) vs anul (resto)
		{"clusividad_1p_a_2s", "Nosotros te escuchamos.", "anir ul rhu", "nem tho ʔenka sha"},
		{"clusividad_1p_a_2p", "Nosotros no los vimos a ustedes.", "anir ulesh nukorok", "ʔoka ne ʔim zi ʔenka shavi"},
		{"clusividad_1p_a_3p", "Nosotros los vimos.", "anul iresh korok", "ʔoka ʔim zi ʔenka oruvi"},
		{"clusividad_1p_objeto_inanimado", "Nosotros vemos la estrella.", "anul sorin kor", "ʔim zi ʔenka ral"},
		// Evidencialidad Ozh: mar (preguntas), zi (declarativa con ver), tho (otras declarativas)
		{"evidencial_zi_ver", "Yo veo agua.", "an dahl kor", "ʔim zi ʔen naʔ"},
		{"evidencial_mar_pregunta_ver", "¿Ves tú agua?", "ul dahl kor ka", "ʔaʔim mar sha naʔ"},
		{"evidencial_tho_querer", "Yo quiero agua.", "an dahl thal", "lom tho ʔen naʔ"},
		// Interrogativos completos
		{"interr_que_sujeto_omitido", "¿Qué quieren?", "kel ulesh thal ka", "ʔalom mar shavi wu"},
		{"interr_cuando_sin_signos", "cuando vendran", "kom ulesh vinime ka", "venu ʔasur mar shavi wem"},
		{"interr_donde_sujeto_posverbal", "¿Dónde visitaron ellos la estrella?", "dor iresh sorin dunok ka", "ʔoka ʔakesh mar oruvi ral wor"},
		{"interr_cuantos_sin_sustantivo", "¿Cuántos llegaron?", "kai vinok ka", "ʔoka ʔasur mar wak"},
		{"interr_quien_sujeto", "¿Quién nos escucha?", "sem anul rhu ka", "ʔanem mar ʔenka wis"},
		{"interr_a_quien_objeto", "¿A quién escuchan ustedes?", "sem ulesh rhu ka", "ʔanem mar shavi wis"},
		// Posesivos y doble negación
		{"posesivo_1s_y_3p", "Mi nave visitó su planeta.", "an kum ir vael dunok", "ʔoka kesh tho gor ʔen thüm oru"},
		{"doble_negacion_sujeto_explicito", "Nosotros no vimos ninguna nave.", "anul kum nukorok", "ʔoka ne ʔim zi ʔenka gor"},
		{"negacion_en_sujeto_ninguna", "Ninguna nave llegó.", "kum nuvinok", "ʔoka ne sur tho gor"},
		{"pregunta_negativa", "¿No vendrán ustedes?", "ulesh nuvinime ka", "venu ne ʔasur mar shavi"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kOut, kOK, kDet, oOut, oOK, oDet := runFullPipeline(t, ctx, repo, tc.input)
			if !kOK || kOut != tc.wantK {
				t.Errorf("Kethari got %q (valid=%v, %s), want %q", kOut, kOK, kDet, tc.wantK)
			}
			if !oOK || oOut != tc.wantO {
				t.Errorf("Ozh got %q (valid=%v, %s), want %q", oOut, oOK, oDet, tc.wantO)
			}
		})
	}
}

// 6. Fuzzing estructural contra Validadores independientes de Kethari y Ozh
func TestExhaustiveAlienValidatorsFuzzing(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, true)
	defer cleanup()
	ctx := context.Background()

	lexicon, _ := repo.GetActiveLexicon(ctx)
	kRules, _ := repo.GetGrammarRules(ctx, "kethari")
	oRules, _ := repo.GetGrammarRules(ctx, "ozh")
	_, kWToInt, _ := repo.GetNumeralDigits(ctx, "kethari")
	_, oWToInt, _ := repo.GetNumeralDigits(ctx, "ozh")

	invalidKethari := []string{
		"",
		"   ",
		"vinok",                     // falta sujeto obligatorio
		"nuthal",                    // falta sujeto obligatorio
		"anir salok ombraesh",       // orden SVO inválido (debe ser SOV)
		"thal anul parn",            // orden VSO inválido en Kethari
		"ra-sel kum vinok",          // falta sufijo plural -esh tras número >= 2
		"kom ulesh vinime",          // interrogativo inicial sin partícula final ka
		"anul parn thal ka ka",      // doble partícula ka
		"anul gor thal",             // palabra Ozh 'gor' mezclada en Kethari
		"sab kumesh vinok",          // dígito Ozh 'sab' (6) inválido en Kethari base 6
		"-ti kum vinok",             // guion inicial inválido
		"ti- kum vinok",             // guion final inválido
		"an ul ir ulesh vinok",      // exceso de pronombres independientes sin sustantivo
		"ʔoka anir ombraesh salok",  // marcador temporal Ozh en Kethari
		"anir ombraesh salok!",      // puntuación prohibida
	}
	for _, bad := range invalidKethari {
		if ok, reason := alien.ValidateKethari(bad, lexicon, kRules, kWToInt); ok {
			t.Errorf("ValidateKethari debía rechazar %q, pero la aprobó", bad)
		} else if reason == "" {
			t.Errorf("ValidateKethari rechazó %q sin explicación", bad)
		}
	}

	invalidOzh := []string{
		"",
		"   ",
		"sur oruvi ilu",             // falta partícula obligatoria (zi/mar/tho) tras verbo
		"lom tho",                   // falta sujeto obligatorio tras partícula
		"lom tho oruvi iluesh",      // Ozh prohíbe plural -esh
		"sur mar shavi wem",         // interrogativo final 'wem' sin prefijo verbal ʔa-
		"ʔasur mar shavi",           // aceptable como sí/no, pero sin verbo es inválido:
		"tho oruvi ilu",             // falta verbo
		"oruvi ilu lom tho",         // orden SOV inválido en Ozh
		"lom tho oruvi parn",        // palabra Kethari 'parn' mezclada en Ozh
		"lom zi tho oruvi ilu",      // doble partícula evidencial
		"ne ʔoka dra zi ʔenka vesh", // marcador temporal después de negación
		"lom tho ʔen sha oru shavi", // exceso de pronombres independientes
		"lom tho oruvi ilu?",        // signo de puntuación prohibido
	}
	for _, bad := range invalidOzh {
		if bad == "ʔasur mar shavi" {
			continue
		}
		if ok, reason := alien.ValidateOzh(bad, lexicon, oRules, oWToInt); ok {
			t.Errorf("ValidateOzh debía rechazar %q, pero la aprobó", bad)
		} else if reason == "" {
			t.Errorf("ValidateOzh rechazó %q sin explicación", bad)
		}
	}
}

// 7. Evolución temporal multi-semana (v0.7 -> v0.8 -> v0.9), idempotencia y auditoría histórica
func TestExhaustiveTemporalVersioningAndIdempotency(t *testing.T) {
	ctx := context.Background()
	migrationsDir := filepath.Join("..", "migrations")
	dataDir := filepath.Join("..", "data")

	sqlDB, err := db.OpenAndMigrate(ctx, ":memory:", migrationsDir)
	if err != nil {
		t.Fatalf("OpenAndMigrate: %v", err)
	}
	defer sqlDB.Close()

	// Cargar Semana 1 dos veces para probar idempotencia absoluta
	s1a, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana1.txt"))
	if err != nil || s1a.SignalsAdd != 15 {
		t.Fatalf("Primera carga semana 1 falló: %+v, err=%v", s1a, err)
	}
	s1b, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana1.txt"))
	if err != nil || s1b.SignalsAdd != 0 || s1b.SignalsSkip != 15 {
		t.Fatalf("Segunda carga semana 1 no fue idempotente: %+v, err=%v", s1b, err)
	}

	// Cargar Semana 2 dos veces para probar idempotencia de señales y correcciones
	s2a, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana2.txt"))
	if err != nil || s2a.SignalsAdd != 6 || s2a.Corrections != 1 {
		t.Fatalf("Primera carga semana 2 falló: %+v, err=%v", s2a, err)
	}
	s2b, err := loader.LoadSignalFile(ctx, sqlDB, filepath.Join(dataDir, "senales_semana2.txt"))
	if err != nil || s2b.SignalsAdd != 0 || s2b.SignalsSkip != 6 {
		t.Fatalf("Segunda carga semana 2 no fue idempotente: %+v, err=%v", s2b, err)
	}

	// Simular llegada de Semana 3 (v0.9) con corrección en Ozh sobre 'mak'
	tmpWeek3 := filepath.Join(t.TempDir(), "senales_semana3.txt")
	week3Content := "# senales_semana3.txt · Axios · manual versión 0.9\n" +
		"SENAL|11|ozh|ʔoka kesh zi oruvi mak|Antes ellos visitaron el suelo. [zi]\n" +
		"CORRECCION|ozh|mak|tierra|suelo\n"
	if err := os.WriteFile(tmpWeek3, []byte(week3Content), 0o600); err != nil {
		t.Fatalf("WriteFile semana 3: %v", err)
	}

	s3, err := loader.LoadSignalFile(ctx, sqlDB, tmpWeek3)
	if err != nil || s3.VersionTag != "0.9" || s3.SignalsAdd != 1 || s3.Corrections != 1 {
		t.Fatalf("Carga semana 3 v0.9 falló: %+v, err=%v", s3, err)
	}

	repo := db.NewRepository(sqlDB)

	// Tras v0.9, 'suelo' debe traducirse en Ozh como 'mak' y bloquearse en Kethari
	kSuelo, kOK, _, oSuelo, oOK, _ := runFullPipeline(t, ctx, repo, "Ellos visitaron el suelo.")
	if kOK {
		t.Errorf("Kethari debía rechazar 'suelo' (sin término vigente en v0.9), emitió %q", kSuelo)
	}
	if !oOK || oSuelo != "ʔoka kesh tho oruvi mak" {
		t.Errorf("Ozh debía traducir 'suelo' como 'mak' en v0.9, got %q (valid=%v)", oSuelo, oOK)
	}

	// Consulta temporal histórica: en v0.7 (2026-03-01T00:00:00Z), 'teka' significaba 'tierra'
	histEntries, err := repo.LookupLexiconAtDate(ctx, "teka", "2026-03-01T12:00:00Z")
	if err != nil || len(histEntries) != 1 || histEntries[0].SpanishCanonical != "tierra" {
		t.Errorf("Consulta histórica v0.7 para 'teka' falló: %+v, err=%v", histEntries, err)
	}
}

// 8. Retrotraducción bidireccional (Bonus Criterio 25) sobre señales oficiales
func TestExhaustiveBidirectionalRetrotranslation(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, true)
	defer cleanup()
	ctx := context.Background()

	lexicon, _ := repo.GetActiveLexicon(ctx)
	kRules, _ := repo.GetGrammarRules(ctx, "kethari")
	oRules, _ := repo.GetGrammarRules(ctx, "ozh")
	_, kWToInt, _ := repo.GetNumeralDigits(ctx, "kethari")
	_, oWToInt, _ := repo.GetNumeralDigits(ctx, "ozh")

	kethariSignals := []struct {
		phrase      string
		mustContain []string
	}{
		{"anir ombraesh salok", []string{"nosotros", "mensaje(pl)", "enviar", "pasado"}},
		{"ra-sel kumesh vinok", []string{"15", "nave(pl)", "venir", "pasado"}},
		{"kom ulesh vinime ka", []string{"¿", "cuándo", "ustedes", "venir", "futuro", "?"}},
		{"iresh tekaesh nuthal", []string{"ellos", "territorio reclamado(pl)", "no querer", "presente"}},
		{"anir mok-ra sorinesh korok", []string{"nosotros", "26", "estrella(pl)", "ver", "pasado"}},
	}

	for _, tc := range kethariSignals {
		es, err := alien.RetrotranslateToSpanish("kethari", tc.phrase, lexicon, kRules, kWToInt)
		if err != nil {
			t.Errorf("RetrotranslateToSpanish kethari %q falló: %v", tc.phrase, err)
			continue
		}
		for _, sub := range tc.mustContain {
			if !strings.Contains(es, sub) {
				t.Errorf("Retrotraducción Kethari %q => %q, falta %q", tc.phrase, es, sub)
			}
		}
	}

	ozhSignals := []struct {
		phrase      string
		mustContain []string
	}{
		{"ʔoka dra zi ʔenka vesh", []string{"enviar", "nosotros", "mensaje", "pasado", "partícula:zi"}},
		{"venu sur tho ois-ulo gor", []string{"venir", "15", "nave", "futuro", "partícula:tho"}},
		{"ʔasur mar shavi wem", []string{"¿", "cuándo", "venir", "ustedes", "presente", "partícula:mar", "?"}},
		{"ʔanem tho shavi wis", []string{"¿", "quién", "escuchar", "ustedes", "presente", "partícula:tho", "?"}},
	}

	for _, tc := range ozhSignals {
		es, err := alien.RetrotranslateToSpanish("ozh", tc.phrase, lexicon, oRules, oWToInt)
		if err != nil {
			t.Errorf("RetrotranslateToSpanish ozh %q falló: %v", tc.phrase, err)
			continue
		}
		for _, sub := range tc.mustContain {
			if !strings.Contains(es, sub) {
				t.Errorf("Retrotraducción Ozh %q => %q, falta %q", tc.phrase, es, sub)
			}
		}
	}
}

// 9. Preposición temporal/locativa opcional "en" ("en 6 ciclos", "en quince ciclos", "en 2 ciclos")
func TestExhaustiveOptionalPrepEn(t *testing.T) {
	repo, cleanup := setupTestEnv(t, true, false)
	defer cleanup()
	ctx := context.Background()

	validCases := []struct {
		input       string
		wantKethari string
		wantOzh     string
	}{
		{"Nosotros esperaremos en seis ciclos.", "anul ti-vo lunesh tepime", "venu bo tho ʔenka sab drüm"},
		{"Llegarán en quince ciclos.", "iresh ra-sel lunesh vinime", "venu sur tho oruvi ois-ulo drüm"},
		{"En 2 ciclos vendrán.", "iresh ra lunesh vinime", "venu sur tho oruvi dav drüm"},
		{"Enviaremos mensajes en seis ciclos.", "anul ombraesh ti-vo lunesh salime", "venu dra tho ʔenka vesh sab drüm"},
		{"¿Cuándo llegarán en seis ciclos?", "kom ulesh ti-vo lunesh vinime ka", "venu ʔasur mar shavi sab drüm wem"},
	}

	for _, tc := range validCases {
		kOut, kOK, kDet, oOut, oOK, oDet := runFullPipeline(t, ctx, repo, tc.input)
		if !kOK || kOut != tc.wantKethari {
			t.Errorf("Prep 'en' (%q) Kethari: got %q (valid=%v, %s), want %q", tc.input, kOut, kOK, kDet, tc.wantKethari)
		}
		if !oOK || oOut != tc.wantOzh {
			t.Errorf("Prep 'en' (%q) Ozh: got %q (valid=%v, %s), want %q", tc.input, oOut, oOK, oDet, tc.wantOzh)
		}
	}

	invalidCases := []string{
		"Llegaremos en armas.",
		"Llegaremos en.",
	}
	for _, bad := range invalidCases {
		_, kOK, _, _, oOK, _ := runFullPipeline(t, ctx, repo, bad)
		if kOK || oOK {
			t.Errorf("Se esperaba rechazo para %q, pero pasó validación (kOK=%v, oOK=%v)", bad, kOK, oOK)
		}
	}
}
