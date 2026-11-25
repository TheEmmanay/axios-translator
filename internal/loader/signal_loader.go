package loader

import (
	"axios-translator/internal/pipeline"
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type LoadSummary struct {
	VersionTag  string
	SignalsAdd  int
	SignalsSkip int
	Corrections int
}

// LoadSignalFile incorpora archivos de señales y correcciones del manual (ej. semana 1 y semana 2)
// dentro de una transacción atómica sin recompilar el sistema (Criterio 17).
func LoadSignalFile(ctx context.Context, db *sql.DB, path string) (*LoadSummary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("abriendo archivo de señales %q: %w", path, err)
	}
	defer f.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	versionTag := "0.7"
	summary := &LoadSummary{}

	type rawLine struct {
		kind  string
		parts []string
	}
	var lines []rawLine

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if idx := strings.Index(line, "versión "); idx != -1 {
				cand := strings.Fields(line[idx+len("versión "):])
				if len(cand) > 0 {
					versionTag = strings.TrimRight(cand[0], ".")
				}
			}
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 2 {
			return nil, fmt.Errorf("línea mal formada: %q", line)
		}
		lines = append(lines, rawLine{kind: strings.TrimSpace(parts[0]), parts: parts})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	var versionID int64
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM manual_versions WHERE version_tag = ?`, versionTag).Scan(&versionID)
	if err == sql.ErrNoRows {
		res, insErr := tx.ExecContext(ctx,
			`INSERT INTO manual_versions(version_tag, source_file, applied_at) VALUES(?,?,?)`,
			versionTag, path, now)
		if insErr != nil {
			return nil, insErr
		}
		versionID, err = res.LastInsertId()
	}
	if err != nil {
		return nil, err
	}
	summary.VersionTag = versionTag

	for _, item := range lines {
		switch item.kind {
		case "SENAL":
			if len(item.parts) != 5 {
				return nil, fmt.Errorf("formato SENAL inválido (5 campos requeridos): %v", item.parts)
			}
			dayNum, err := strconv.Atoi(strings.TrimSpace(item.parts[1]))
			if err != nil {
				return nil, fmt.Errorf("día inválido en SENAL: %w", err)
			}
			voice := strings.ToLower(strings.TrimSpace(item.parts[2]))
			transcr := strings.TrimSpace(item.parts[3])
			decoderOut := strings.TrimSpace(item.parts[4])

			res, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO signals(day_num, voice, transcription, decoder_output, source_file, loaded_at)
				 VALUES(?,?,?,?,?,?)`,
				dayNum, voice, transcr, decoderOut, path, now)
			if err != nil {
				return nil, err
			}
			aff, _ := res.RowsAffected()
			if aff > 0 {
				summary.SignalsAdd++
			} else {
				summary.SignalsSkip++
			}

		case "CORRECCION":
			if len(item.parts) != 5 {
				return nil, fmt.Errorf("formato CORRECCION inválido (5 campos requeridos): %v", item.parts)
			}
			lang := strings.ToLower(strings.TrimSpace(item.parts[1]))
			alienWord := strings.TrimSpace(item.parts[2])
			oldMeaning := strings.TrimSpace(item.parts[3])
			newMeaning := strings.TrimSpace(item.parts[4])

			if err := applyLexiconCorrection(ctx, tx, versionID, lang, alienWord, oldMeaning, newMeaning, now); err != nil {
				return nil, err
			}
			summary.Corrections++

		default:
			return nil, fmt.Errorf("directiva desconocida en archivo: %q", item.kind)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return summary, nil
}

