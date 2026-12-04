package main

import (
	"axios-translator/internal/alien"
	"axios-translator/internal/db"
	"axios-translator/internal/loader"
	"axios-translator/internal/pipeline"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

type cliStyle struct {
	enabled bool
}

func newCLIStyle(noColorFlag bool) cliStyle {
	if noColorFlag || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return cliStyle{enabled: false}
	}
	info, err := os.Stdout.Stat()
	if err != nil || (info.Mode()&os.ModeCharDevice) == 0 {
		return cliStyle{enabled: false}
	}
	return cliStyle{enabled: true}
}

func (s cliStyle) wrap(code, text string) string {
	if !s.enabled {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

func (s cliStyle) bold(t string) string    { return s.wrap("1", t) }
func (s cliStyle) dim(t string) string     { return s.wrap("2", t) }
func (s cliStyle) cyan(t string) string    { return s.wrap("1;36", t) }
func (s cliStyle) blue(t string) string    { return s.wrap("1;34", t) }
func (s cliStyle) green(t string) string   { return s.wrap("1;32", t) }
func (s cliStyle) yellow(t string) string  { return s.wrap("1;33", t) }
func (s cliStyle) red(t string) string     { return s.wrap("1;31", t) }
func (s cliStyle) magenta(t string) string { return s.wrap("1;35", t) }

func main() {
	dbPath := flag.String("db", "axios.db", "Ruta a la base de datos SQLite local")
	migrationsDir := flag.String("migrations", "migrations", "Directorio de migraciones SQL")
	noColor := flag.Bool("no-color", false, "Desactiva colores ANSI en la terminal")
	flag.Parse()

	ui := newCLIStyle(*noColor)
	args := flag.Args()
	if len(args) < 1 {
		printUsage(ui)
		os.Exit(1)
	}

	cmd := strings.ToLower(args[0])
	if cmd == "ayuda" || cmd == "help" || cmd == "--help" || cmd == "-h" {
		printUsage(ui)
		return
	}

	ctx := context.Background()
	sqlDB, err := db.OpenAndMigrate(ctx, *dbPath, *migrationsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", ui.red("✗ Error inicializando base de datos:"), err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	repo := db.NewRepository(sqlDB)

	switch cmd {
	case "traducir":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, ui.yellow("Uso: axios traducir \"<pregunta>\" [--traza]"))
			os.Exit(1)
		}
		traceMode := false
		var textParts []string
		for _, a := range args[1:] {
			if a == "--traza" || a == "-traza" {
				traceMode = true
			} else if a == "--no-color" {
				ui.enabled = false
			} else {
				textParts = append(textParts, a)
			}
		}
		rawInput := strings.Join(textParts, " ")
		if err := handleTranslate(ctx, repo, ui, rawInput, traceMode); err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", ui.red("✗ Error:"), err)
			os.Exit(1)
		}

	case "cargar":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, ui.yellow("Uso: axios cargar <archivo>"))
			os.Exit(1)
		}
		summary, err := loader.LoadSignalFile(ctx, sqlDB, args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", ui.red("✗ Error cargando archivo:"), err)
			os.Exit(1)
		}
		bar := strings.Repeat("─", 60)
		fmt.Println(ui.cyan("┌" + bar + "┐"))
		fmt.Printf("%s %s %s\n", ui.cyan("│"), ui.bold("CARGA DE MANUAL / SEÑALES COMPLETADA"), ui.green("[Manual v"+summary.VersionTag+"]"))
		fmt.Println(ui.cyan("├" + bar + "┤"))
		fmt.Printf("  Archivo incorporado   : %s\n", ui.bold(args[1]))
		fmt.Printf("  Señales nuevas        : %s\n", ui.green(fmt.Sprintf("%d", summary.SignalsAdd)))
		fmt.Printf("  Señales duplicadas    : %s\n", ui.dim(fmt.Sprintf("%d", summary.SignalsSkip)))
		fmt.Printf("  Correcciones léxicas  : %s\n", ui.yellow(fmt.Sprintf("%d", summary.Corrections)))
		fmt.Println(ui.cyan("└" + bar + "┘"))

	case "historial":
		since := ""
		if len(args) >= 3 && strings.ToLower(args[1]) == "desde" {
			since = args[2]
		} else if len(args) == 2 {
			since = args[1]
		}
		if err := handleHistory(ctx, repo, ui, since); err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", ui.red("✗ Error consultando historial:"), err)
			os.Exit(1)
		}

	case "palabra":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, ui.yellow("Uso: axios palabra <término>"))
			os.Exit(1)
		}
		// Forma opcional: axios palabra <término> en <YYYY-MM-DD>
		if len(args) >= 4 && strings.ToLower(args[len(args)-2]) == "en" {
			term := strings.Join(args[1:len(args)-2], " ")
			if err := handleWordAtDate(ctx, repo, ui, term, args[len(args)-1]); err != nil {
				fmt.Fprintf(os.Stderr, "%s %v\n", ui.red("✗ Error consultando palabra:"), err)
				os.Exit(1)
			}
			return
		}
		term := strings.Join(args[1:], " ")
		if err := handleWordLookup(ctx, repo, ui, term); err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", ui.red("✗ Error consultando palabra:"), err)
			os.Exit(1)
		}

	case "retrotraducir":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, ui.yellow("Uso: axios retrotraducir <kethari|ozh> \"<frase>\""))
			os.Exit(1)
		}
		if err := handleRetrotranslate(ctx, repo, ui, args[1], strings.Join(args[2:], " ")); err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", ui.red("✗ Error en retrotraducción:"), err)
			os.Exit(1)
		}

	default:
		printUsage(ui)
		os.Exit(1)
	}
}

