-- Corrige la forma plegada de "mañana": FoldAccentsKeepEnie conserva la ñ,
-- así que la forma plegada debe ser 'mañana' y no 'manana'.
-- Idempotente: se puede ejecutar varias veces sin efecto adicional.
UPDATE spanish_lexical_forms
SET folded_form = 'mañana'
WHERE surface_form = 'mañana' AND category = 'adv_time';
