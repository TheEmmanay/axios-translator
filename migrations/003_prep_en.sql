DELETE FROM spanish_unsupported_words WHERE folded_form = 'en';

INSERT INTO spanish_lexical_forms(surface_form, folded_form, category, concept_key, meta_json, is_content_word)
VALUES ('en', 'en', 'prep', 'prep_en', '{"optional_temporal":true}', 0)
ON CONFLICT(surface_form, category, concept_key) DO UPDATE SET
    meta_json = '{"optional_temporal":true}',
    is_content_word = 0;