func printUsage(ui cliStyle) {
	bar := strings.Repeat("═", 68)
	fmt.Println(ui.cyan("╔" + bar + "╗"))
	fmt.Printf("%s  %s\n", ui.cyan("║"), ui.bold("EXPEDIENTE AXIOS · COMPILADOR SIMBÓLICO ESPAÑOL ↔ KETHARI / OZH"))
	fmt.Println(ui.cyan("╚" + bar + "╝"))
	fmt.Println()
	fmt.Println(ui.bold("ÓRDENES DISPONIBLES:"))
	fmt.Printf("  %s\n", ui.green("axios traducir \"<pregunta>\" [--traza]"))
	fmt.Println("      Traduce español a Kethari y Ozh, valida ambas gramáticas y registra en SQLite.")
	fmt.Printf("  %s\n", ui.green("axios cargar <archivo>"))
	fmt.Println("      Incorpora señales o correcciones (v0.7, v0.8, ...) sin recompilar el binario.")
	fmt.Printf("  %s\n", ui.green("axios historial [desde <YYYY-MM-DD>]"))
	fmt.Println("      Lista el historial auditado de traducciones, correcciones y validaciones.")
	fmt.Printf("  %s\n", ui.green("axios palabra <término>"))
	fmt.Println("      Muestra el significado vigente, evolución temporal (SCD Tipo 2) y señales.")
	fmt.Printf("  %s\n", ui.green("axios palabra <término> en <YYYY-MM-DD>"))
	fmt.Println("      Responde qué significaba el término en esa fecha.")
	fmt.Printf("  %s\n", ui.green("axios retrotraducir <kethari|ozh> \"<frase>\""))
	fmt.Println("      Reconstruye al español una transmisión válida en Kethari u Ozh.")
	fmt.Printf("  %s\n", ui.green("axios ayuda"))
	fmt.Println("      Muestra esta guía rápida con flujo de trabajo paso a paso.")
	fmt.Println()
	fmt.Println(ui.bold("OPCIONES GLOBALES:"))
	fmt.Println("  -db <ruta>            Ruta al archivo SQLite (por defecto: axios.db)")
	fmt.Println("  -migrations <dir>     Carpeta de migraciones SQL (por defecto: migrations)")
	fmt.Println("  --no-color            Desactiva los colores ANSI de la consola")
	fmt.Println()
	fmt.Println(ui.bold("GUÍA RÁPIDA DE USO (PASO A PASO):"))
	fmt.Printf("  1. %s\n", ui.cyan("./axios cargar data/senales_semana1.txt"))
	fmt.Printf("  2. %s\n", ui.cyan("./axios traducir \"¿Cuándo vendrán ustedes?\" --traza"))
	fmt.Printf("  3. %s\n", ui.cyan("./axios cargar data/senales_semana2.txt"))
	fmt.Printf("  4. %s\n", ui.cyan("./axios palabra teka"))
	fmt.Printf("  5. %s\n", ui.cyan("./axios retrotraducir kethari \"anul parn thal\""))
}