func applyLexiconCorrection(
	ctx context.Context,
	tx *sql.Tx,
	versionID int64,
	lang string,
	alienWord string,
	oldMeaning string,
	newMeaning string,
	now string,
) error {
	// Evitar reaplicar exactamente la misma corrección en la misma versión
	var existingCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM lexicon_corrections
		WHERE version_id = ? AND language = ? AND alien_word = ? AND old_meaning = ? AND new_meaning = ?
	`, versionID, lang, alienWord, oldMeaning, newMeaning).Scan(&existingCount); err != nil {
		return err
	}
	if existingCount > 0 {
		return nil
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO lexicon_corrections(version_id, language, alien_word, old_meaning, new_meaning, applied_at)
		VALUES(?,?,?,?,?,?)
	`, versionID, lang, alienWord, oldMeaning, newMeaning, now); err != nil {
		return err
	}

	colName := "kethari_term"
	if lang == "ozh" {
		colName = "ozh_term"
	}

	var oldID int64
	var conceptKey, category, spCanon, aliasesJSON, metaJSON string
	var kTerm, oTerm sql.NullString

	query := fmt.Sprintf(`
		SELECT id, concept_key, category, spanish_canonical, spanish_aliases, kethari_term, ozh_term, grammatical_meta
		FROM lexicon_entries
		WHERE %s = ? AND valid_to_at IS NULL
		LIMIT 1
	`, colName)

	err := tx.QueryRowContext(ctx, query, alienWord).Scan(
		&oldID, &conceptKey, &category, &spCanon, &aliasesJSON, &kTerm, &oTerm, &metaJSON,
	)
	if err != nil {
		return fmt.Errorf("no se encontró entrada activa para %s=%q: %w", lang, alienWord, err)
	}

	// 1. Cerrar versión anterior (SCD Tipo 2) para conservar historial temporal exacto
	if _, err := tx.ExecContext(ctx, `
		UPDATE lexicon_entries
		SET valid_to_version = ?, valid_to_at = ?
		WHERE id = ?
	`, versionID, now, oldID); err != nil {
		return err
	}

	// 2. Insertar entrada actualizada del concepto anterior (sin término en la lengua corregida)
	var newOldK, newOldO any
	if lang == "kethari" {
		newOldK = nil
		if oTerm.Valid {
			newOldO = oTerm.String
		}
	} else {
		if kTerm.Valid {
			newOldK = kTerm.String
		}
		newOldO = nil
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO lexicon_entries (
			concept_key, category, spanish_canonical, spanish_aliases,
			kethari_term, ozh_term, grammatical_meta, valid_from_version, valid_from_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, conceptKey, category, spCanon, aliasesJSON, newOldK, newOldO, metaJSON, versionID, now); err != nil {
		return err
	}

	// 3. Crear el nuevo concepto asignado a la palabra corregida (ej. "territorio reclamado")
	newConceptKey := strings.ReplaceAll(pipeline.FoldAccentsKeepEnie(strings.ToLower(newMeaning)), " ", "_")
	newPlural := makeSpanishPlural(newMeaning)
	newAliasesBytes, _ := json.Marshal([]string{strings.ToLower(newMeaning), strings.ToLower(newPlural)})

	var newConceptK, newConceptO any
	if lang == "kethari" {
		newConceptK = alienWord
		newConceptO = nil
	} else {
		newConceptK = nil
		newConceptO = alienWord
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO lexicon_entries (
			concept_key, category, spanish_canonical, spanish_aliases,
			kethari_term, ozh_term, grammatical_meta, valid_from_version, valid_from_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, newConceptKey, category, strings.ToLower(newMeaning), string(newAliasesBytes),
		newConceptK, newConceptO, `{}`, versionID, now); err != nil {
		return err
	}

	// 4. Registrar formas léxicas en español (singular y plural) para que el analizador las reconozca sin recompilar
	sgLower := strings.ToLower(newMeaning)
	plLower := strings.ToLower(newPlural)
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO spanish_lexical_forms(surface_form, folded_form, category, concept_key, meta_json, is_content_word)
		VALUES (?, ?, 'noun', ?, '{"plural":false}', 1)
	`, sgLower, pipeline.FoldAccentsKeepEnie(sgLower), newConceptKey); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO spanish_lexical_forms(surface_form, folded_form, category, concept_key, meta_json, is_content_word)
		VALUES (?, ?, 'noun', ?, '{"plural":true}', 1)
	`, plLower, pipeline.FoldAccentsKeepEnie(plLower), newConceptKey); err != nil {
		return err
	}

	return nil
}

func makeSpanishPlural(phrase string) string {
	words := strings.Fields(phrase)
	for i, w := range words {
		lw := strings.ToLower(w)
		if strings.HasSuffix(lw, "z") {
			words[i] = lw[:len(lw)-1] + "ces"
		} else if strings.HasSuffix(lw, "a") || strings.HasSuffix(lw, "e") || strings.HasSuffix(lw, "i") || strings.HasSuffix(lw, "o") || strings.HasSuffix(lw, "u") {
			words[i] = lw + "s"
		} else {
			words[i] = lw + "es"
		}
	}
	return strings.Join(words, " ")
}
