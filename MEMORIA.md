# Memoria Técnica — Expediente Axios

## 1. Arquitectura General del Compilador Simbólico
El sistema está implementado en **Go** como un pipeline determinista de ocho fases desacoplado de los datos lingüísticos, los cuales residen íntegramente en una base de datos local **SQLite** gestionada mediante el controlador puro en Go `modernc.org/sqlite` (sin CGo).

1. **Normalizador (`internal/pipeline/normalizer.go`)**: Convierte a minúsculas, colapsa separadores de miles en cifras (`9.999` → `9999`) y aísla signos de puntuación preservando las tildes y la letra `ñ` para el análisis morfológico exacto.
2. **Analizador Léxico AFD (`internal/pipeline/lexer.go`)**: Autómata finito determinista escrito a mano que recorre el arreglo de runas UTF-8 (`[]rune`) y emite tokens tipados (`WORD`, `NUMBER`, `INTERR_SIGN`, `PUNCT`, `UNKNOWN_CHAR`, `EOF`) con sus índices lógicos exactos `StartPos` y `EndPos`.
3. **Corrector Ortográfico y Conversor Numérico (`corrector.go`, `numbers.go`)**: Calcula la distancia de Levenshtein propia sobre runas contra el vocabulario español almacenado en SQLite, incorpora ponderación ortográfica española (`k` ↔ `qu` ante `e`/`i`), protege palabras válidas y términos fuera de dominio (`spanish_unsupported_words`), fusiona expresiones multipalabra (`ser vivo`, `territorio reclamado`) y convierte números en letras o cifras de `0` a `9.999`.
4. **Analizador Morfológico Verbal (`internal/pipeline/morphology.go`)**: Descompone formas regulares mediante raíces (`spanish_verb_stems`) y desinencias (`spanish_verb_suffix_rules`), resuelve verbos irregulares (`spanish_verb_irregulars`) y reconoce el futuro perifrástico `ir + a + infinitivo`.
5. **Analizador Sintáctico Descendente Recursivo (`internal/pipeline/parser.go`)**: Implementa la gramática BNF documentada, resuelve concordancia sujeto-verbo en órdenes `SV` y `VS`, reconstruye sujetos omitidos, admite complementos temporales/locativos opcionales introducidos por `"en"` (`en 6 ciclos`, `en quince días`) y aplica pragmática diplomática y clusividad.
6. **Representación Intermedia (`internal/pipeline/ir.go`)**: Árbol `SentenceIR` independiente de español, Kethari y Ozh basado exclusivamente en claves conceptuales (`concept_key`), incluyendo `Subject`, `Object` y `TemporalPhrase`.
7. **Generadores de Kethari y Ozh (`internal/alien/kethari_gen.go`, `ozh_gen.go`, `numerals.go`)**: Sintetizan las salidas aplicando orden `SOV` (Kethari, base 6) y `VSO` (Ozh, base 10) a partir de las reglas almacenadas en `language_grammar_rules` y `numeral_systems`.
8. **Validadores Independientes y Retrotraductor (`validator.go`, `retro.go`)**: Reanalizan léxica y sintácticamente cada cadena generada antes de autorizar su transmisión.

---

## 2. Gramática Formal en BNF

```bnf
<Oracion>            ::= <Pregunta> | <Declarativa>
<Pregunta>           ::= [ "¿" ] <CuerpoPregunta> [ "?" ]
<CuerpoPregunta>     ::= <GrupoInterrogativo> <Clausula>
                       | <Clausula>
<Declarativa>        ::= [ <AdvTiempo> ] <Clausula> [ "." | "!" ]
<Clausula>           ::= [ <AdvTiempo> ] [ <PrepEn> <SintagmaNP> ] [ <SujetoNP> ] [ <AdvNeg> ] [ <Clitico> ] <GrupoVerbal> [ <PostVerbalArgs> ]
<PostVerbalArgs>     ::= ( <SintagmaNP> | <PrepA> <SintagmaNP> | <PrepEn> <SintagmaNP> )*
<GrupoInterrogativo> ::= [ "a" ] ( "qué" | "cuándo" | "dónde" | "quién" | "quiénes" )
                       | ( "cuántos" | "cuántas" | "cuánto" | "cuánta" ) [ <Sustantivo> ]
<GrupoVerbal>        ::= <AuxIr> "a" <Infinitivo>
                       | <VerboConjugado>
<SujetoNP>           ::= <SintagmaNP>
<SintagmaNP>         ::= <Pronombre>
                       | [ <DetNeg> ] [ <Articulo> ] [ <Posesivo> | <Numero> ] <Sustantivo>
<DetNeg>             ::= "ningún" | "ninguno" | "ninguna"
<AdvNeg>             ::= "no" | "nunca"
<AdvTiempo>          ::= "antes" | "ayer" | "ya" | "ahora" | "hoy" | "después" | "mañana"
<PrepEn>             ::= "en"
```

---

## 3. Autómata Finito Determinista (AFD) del Analizador Léxico

- **Alfabeto de entrada ($\Sigma$):** Runas Unicode (`unicode.IsLetter`, dígitos `'0'..'9'`, signos `'¿'`, `'?'`, `'¡'`, `'!'`, `'.'`, `','`, `';'`, `':'`, espacios `unicode.IsSpace` y otros símbolos).
- **Estados ($Q$):** `{q0 (Start), q1 (Word), q2 (Number)}`.
- **Estado inicial:** `q0`.
- **Estados de aceptación:** `q0` (emisión inmediata de signos de 1 runa), `q1` (al leer cualquier runa que no sea `IsLetter`, emite `WORD`), `q2` (al leer cualquier runa fuera de `'0'..'9'`, emite `NUMBER`).

