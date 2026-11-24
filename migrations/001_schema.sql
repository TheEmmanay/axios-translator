PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS manual_versions (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    version_tag  TEXT NOT NULL UNIQUE,
    source_file  TEXT NOT NULL,
    applied_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS lexicon_entries (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    concept_key         TEXT NOT NULL,
    category            TEXT NOT NULL,
    spanish_canonical   TEXT NOT NULL,
    spanish_aliases     TEXT NOT NULL,
    kethari_term        TEXT,
    ozh_term            TEXT,
    grammatical_meta    TEXT NOT NULL DEFAULT '{}',
    valid_from_version  INTEGER NOT NULL REFERENCES manual_versions(id),
    valid_to_version    INTEGER REFERENCES manual_versions(id),
    valid_from_at       TEXT NOT NULL,
    valid_to_at         TEXT
);

CREATE INDEX IF NOT EXISTS idx_lexicon_active
    ON lexicon_entries(category, valid_to_at);

CREATE TABLE IF NOT EXISTS numeral_systems (
    language     TEXT NOT NULL,
    digit_value  INTEGER NOT NULL,
    word_form    TEXT NOT NULL,
    PRIMARY KEY (language, digit_value)
);

CREATE TABLE IF NOT EXISTS language_grammar_rules (
    language     TEXT NOT NULL,
    rule_key     TEXT NOT NULL,
    rule_value   TEXT NOT NULL,
    PRIMARY KEY (language, rule_key)
);

CREATE TABLE IF NOT EXISTS spanish_lexical_forms (
    surface_form    TEXT NOT NULL,
    folded_form     TEXT NOT NULL,
    category        TEXT NOT NULL,
    concept_key     TEXT NOT NULL,
    meta_json       TEXT NOT NULL,
    is_content_word INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (surface_form, category, concept_key)
);

CREATE TABLE IF NOT EXISTS spanish_verb_stems (
    stem                  TEXT NOT NULL,
    folded_stem           TEXT NOT NULL,
    verb_class            TEXT NOT NULL,
    concept_key           TEXT NOT NULL,
    alt_preterite_1s_stem TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (stem, verb_class, concept_key)
);

CREATE TABLE IF NOT EXISTS spanish_verb_suffix_rules (
    ending          TEXT NOT NULL,
    folded_ending   TEXT NOT NULL,
    verb_class      TEXT NOT NULL,
    tense           TEXT NOT NULL,
    person          TEXT NOT NULL,
    number_gram     TEXT NOT NULL,
    PRIMARY KEY (ending, verb_class, tense, person, number_gram)
);

CREATE TABLE IF NOT EXISTS spanish_verb_irregulars (
    surface_form    TEXT NOT NULL,
    folded_form     TEXT NOT NULL,
    lemma           TEXT NOT NULL,
    concept_key     TEXT NOT NULL,
    tense           TEXT NOT NULL,
    person          TEXT NOT NULL,
    number_gram     TEXT NOT NULL,
    is_aux_ir       INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (surface_form, lemma, tense, person, number_gram)
);

CREATE TABLE IF NOT EXISTS spanish_unsupported_words (
    folded_form     TEXT PRIMARY KEY,
    reason          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS signals (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    day_num         INTEGER NOT NULL,
    voice           TEXT NOT NULL,
    transcription   TEXT NOT NULL,
    decoder_output  TEXT NOT NULL,
    source_file     TEXT NOT NULL,
    loaded_at       TEXT NOT NULL,
    UNIQUE(day_num, voice, transcription, decoder_output)
);

CREATE TABLE IF NOT EXISTS lexicon_corrections (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    version_id      INTEGER NOT NULL REFERENCES manual_versions(id),
    language        TEXT NOT NULL,
    alien_word      TEXT NOT NULL,
    old_meaning     TEXT NOT NULL,
    new_meaning     TEXT NOT NULL,
    applied_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS translations (
    id                    INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at            TEXT NOT NULL,
    raw_input             TEXT NOT NULL,
    normalized_input      TEXT NOT NULL,
    corrections_json      TEXT NOT NULL,
    ir_json               TEXT NOT NULL,
    kethari_output        TEXT NOT NULL,
    ozh_output            TEXT NOT NULL,
    kethari_valid         INTEGER NOT NULL,
    ozh_valid             INTEGER NOT NULL,
    validation_detail     TEXT NOT NULL,
    manual_version_id     INTEGER NOT NULL REFERENCES manual_versions(id),
    lexicon_snapshot_json TEXT NOT NULL
);
