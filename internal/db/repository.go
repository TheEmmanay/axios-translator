package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

type LexiconEntry struct {
	ID               int64
	ConceptKey       string
	Category         string
	SpanishCanonical string
	SpanishAliases   []string
	KethariTerm      *string
	OzhTerm          *string
	GrammaticalMeta  map[string]any
	VersionTag       string
	ValidFromAt      string
	ValidToAt        *string
}

type SpanishLexicalForm struct {
	SurfaceForm   string
	FoldedForm    string
	Category      string
	ConceptKey    string
	Meta          map[string]any
	IsContentWord bool
}

type VerbStem struct {
	Stem               string
	FoldedStem         string
	VerbClass          string
	ConceptKey         string
	AltPreterite1sStem string
}

type VerbSuffixRule struct {
	Ending       string
	FoldedEnding string
	VerbClass    string
	Tense        string
	Person       string
	NumberGram   string
}

type VerbIrregular struct {
	SurfaceForm string
	FoldedForm  string
	Lemma       string
	ConceptKey  string
	Tense       string
	Person      string
	NumberGram  string
	IsAuxIr     bool
}

type TranslationRecord struct {
	ID                  int64
	CreatedAt           string
	RawInput            string
	NormalizedInput     string
	CorrectionsJSON     string
	IRJSON              string
	KethariOutput       string
	OzhOutput           string
	KethariValid        bool
	OzhValid            bool
	ValidationDetail    string
	ManualVersionID     int64
	ManualVersionTag    string
	LexiconSnapshotJSON string
}

type SignalRecord struct {
	DayNum        int
	Voice         string
	Transcription string
	DecoderOutput string
	SourceFile    string
}

type CorrectionRecord struct {
	VersionTag  string
	Language    string
	AlienWord   string
	OldMeaning  string
	NewMeaning  string
	AppliedAt   string
}

type WordLookupResult struct {
	Query       string
	Entries     []LexiconEntry
	Corrections []CorrectionRecord
	Signals     []SignalRecord
}

type Repository struct {
	DB *sql.DB
}

func NewRepository(sqlDB *sql.DB) *Repository {
	return &Repository{DB: sqlDB}
}

func (r *Repository) GetCurrentManualVersion(ctx context.Context) (int64, string, error) {
	var id int64
	var tag string
	err := r.DB.QueryRowContext(ctx,
		`SELECT id, version_tag FROM manual_versions ORDER BY id DESC LIMIT 1`).Scan(&id, &tag)
	return id, tag, err
}

func (r *Repository) GetActiveLexicon(ctx context.Context) (map[string]LexiconEntry, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT le.id, le.concept_key, le.category, le.spanish_canonical, le.spanish_aliases,
		       le.kethari_term, le.ozh_term, le.grammatical_meta, mv.version_tag,
		       le.valid_from_at, le.valid_to_at
		FROM lexicon_entries le
		JOIN manual_versions mv ON mv.id = le.valid_from_version
		WHERE le.valid_to_at IS NULL
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]LexiconEntry)
	for rows.Next() {
		var e LexiconEntry
		var aliasesJSON, metaJSON string
		var kTerm, oTerm, validTo sql.NullString
		if err := rows.Scan(&e.ID, &e.ConceptKey, &e.Category, &e.SpanishCanonical,
			&aliasesJSON, &kTerm, &oTerm, &metaJSON, &e.VersionTag, &e.ValidFromAt, &validTo); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(aliasesJSON), &e.SpanishAliases)
		e.GrammaticalMeta = make(map[string]any)
		_ = json.Unmarshal([]byte(metaJSON), &e.GrammaticalMeta)
		if kTerm.Valid {
			v := kTerm.String
			e.KethariTerm = &v
		}
		if oTerm.Valid {
			v := oTerm.String
			e.OzhTerm = &v
		}
		if validTo.Valid {
			v := validTo.String
			e.ValidToAt = &v
		}
		res[e.ConceptKey] = e
	}
	return res, rows.Err()
}