func handleTranslate(ctx context.Context, repo *db.Repository, ui cliStyle, rawInput string, traceMode bool) error {
	now := time.Now().UTC().Format(time.RFC3339)
	versionID, versionTag, err := repo.GetCurrentManualVersion(ctx)
	if err != nil {
		return err
	}
	snapshotJSON, err := repo.BuildLexiconSnapshotJSON(ctx)
	if err != nil {
		return err
	}

	lexicon, err := repo.GetActiveLexicon(ctx)
	if err != nil {
		return err
	}
	forms, err := repo.GetSpanishLexicalForms(ctx)
	if err != nil {
		return err
	}
	stems, err := repo.GetVerbStems(ctx)
	if err != nil {
		return err
	}
	suffixes, err := repo.GetVerbSuffixRules(ctx)
	if err != nil {
		return err
	}
	irregulars, err := repo.GetVerbIrregulars(ctx)
	if err != nil {
		return err
	}
	unsupported, err := repo.GetUnsupportedWords(ctx)
	if err != nil {
		return err
	}
	kRules, err := repo.GetGrammarRules(ctx, "kethari")
	if err != nil {
		return err
	}
	oRules, err := repo.GetGrammarRules(ctx, "ozh")
	if err != nil {
		return err
	}
	kIntToW, kWToInt, err := repo.GetNumeralDigits(ctx, "kethari")
	if err != nil {
		return err
	}
	oIntToW, oWToInt, err := repo.GetNumeralDigits(ctx, "ozh")
	if err != nil {
		return err
	}

	trace := &pipeline.PipelineTrace{RawInput: rawInput}

	// Fase 1: Normalización
	norm := pipeline.NormalizeSpanish(rawInput)
	trace.Normalized = norm

	// Fase 2: AFD Léxico
	dfaTokens := pipeline.LexSpanishDFA(norm)
	trace.DFATokens = dfaTokens

	// Fase 3: Corrector Levenshtein
	corrTokens, corrections := pipeline.CorrectTokens(dfaTokens, forms, stems, suffixes, irregulars, unsupported)
	trace.Corrections = corrections
	corrJSONBytes, _ := json.Marshal(corrections)

	// Conversión numérica (0..9999)
	numTokens, numErr := pipeline.ParseSpanishNumbers(corrTokens, forms)
	trace.PostNumberToks = numTokens

	bar := strings.Repeat("─", 66)

	recordFailure := func(reason string) error {
		rec := &db.TranslationRecord{
			CreatedAt:           now,
			RawInput:            rawInput,
			NormalizedInput:     norm,
			CorrectionsJSON:     string(corrJSONBytes),
			IRJSON:              "{}",
			KethariOutput:       "",
			OzhOutput:           "",
			KethariValid:        false,
			OzhValid:            false,
			ValidationDetail:    reason,
			ManualVersionID:     versionID,
			LexiconSnapshotJSON: snapshotJSON,
		}
		_ = repo.SaveTranslation(ctx, rec)
		if traceMode {
			fmt.Println(trace.FormatReadable())
		}
		fmt.Println(ui.red("┌" + bar + "┐"))
		fmt.Printf("  %s  %s\n", ui.red("[TRANSMISIÓN BLOQUEADA]"), ui.dim("Manual v"+versionTag))
		fmt.Printf("  Entrada   : %s\n", rawInput)
		fmt.Printf("  Motivo    : %s\n", ui.yellow(reason))
		fmt.Println(ui.red("└" + bar + "┘"))
		return nil
	}

	if numErr != nil {
		return recordFailure(numErr.Error())
	}

	// Fases 4, 5 y 6: Morfología verbal, Parser descendente recursivo BNF e IR
	verbAna := pipeline.NewVerbAnalyzer(stems, suffixes, irregulars)
	parser := pipeline.NewParser(numTokens, forms, unsupported, lexicon, oRules, verbAna)
	ir, parseErr := parser.ParseOracion()
	trace.VerbAnalysis = parser.LastVerbCandidates()
	trace.IR = ir
	if parseErr != nil {
		return recordFailure(parseErr.Error())
	}
	irJSONBytes, _ := json.Marshal(ir)

	// Fase 7: Generación Kethari y Ozh
	kOut, kGenOK, kReason := alien.GenerateKethari(ir, lexicon, kRules, kIntToW)
	oOut, oGenOK, oReason := alien.GenerateOzh(ir, lexicon, oRules, oIntToW)
	trace.KethariRaw = kOut
	trace.OzhRaw = oOut

	// Fase 8: Validación independiente
	kValid, kValDetail := false, kReason
	if kGenOK {
		kValid, kValDetail = alien.ValidateKethari(kOut, lexicon, kRules, kWToInt)
	}
	oValid, oValDetail := false, oReason
	if oGenOK {
		oValid, oValDetail = alien.ValidateOzh(oOut, lexicon, oRules, oWToInt)
	}
	trace.KethariValid = kValid
	trace.KethariDetail = kValDetail
	trace.OzhValid = oValid
	trace.OzhDetail = oValDetail

	valDetail := fmt.Sprintf("Kethari: %s | Ozh: %s", kValDetail, oValDetail)
	rec := &db.TranslationRecord{
		CreatedAt:           now,
		RawInput:            rawInput,
		NormalizedInput:     norm,
		CorrectionsJSON:     string(corrJSONBytes),
		IRJSON:              string(irJSONBytes),
		KethariOutput:       kOut,
		OzhOutput:           oOut,
		KethariValid:        kValid,
		OzhValid:            oValid,
		ValidationDetail:    valDetail,
		ManualVersionID:     versionID,
		LexiconSnapshotJSON: snapshotJSON,
	}
	if err := repo.SaveTranslation(ctx, rec); err != nil {
		return err
	}

	if traceMode {
		fmt.Println(trace.FormatReadable())
	}

	fmt.Println(ui.blue("┌" + bar + "┐"))
	fmt.Printf("  %s  %s\n", ui.bold("RESULTADO DE TRANSMISIÓN AXIOS"), ui.cyan("[Manual v"+versionTag+"]"))
	fmt.Println(ui.blue("├" + bar + "┤"))
	fmt.Printf("  Entrada   : %s\n", ui.bold(rawInput))
	if len(corrections) > 0 {
		var cStr []string
		for _, c := range corrections {
			cStr = append(cStr, fmt.Sprintf("%s → %s (dist=%d)", c.Original, c.Corrected, c.Distance))
		}
		fmt.Printf("  Corregido : %s\n", ui.yellow(strings.Join(cStr, ", ")))
	}
	if kValid {
		fmt.Printf("  Kethari   : %-36s %s\n", ui.bold(kOut), ui.green("[VALIDADO]"))
	} else {
		fmt.Printf("  Kethari   : %s %s\n", ui.red("[BLOQUEADO]"), ui.dim(kValDetail))
	}
	if oValid {
		fmt.Printf("  Ozh       : %-36s %s\n", ui.bold(oOut), ui.green("[VALIDADO]"))
	} else {
		fmt.Printf("  Ozh       : %s %s\n", ui.red("[BLOQUEADO]"), ui.dim(oValDetail))
	}
	fmt.Println(ui.blue("└" + bar + "┘"))
	return nil
}

