# Bitácora de Decisiones Técnicas — Expediente Axios

Este documento registra las decisiones de diseño adoptadas ante ambigüedades o vacíos del *Manual de decodificación (versión 0.7)*, indicando alternativas evaluadas, justificación y prueba automatizada vinculada.

---

### Decisión 1 — Distinción de clusividad entre `anul` y `anir` ("nosotros")
- **Fecha:** Semana 1 (2026-03-05)
- **Problema:** El manual v0.7 lista dos formas en Kethari para "nosotros" (`anul` y `anir`), señalando en la sección 3.5 que el equipo lingüístico no ha llegado a un acuerdo sobre su diferencia.
- **Opciones consideradas:**
  1. Elegir `anul` o `anir` aleatoriamente.
  2. Usar exclusivamente `anul` ignorando `anir`.
  3. Modelar **clusividad** (distinción inclusivo/exclusivo): emplear `anir` (exclusivo) cuando el objeto de la oración refiere al interlocutor (`2s` o `2p`, excluyendo al oyente del "nosotros"), y `anul` (inclusivo/general) en los demás contextos.
- **Decisión tomada:** Opción 3 (clusividad).
- **Evidencia y prueba:** En la señal del Día 4 (`anir ulesh nukorok` = *"Nosotros no los vimos a ustedes"*), el sujeto es 1ª persona plural y el objeto es `ulesh` (2ª plural), mientras que en el Día 2 (`anul parn thal` = *"Nosotros queremos paz"*) y Día 7 (`anul ti-vo lunesh tepime`) no hay objeto de 2ª persona. Verificado en `tests/axios_test.go` (Caso #4 vs Casos #1, #2, #7).

---

### Decisión 2 — Selección de la partícula evidencial obligatoria en Ozh (`zi`, `mar`, `tho`)
- **Fecha:** Semana 1 (2026-03-07)
- **Problema:** La gramática de Ozh exige colocar justo después del verbo una de tres partículas (`zi` = lo vimos, `mar` = nos lo dijeron, `tho` = lo deducimos), pero el español no posee morfemas evidenciales obligatorios.
- **Opciones consideradas:**
  1. Fijar siempre `tho` en todas las oraciones.
  2. Asignar la partícula según la modalidad discursiva y el contenido semántico del verbo: `mar` en oraciones interrogativas (interpelación dialógica al interlocutor), `zi` en oraciones declarativas con percepción visual directa (`ver`), y `tho` por defecto en el resto de enunciados declarativos.
- **Decisión tomada:** Opción 2.
- **Evidencia y prueba:** Las señales interrogativas de los Días 5 (`ʔasur mar shavi wem`) y 9 (`ʔanem tho shavi wis` / `mar` en interrogación dialógica), las declaraciones de percepción directa de los Días 1 (`ʔoka dra zi`) y 4 (`ne ʔim zi ʔenka gor`), y las afirmaciones generales de los Días 2 (`lom tho oruvi ilu`), 3 (`venu sur tho ois-ulo gor`) y 10 (`ne lom tho oruvi ilu`). Verificado en `tests/axios_test.go` (Casos #1–#25).

---

### Decisión 3 — Resolución de sujeto omitido en 3ª persona plural (`¿Cuándo llegan?`)
- **Fecha:** Semana 1 (2026-03-09)
- **Problema:** En español, las formas verbales de 3ª persona plural (`llegan`, `vienen`, `quieren`) son idénticas para *ellos/ellas* y para *ustedes*. Cuando el sujeto se omite en una pregunta (ej. *"¿Cuándo llegan?"*), se requiere determinar si va dirigida a `ustedes` (`ulesh`/`shavi`) o se refiere a `ellos` (`iresh`/`oruvi`).
- **Opciones consideradas:**
  1. Mapear siempre la 3ª persona plural omitida a `ellos` (`iresh`/`oruvi`).
  2. Aplicar pragmática diplomática: en **oraciones interrogativas** sin sujeto explícito en `3p`, mapear a `ustedes` (`ulesh`/`shavi`), asumiendo que el gobierno terrestre interpela directamente a la civilización receptora; en **oraciones declarativas** sin sujeto explícito en `3p`, mapear a `ellos` (`iresh`/`oruvi`).
- **Decisión tomada:** Opción 2.
- **Evidencia y prueba:** Señal del Día 5 (`kom ulesh vinime ka` / `ʔasur mar shavi wem` = *"¿Cuándo vendrán/vienen ustedes?"*). Verificado en `tests/axios_test.go` (Casos #8, #9, #10, #13, #27).

---

### Decisión 4 — Sistema numérico posicional en base 6 para Kethari
- **Fecha:** Semana 2 (2026-03-12)
- **Problema:** La tabla 3.2 del manual v0.7 solo lista dígitos del 0 al 5 en Kethari (`vo`, `ti`, `ra`, `sel`, `mok`, `pai`), y la sección 3.5 indica que no se encontraron palabras para 6, 7, 8 ni 9.
- **Opciones consideradas:**
  1. Rechazar cualquier cantidad mayor a 5 en Kethari.
  2. Deducir un sistema posicional en **base 6** encadenando dígitos mediante guiones (`-`).
- **Decisión tomada:** Opción 2 (base 6 posicional).
- **Evidencia y prueba:** Tres señales registradas confirman matemáticamente la base 6:
  - Día 3: `ra-sel` = $2 	imes 6 + 3 = 15$ (*"Quince naves llegaron"*).
  - Día 7: `ti-vo` = $1 	imes 6 + 0 = 6$ (*"Nosotros esperaremos seis ciclos"*).
  - Día 10 (Semana 2): `mok-ra` = $4 	imes 6 + 2 = 26$ (*"Nosotros vimos veintiséis estrellas"*).
  Verificado en `tests/axios_test.go` (Casos #3, #7, #22, #23, #24).

---

### Decisión 5 — Tratamiento de `un` / `una` frente a `uno` (artículo indefinido vs numeral)
- **Fecha:** Semana 2 (2026-03-14)
- **Problema:** Ni Kethari ni Ozh poseen artículos. En español, `un` y `una` funcionan normalmente como artículos indefinidos (*"Enviar un mensaje"*), pero tras centenas o millares actúan como componente numérico (*"ciento un ciclos"*).
- **Opciones consideradas:**
  1. Traducir siempre `un`/`una` como el dígito `1` (`ti` / `ois`).
  2. Omitir `un`/`una` cuando precede directamente a un sustantivo como artículo indefinido, y computarlo como `1` únicamente cuando forma parte de una secuencia numérica compuesta (`ciento un`, `treinta y un`, `mil una`).
- **Decisión tomada:** Opción 2.
- **Evidencia y prueba:** Día 1 (`ʔoka dra zi ʔenka vesh` = *"Antes enviamos un mensaje"*, sin `ois`) y Día 9 (`ir yorr mi ka` = *"¿Es él una criatura?"*, sin `ti`). Verificado en `tests/axios_test.go` (Caso #11).

---

### Decisión 6 — Desambiguación de homógrafos temporales (`-amos` / `-imos`)
- **Fecha:** Semana 2 (2026-03-16)
- **Problema:** En español, las formas de 1ª persona plural de los verbos en `-ar` e `-ir` (`enviamos`, `llegamos`, `hablamos`, `escuchamos`, `esperamos`, `visitamos`) son idénticas en presente y en pretérito perfecto simple.
- **Opciones consideradas:**
  1. Asumir siempre pasado.
  2. Resolver hacia **pasado** cuando exista un marcador adverbial retrospectivo explícito (`antes`, `ayer`, `ya`), y hacia **presente** por defecto en ausencia de marca temporal.
- **Decisión tomada:** Opción 2.
- **Evidencia y prueba:** Verificado en `tests/axios_test.go` (Caso #2 `"Nosotros enviamos mensajes"` en presente vs Caso #34 `"Antes ellos visitaron nuestro mundo"` en pasado).

---

### Decisión 7 — Gestión de correcciones semánticas entre semanas (`teka` en v0.8)
- **Fecha:** Semana 3 (2026-03-19)
- **Problema:** En `senales_semana2.txt`, la directiva `CORRECCION|kethari|teka|tierra|territorio reclamado` redefine el significado de `teka` en Kethari, dejando al concepto `tierra` sin palabra asignada en Kethari y al nuevo concepto `territorio reclamado` sin palabra en Ozh.
- **Opciones consideradas:**
  1. Sobrescribir la tabla perdiendo el significado histórico de v0.7 o inventar un sinónimo aproximado.
  2. Implementar versionado temporal SCD Tipo 2 en SQLite: cerrar la vigencia de `teka = tierra` en v0.7, registrar `teka = territorio reclamado` en v0.8, y bloquear con explicación explícita la salida de la lengua que carezca de término vigente, cumpliendo la tercera condición de Axios (*"No se inventa nada"*).
- **Decisión tomada:** Opción 2.
- **Evidencia y prueba:** Verificado en `tests/axios_test.go` (Casos #31, #32 y #33).

---

### Decisión 8 — Preposición temporal/locativa opcional `"en"` ante sintagmas nominales
- **Fecha:** Semana 3 (2026-03-21)
- **Problema:** En español es natural expresar intervalos temporales o ubicaciones mediante la preposición `"en"` (*"Nosotros esperaremos en seis ciclos"*, *"Llegarán en quince ciclos"*, *"En 2 ciclos vendrán"*), mientras que ni Kethari ni Ozh poseen preposiciones en el manual v0.7/v0.8.
- **Opciones consideradas:**
  1. Rechazar toda oración que contenga la preposición `"en"`.
  2. Admitir `"en"` como introductor opcional de un complemento nominal (`TemporalPhrase` en `SentenceIR`), elidiéndola al sintetizar Kethari (`SOV`) y Ozh (`VSO`) y exigiendo siempre que el sustantivo núcleo pertenezca al léxico vigente.
- **Decisión tomada:** Opción 2.
- **Evidencia y prueba:** Permite expresar tanto *"Nosotros esperaremos seis ciclos"* como *"Nosotros esperaremos en seis ciclos"* (`anul ti-vo lunesh tepime` / `venu bo tho ʔenka sab drüm`) sin inventar partículas inexistentes, mientras sigue rechazando expresiones con sustantivos fuera de dominio como *"Llegaremos en armas"*. Verificado en `tests/exhaustive_stress_test.go` (`TestExhaustiveOptionalPrepEn`).

---

### Decisión 9 — Ambigüedad artículo/clítico en `lo`, `la`, `los`, `las` sin sujeto explícito
- **Fecha:** 2026-12-03
- **Problema:** `los`, `la`, `las` y `lo` pueden ser artículo (*"Los mensajes llegaron"*) o pronombre objeto (*"Los vimos"*). Cuando la oración omite el sujeto, el parser los tomaba como artículo y esperaba un sustantivo, por lo que rechazaba *"Ya los escuchamos."*, la frase de la señal desconocida del Día 6.
- **Opciones consideradas:**
  1. Tratarlos siempre como artículo (comportamiento anterior; rechaza frases válidas).
  2. Tratarlos siempre como clítico (rompe *"La nave llegó"*).
  3. Mirar un token adelante (*lookahead*): si el siguiente token es un verbo y no un sustantivo, es clítico; si no, es artículo.
- **Decisión tomada:** Opción 3, implementada en `isCliticBeforeVerb` (`internal/pipeline/parser.go`).
- **Evidencia y prueba:** *"Ya los escuchamos."* → `anul iresh rhuok` / `ʔoka nem tho ʔenka oruvi`; *"Los vimos."* y *"La quieren."* se traducen; *"La nave llegó."* y *"Los mensajes llegaron."* siguen usando el artículo. Verificado en `tests/regression_test.go` (`TestRegressionCliticsAndManana`).

---

### Decisión 10 — Consulta del significado de una palabra en una fecha
- **Fecha:** 2026-12-03
- **Problema:** El sistema debe responder *"qué se creía en ese momento que significaba cada palabra"*. El repositorio ya guardaba la vigencia (SCD Tipo 2), pero la CLI solo mostraba el historial completo.
- **Opciones consideradas:**
  1. Mostrar siempre todo el historial y dejar que el usuario lo interprete.
  2. Agregar la forma `palabra <término> en <AAAA-MM-DD>`, que filtra por `valid_from_at <= fecha < valid_to_at`.
- **Decisión tomada:** Opción 2. La fecha se toma hasta las 23:59:59 UTC de ese día. Además, la forma plegada de *"mañana"* se corrigió a `mañana` (el normalizador conserva la ñ) mediante `migrations/004_fix_manana.sql`, y las migraciones posteriores a la semilla se aplican en orden y de forma idempotente.
- **Evidencia y prueba:** `axios palabra teka en 2026-03-10` → `tierra`; tras cargar la semana 2, la fecha actual → `territorio reclamado`. Verificado en `tests/regression_test.go` (`TestLexiconMeaningAtDate`).

---

### Decisión 11 — Desempate por letras omitidas y verbos intransitivos con objeto
- **Fecha:** 2026-12-04
- **Problema:** En pruebas manuales, *"¿Cuándo vendrán ustede?"* producía `kom ulesh ul vinime ka`. El corrector tenía un empate de distancia 1 entre `usted` y `ustedes` y elegía `usted`; luego el parser aceptaba `usted` como objeto de *venir*, que es intransitivo. Además, *"hol mundo"* daba el mensaje confuso *se encontró ""* al llegar al final sin verbo.
- **Opciones consideradas:**
  1. Dejar el empate al orden del vocabulario (produce traducciones sin sentido).
  2. En empate, preferir el candidato que empieza con la palabra escrita (el usuario omitió letras al final, error muy frecuente, por ejemplo la *s* final).
  3. Rechazar en el parser un objeto directo con verbos marcados `"transitive": false` en el léxico (venir, llegar, hablar).
- **Decisión tomada:** Opciones 2 y 3 juntas. El desempate está en `CorrectTokens` (`corrector.go`) y la validación en `resolveClause` (`parser.go`), usando el metadato `transitive` que ya existía en SQLite. El mensaje de fin de oración ahora dice *la oración terminó sin un verbo conjugado*.
- **Evidencia y prueba:** *"¿Cuándo vendrán ustede?"* → `ustede → ustedes`, `kom ulesh vinime ka` / `venu ʔasur mar shavi wem`. *"¿Cuándo vendrán tú?"* y *"Ellos llegan usted."* se bloquean con explicación. Las correcciones previas (`keremos`, `pas`, `kuando`, `bienen`, `sinco`, `siclos`) no cambian. Verificado en `tests/regression_test.go` (`TestRegressionTruncatedTypoAndIntransitive`).