func (r *Repository) GetNumeralDigits(ctx context.Context, language string) (map[int]string, map[string]int, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT digit_value, word_form FROM numeral_systems WHERE language = ?`, language)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	intToWord := make(map[int]string)
	wordToInt := make(map[string]int)
	for rows.Next() {
		var d int
		var w string
		if err := rows.Scan(&d, &w); err != nil {
			return nil, nil, err
		}
		intToWord[d] = w
		wordToInt[w] = d
	}
	return intToWord, wordToInt, rows.Err()
}

func (r *Repository) GetGrammarRules(ctx context.Context, language string) (map[string]string, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT rule_key, rule_value FROM language_grammar_rules WHERE language = ?`, language)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rules := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		rules[k] = v
	}
	return rules, rows.Err()
}

func (r *Repository) GetSpanishLexicalForms(ctx context.Context) ([]SpanishLexicalForm, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT surface_form, folded_form, category, concept_key, meta_json, is_content_word
		FROM spanish_lexical_forms
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SpanishLexicalForm
	for rows.Next() {
		var f SpanishLexicalForm
		var metaStr string
		var isContent int
		if err := rows.Scan(&f.SurfaceForm, &f.FoldedForm, &f.Category, &f.ConceptKey, &metaStr, &isContent); err != nil {
			return nil, err
		}
		f.Meta = make(map[string]any)
		_ = json.Unmarshal([]byte(metaStr), &f.Meta)
		f.IsContentWord = isContent == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Repository) GetVerbStems(ctx context.Context) ([]VerbStem, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT stem, folded_stem, verb_class, concept_key, alt_preterite_1s_stem
		FROM spanish_verb_stems
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []VerbStem
	for rows.Next() {
		var s VerbStem
		if err := rows.Scan(&s.Stem, &s.FoldedStem, &s.VerbClass, &s.ConceptKey, &s.AltPreterite1sStem); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetVerbSuffixRules(ctx context.Context) ([]VerbSuffixRule, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT ending, folded_ending, verb_class, tense, person, number_gram
		FROM spanish_verb_suffix_rules
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []VerbSuffixRule
	for rows.Next() {
		var s VerbSuffixRule
		if err := rows.Scan(&s.Ending, &s.FoldedEnding, &s.VerbClass, &s.Tense, &s.Person, &s.NumberGram); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetVerbIrregulars(ctx context.Context) ([]VerbIrregular, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT surface_form, folded_form, lemma, concept_key, tense, person, number_gram, is_aux_ir
		FROM spanish_verb_irregulars
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []VerbIrregular
	for rows.Next() {
		var v VerbIrregular
		var aux int
		if err := rows.Scan(&v.SurfaceForm, &v.FoldedForm, &v.Lemma, &v.ConceptKey, &v.Tense, &v.Person, &v.NumberGram, &aux); err != nil {
			return nil, err
		}
		v.IsAuxIr = aux == 1
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) GetUnsupportedWords(ctx context.Context) (map[string]string, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT folded_form, reason FROM spanish_unsupported_words`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (r *Repository) SaveTranslation(ctx context.Context, rec *TranslationRecord) error {
	kValid := 0
	if rec.KethariValid {
		kValid = 1
	}
	oValid := 0
	if rec.OzhValid {
		oValid = 1
	}
	res, err := r.DB.ExecContext(ctx, `
		INSERT INTO translations (
			created_at, raw_input, normalized_input, corrections_json, ir_json,
			kethari_output, ozh_output, kethari_valid, ozh_valid, validation_detail,
			manual_version_id, lexicon_snapshot_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.CreatedAt, rec.RawInput, rec.NormalizedInput, rec.CorrectionsJSON, rec.IRJSON,
		rec.KethariOutput, rec.OzhOutput, kValid, oValid, rec.ValidationDetail,
		rec.ManualVersionID, rec.LexiconSnapshotJSON)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err == nil {
		rec.ID = id
	}
	return nil
}

func (r *Repository) GetHistory(ctx context.Context, sinceDate string) ([]TranslationRecord, error) {
	query := `
		SELECT t.id, t.created_at, t.raw_input, t.normalized_input, t.corrections_json,
		       t.ir_json, t.kethari_output, t.ozh_output, t.kethari_valid, t.ozh_valid,
		       t.validation_detail, t.manual_version_id, mv.version_tag, t.lexicon_snapshot_json
		FROM translations t
		JOIN manual_versions mv ON mv.id = t.manual_version_id
	`
	var args []any
	if strings.TrimSpace(sinceDate) != "" {
		query += ` WHERE t.created_at >= ?`
		args = append(args, strings.TrimSpace(sinceDate))
	}
	query += ` ORDER BY t.id ASC`

	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TranslationRecord
	for rows.Next() {
		var rec TranslationRecord
		var kv, ov int
		if err := rows.Scan(&rec.ID, &rec.CreatedAt, &rec.RawInput, &rec.NormalizedInput,
			&rec.CorrectionsJSON, &rec.IRJSON, &rec.KethariOutput, &rec.OzhOutput,
			&kv, &ov, &rec.ValidationDetail, &rec.ManualVersionID, &rec.ManualVersionTag,
			&rec.LexiconSnapshotJSON); err != nil {
			return nil, err
		}
		rec.KethariValid = kv == 1
		rec.OzhValid = ov == 1
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *Repository) LookupWord(ctx context.Context, term string) (*WordLookupResult, error) {
	q := strings.ToLower(strings.TrimSpace(term))
	res := &WordLookupResult{Query: term}

	like := "%" + q + "%"
	rows, err := r.DB.QueryContext(ctx, `
		SELECT le.id, le.concept_key, le.category, le.spanish_canonical, le.spanish_aliases,
		       le.kethari_term, le.ozh_term, le.grammatical_meta, mv.version_tag,
		       le.valid_from_at, le.valid_to_at
		FROM lexicon_entries le
		JOIN manual_versions mv ON mv.id = le.valid_from_version
		WHERE LOWER(le.spanish_canonical) = ?
		   OR LOWER(le.spanish_aliases) LIKE ?
		   OR LOWER(COALESCE(le.kethari_term, '')) = ?
		   OR LOWER(COALESCE(le.ozh_term, '')) = ?
		ORDER BY le.id ASC
	`, q, like, q, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var e LexiconEntry
		var aliasesJSON, metaJSON string
		var kTerm, oTerm, validTo sql.NullString
		if err := rows.Scan(&e.ID, &e.ConceptKey, &e.Category, &e.SpanishCanonical,
			&aliasesJSON, &kTerm, &oTerm, &metaJSON, &e.VersionTag, &e.ValidFromAt, &validTo); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(aliasesJSON), &e.SpanishAliases)
		e.GrammaticalMeta = make(map[string]any)
		_ = json.Unmarshal([]byte(metaJSON), &e.GrammaticalMeta)
		if kTerm.Valid {
			v := kTerm.String
			e.KethariTerm = &v
		}
		if oTerm.Valid {
			v := oTerm.String
			e.OzhTerm = &v
		}
		if validTo.Valid {
			v := validTo.String
			e.ValidToAt = &v
		}
		res.Entries = append(res.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	cRows, err := r.DB.QueryContext(ctx, `
		SELECT mv.version_tag, lc.language, lc.alien_word, lc.old_meaning, lc.new_meaning, lc.applied_at
		FROM lexicon_corrections lc
		JOIN manual_versions mv ON mv.id = lc.version_id
		WHERE LOWER(lc.alien_word) = ? OR LOWER(lc.old_meaning) LIKE ? OR LOWER(lc.new_meaning) LIKE ?
		ORDER BY lc.id ASC
	`, q, like, like)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var c CorrectionRecord
		if err := cRows.Scan(&c.VersionTag, &c.Language, &c.AlienWord, &c.OldMeaning, &c.NewMeaning, &c.AppliedAt); err != nil {
			return nil, err
		}
		res.Corrections = append(res.Corrections, c)
	}
	if err := cRows.Err(); err != nil {
		return nil, err
	}

	sRows, err := r.DB.QueryContext(ctx, `
		SELECT day_num, voice, transcription, decoder_output, source_file
		FROM signals
		WHERE LOWER(transcription) LIKE ? OR LOWER(decoder_output) LIKE ?
		ORDER BY day_num ASC, id ASC
	`, like, like)
	if err != nil {
		return nil, err
	}
	defer sRows.Close()
	for sRows.Next() {
		var s SignalRecord
		if err := sRows.Scan(&s.DayNum, &s.Voice, &s.Transcription, &s.DecoderOutput, &s.SourceFile); err != nil {
			return nil, err
		}
		res.Signals = append(res.Signals, s)
	}
	return res, sRows.Err()
}

func (r *Repository) LookupLexiconAtDate(ctx context.Context, term string, isoDate string) ([]LexiconEntry, error) {
	q := strings.ToLower(strings.TrimSpace(term))
	like := "%" + q + "%"
	rows, err := r.DB.QueryContext(ctx, `
		SELECT le.id, le.concept_key, le.category, le.spanish_canonical, le.spanish_aliases,
		       le.kethari_term, le.ozh_term, le.grammatical_meta, mv.version_tag,
		       le.valid_from_at, le.valid_to_at
		FROM lexicon_entries le
		JOIN manual_versions mv ON mv.id = le.valid_from_version
		WHERE (LOWER(le.spanish_canonical) = ?
		    OR LOWER(le.spanish_aliases) LIKE ?
		    OR LOWER(COALESCE(le.kethari_term, '')) = ?
		    OR LOWER(COALESCE(le.ozh_term, '')) = ?)
		  AND le.valid_from_at <= ?
		  AND (le.valid_to_at IS NULL OR le.valid_to_at > ?)
		ORDER BY le.id ASC
	`, q, like, q, q, isoDate, isoDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LexiconEntry
	for rows.Next() {
		var e LexiconEntry
		var aliasesJSON, metaJSON string
		var kTerm, oTerm, validTo sql.NullString
		if err := rows.Scan(&e.ID, &e.ConceptKey, &e.Category, &e.SpanishCanonical,
			&aliasesJSON, &kTerm, &oTerm, &metaJSON, &e.VersionTag, &e.ValidFromAt, &validTo); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(aliasesJSON), &e.SpanishAliases)
		e.GrammaticalMeta = make(map[string]any)
		_ = json.Unmarshal([]byte(metaJSON), &e.GrammaticalMeta)
		if kTerm.Valid {
			v := kTerm.String
			e.KethariTerm = &v
		}
		if oTerm.Valid {
			v := oTerm.String
			e.OzhTerm = &v
		}
		if validTo.Valid {
			v := validTo.String
			e.ValidToAt = &v
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) BuildLexiconSnapshotJSON(ctx context.Context) (string, error) {
	active, err := r.GetActiveLexicon(ctx)
	if err != nil {
		return "{}", err
	}
	snapshot := make(map[string]map[string]string, len(active))
	for k, e := range active {
		kv := "<NULL>"
		if e.KethariTerm != nil {
			kv = *e.KethariTerm
		}
		ov := "<NULL>"
		if e.OzhTerm != nil {
			ov = *e.OzhTerm
		}
		snapshot[k] = map[string]string{
			"es":      e.SpanishCanonical,
			"kethari": kv,
			"ozh":     ov,
			"version": e.VersionTag,
		}
	}
	b, err := json.Marshal(snapshot)
	if err != nil {
		return "{}", fmt.Errorf("serializando snapshot léxico: %w", err)
	}
	return string(b), nil
}