| Estado actual | Entrada | Siguiente estado | Acción semántica |
| :--- | :--- | :--- | :--- |
| `q0` | `IsSpace(r)` | `q0` | Avanza índice sin emitir token |
| `q0` | `'¿'` \| `'?'` | `q0` | Emite `INTERR_SIGN` `[i, i+1]` |
| `q0` | `'¡'` \| `'!'` \| `'.'` \| `','` \| `';'` \| `':'` | `q0` | Emite `PUNCT` `[i, i+1]` |
| `q0` | `'0'..'9'` | `q2` | Guarda `start = i` |
| `q0` | `IsLetter(r)` | `q1` | Guarda `start = i` |
| `q0` | Otro carácter | `q0` | Emite `UNKNOWN_CHAR` `[i, i+1]` |
| `q1` | `IsLetter(r)` | `q1` | Continúa acumulando lexema |
| `q1` | No `IsLetter(r)` | `q0` | Emite `WORD` `[start, i]` y reprocesa `r` |
| `q2` | `'0'..'9'` | `q2` | Continúa acumulando dígitos |
| `q2` | No `'0'..'9'` | `q0` | Emite `NUMBER` `[start, i]` y reprocesa `r` |

---

## 4. Modelo de Datos Relacional (SQLite)

El esquema definido en `migrations/001_schema.sql` (con datos en `002_seed_v07.sql` y `003_prep_en.sql`) consta de 12 tablas normalizadas:
- `manual_versions (id PK, version_tag UNIQUE, source_file, applied_at)`
- `lexicon_entries (id PK, concept_key, category, spanish_canonical, spanish_aliases, kethari_term, ozh_term, grammatical_meta, valid_from_version FK, valid_to_version FK, valid_from_at, valid_to_at)` — implementa **SCD Tipo 2** para responder qué significaba cualquier palabra en una fecha o versión determinada.
- `numeral_systems (language, digit_value, word_form)` — almacena dígitos base 6 (Kethari) y base 10 (Ozh).
- `language_grammar_rules (language, rule_key, rule_value)` — parametriza orden sintáctico, afijos, partículas y alfabetos permitidos sin código duro en Go.
- `spanish_lexical_forms`, `spanish_verb_stems`, `spanish_verb_suffix_rules`, `spanish_verb_irregulars`, `spanish_unsupported_words` — repositorio morfológico y léxico del español.
- `signals` — registro único de transmisiones recibidas por día y voz.
- `lexicon_corrections` — auditoría de cambios aplicados por directivas `CORRECCION`.
- `translations` — bitácora completa de solicitudes, correcciones aplicadas, IR serializada, salidas, resultado de validación y snapshot léxico activo.

---

## 5. Análisis de Errores y Casos Borde Resueltos
1. **Falsos positivos de Levenshtein sobre palabras reales no soportadas:** Palabras como `armas` (distancia 2 de `aguas`) o `tienen` (distancia 1 de `vienen`) están registradas en `spanish_unsupported_words`, impidiendo su mutación y activando el rechazo explicativo conforme a la condición *"No se inventa nada"*.
2. **Colisión fonográfica `k` vs `qu`:** Errores como `keremos` están a distancia estándar 1 de `seremos` y 2 de `queremos`. La función `spanishOrthographicDistance` normaliza `ke→que` y `ki→qui` antes de medir distancia, corrigiendo `keremos → queremos`.
3. **Homografía acentual:** El normalizador conserva las tildes para distinguir `envió` (pretérito) de `envío` (presente), `tú` (pronombre) de `tu` (posesivo) y `él` (pronombre) de `el` (artículo).
4. **Concordancia sujeto-verbo posverbal:** En preguntas como *"¿Vieron nuestro planeta?"*, el analizador verifica que `nuestro planeta` (`3s`) no concuerda en número con `vieron` (`3p`), asignándolo correctamente como objeto directo y reconstruyendo el sujeto `ustedes`.
5. **Preposición temporal/locativa opcional `"en"`:** En construcciones como *"Nosotros esperaremos en seis ciclos"* o *"En 2 ciclos vendrán"*, el parser captura el sintagma nominal tras `"en"` como `TemporalPhrase` en la IR y los generadores lo integran sin preposición (ya que Kethari y Ozh carecen de preposiciones), manteniendo intacto el rechazo si el núcleo tras `"en"` está fuera del manual (ej. *"Llegaremos en armas"*).

---

## 6. Declaración de Uso de Herramientas de Inteligencia Artificial
De conformidad con la sección 7 del documento del proyecto, se declara que durante la fase de diseño arquitectónico y revisión de casos borde se consultó un modelo de inteligencia artificial generativa (Gemini) como herramienta de apoyo para contrastar el diseño del esquema temporal SQLite (SCD Tipo 2), la estructura del autómata finito determinista sobre runas UTF-8 en Go, la interfaz de línea de comandos y la verificación de casos de prueba frente a las señales de las semanas 1 y 2. Todo el código fuente, la gramática BNF, las pruebas automatizadas y las decisiones lingüísticas fueron verificados, integrados y defendidos por los integrantes del equipo.