func handleHistory(ctx context.Context, repo *db.Repository, ui cliStyle, since string) error {
	records, err := repo.GetHistory(ctx, since)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Println(ui.yellow("No hay traducciones registradas en el historial."))
		return nil
	}
	bar := strings.Repeat("─", 66)
	fmt.Printf("%s (%d registro(s))\n", ui.bold("HISTORIAL DE TRANSMISIONES AXIOS"), len(records))
	for _, r := range records {
		fmt.Println(ui.dim(bar))
		fmt.Printf("%s · %s · %s\n",
			ui.cyan(fmt.Sprintf("#%d", r.ID)),
			ui.dim(r.CreatedAt),
			ui.magenta("Manual v"+r.ManualVersionTag))
		fmt.Printf("  Original   : %s\n", ui.bold(r.RawInput))
		if r.CorrectionsJSON != "[]" && r.CorrectionsJSON != "null" && r.CorrectionsJSON != "" {
			fmt.Printf("  Corrección : %s\n", ui.yellow(r.CorrectionsJSON))
		}
		kStatus := ui.red("[BLOQUEADO]")
		if r.KethariValid {
			kStatus = ui.green("[VALIDADO]")
		}
		oStatus := ui.red("[BLOQUEADO]")
		if r.OzhValid {
			oStatus = ui.green("[VALIDADO]")
		}
		fmt.Printf("  Kethari    : %-32s %s\n", r.KethariOutput, kStatus)
		fmt.Printf("  Ozh        : %-32s %s\n", r.OzhOutput, oStatus)
		fmt.Printf("  Detalle    : %s\n", ui.dim(r.ValidationDetail))
	}
	fmt.Println(ui.dim(bar))
	return nil
}

func handleWordLookup(ctx context.Context, repo *db.Repository, ui cliStyle, term string) error {
	res, err := repo.LookupWord(ctx, term)
	if err != nil {
		return err
	}
	bar := strings.Repeat("─", 66)
	fmt.Println(ui.cyan("┌" + bar + "┐"))
	fmt.Printf("  %s %s\n", ui.bold("EXPEDIENTE LÉXICO:"), ui.cyan(fmt.Sprintf("%q", res.Query)))
	fmt.Println(ui.cyan("├" + bar + "┤"))
	if len(res.Entries) == 0 && len(res.Corrections) == 0 && len(res.Signals) == 0 {
		fmt.Println("  Sin registros en el manual ni en las señales interceptadas.")
		fmt.Println(ui.cyan("└" + bar + "┘"))
		return nil
	}
	for _, e := range res.Entries {
		k := ui.dim("<sin término vigente>")
		if e.KethariTerm != nil {
			k = ui.bold(*e.KethariTerm)
		}
		o := ui.dim("<sin término vigente>")
		if e.OzhTerm != nil {
			o = ui.bold(*e.OzhTerm)
		}
		status := ui.green("VIGENTE")
		if e.ValidToAt != nil {
			status = ui.yellow("REEMPLAZADA en " + *e.ValidToAt)
		}
		fmt.Printf("  [v%s | %s] Concepto=%s | Español=%s | Kethari=%s | Ozh=%s\n",
			e.VersionTag, status, ui.cyan(e.ConceptKey), ui.bold(e.SpanishCanonical), k, o)
	}
	for _, c := range res.Corrections {
		fmt.Printf("  %s %s (%s): %q -> %q\n",
			ui.yellow(fmt.Sprintf("[Corrección v%s | %s]", c.VersionTag, c.AppliedAt)),
			ui.bold(c.AlienWord), c.Language, c.OldMeaning, c.NewMeaning)
	}
	for _, s := range res.Signals {
		fmt.Printf("  %s %s => %s\n",
			ui.blue(fmt.Sprintf("[Señal Día %d | %s]", s.DayNum, s.Voice)),
			s.Transcription, ui.dim(s.DecoderOutput))
	}
	fmt.Println(ui.cyan("└" + bar + "┘"))
	return nil
}

// handleWordAtDate responde qué significaba un término en una fecha dada,
// usando las columnas de vigencia SCD Tipo 2 (valid_from_at / valid_to_at).
func handleWordAtDate(ctx context.Context, repo *db.Repository, ui cliStyle, term string, date string) error {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return fmt.Errorf("fecha inválida %q: use el formato AAAA-MM-DD", date)
	}
	// Fin del día en UTC, para incluir todo lo que estuvo vigente durante esa fecha.
	isoDate := date + "T23:59:59Z"
	entries, err := repo.LookupLexiconAtDate(ctx, term, isoDate)
	if err != nil {
		return err
	}
	bar := strings.Repeat("─", 66)
	fmt.Println(ui.cyan("┌" + bar + "┐"))
	fmt.Printf("  %s %s %s %s\n", ui.bold("SIGNIFICADO DE"), ui.cyan(fmt.Sprintf("%q", term)), ui.bold("EL"), ui.cyan(date))
	fmt.Println(ui.cyan("├" + bar + "┤"))
	if len(entries) == 0 {
		fmt.Println("  En esa fecha el término no tenía significado registrado.")
	}
	for _, e := range entries {
		k := ui.dim("<sin término>")
		if e.KethariTerm != nil {
			k = ui.bold(*e.KethariTerm)
		}
		o := ui.dim("<sin término>")
		if e.OzhTerm != nil {
			o = ui.bold(*e.OzhTerm)
		}
		hasta := "vigente hoy"
		if e.ValidToAt != nil {
			hasta = "hasta " + *e.ValidToAt
		}
		fmt.Printf("  [v%s | desde %s, %s] Español=%s | Kethari=%s | Ozh=%s\n",
			e.VersionTag, e.ValidFromAt, hasta, ui.bold(e.SpanishCanonical), k, o)
	}
	fmt.Println(ui.cyan("└" + bar + "┘"))
	return nil
}

func handleRetrotranslate(ctx context.Context, repo *db.Repository, ui cliStyle, lang string, phrase string) error {
	lexicon, err := repo.GetActiveLexicon(ctx)
	if err != nil {
		return err
	}
	rules, err := repo.GetGrammarRules(ctx, strings.ToLower(lang))
	if err != nil {
		return err
	}
	_, wToInt, err := repo.GetNumeralDigits(ctx, strings.ToLower(lang))
	if err != nil {
		return err
	}
	es, err := alien.RetrotranslateToSpanish(lang, phrase, lexicon, rules, wToInt)
	if err != nil {
		return err
	}
	bar := strings.Repeat("─", 66)
	fmt.Println(ui.green("┌" + bar + "┐"))
	fmt.Printf("  %s (%s → Español)\n", ui.bold("RETROTRADUCCIÓN VALIDADA"), ui.cyan(strings.ToUpper(lang)))
	fmt.Printf("  Origen   : %s\n", phrase)
	fmt.Printf("  Español  : %s\n", ui.green(es))
	fmt.Println(ui.green("└" + bar + "┘"))
	return nil
}
