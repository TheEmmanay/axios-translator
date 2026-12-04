# Proyecto Final: Expediente Axios (Go)

Traductor simbólico determinista de español a **Kethari** y **Ozh** desarrollado en **Go** para la asignatura *Procesadores de Lenguaje* (Universidad Autónoma de Manizales).

---
## integrantes
### Emanuel Gómez Franco 
### Juan David Marin Gómez 
### Jhonatan Alejandro Galindo Castañeda 
### Luis Felipe Gonzalez lopez
---

## Características técnicas
- **Cero dependencias externas de NLP o generadores**: Todo el análisis léxico (AFD sobre `[]rune`), corrección ortográfica (distancia de Levenshtein con equivalencia fonográfica española `k`/`qu`), análisis morfológico verbal, análisis sintáctico descendente recursivo (BNF), representación intermedia (`SentenceIR`), generación y validación independiente están escritos desde cero en Go estándar.
- **Almacenamiento local SQLite sin CGo (`modernc.org/sqlite`)**: Todo el léxico, sistemas numéricos posicionales (base 6 en Kethari y base 10 en Ozh), reglas gramaticales, señales e historial versionado (SCD Tipo 2) residen en SQLite (`migrations/001_schema.sql`, `002_seed_v07.sql`, `003_prep_en.sql`).
- **Actualización dinámica sin recompilar**: La orden `cargar` incorpora archivos de señales y correcciones del manual (`data/senales_semana1.txt`, `data/senales_semana2.txt`) manteniendo trazabilidad histórica completa.
- **Interfaz CLI enriquecida con colores ANSI y trazabilidad completa**: Paneles estructurados, etiquetas `[VALIDADO]` / `[BLOQUEADO]`, desglose de las 8 fases con `--traza`, soporte para `--no-color` y ayuda interactiva (`axios ayuda`).

---

## Guía Paso a Paso desde Cero

### Paso 1: Verificar requisitos previos
Asegúrate de tener instalado **Go 1.22 o superior**:
```bash
go version
```
Descomprime el archivo `axios-translator-actualizado.zip` y entra en la carpeta raíz del proyecto:
```bash
cd axios-translator
```

### Paso 2: Compilar el ejecutable (100% sin conexión a internet)
El proyecto incluye la carpeta `vendor/` con todas las dependencias empaquetadas localmente, por lo que compila sin acceso a red:

- **En Windows (PowerShell / CMD):**
  ```powershell
  $env:CGO_ENABLED="0"
  go build -mod=vendor -o axios.exe ./cmd/axios
  ```
- **En Linux / macOS:**
  ```bash
  CGO_ENABLED=0 go build -mod=vendor -o axios ./cmd/axios
  ```

### Paso 3: Ejecutar la batería completa de pruebas automatizadas
Verifica los 34 casos oficiales del expediente, los validadores independientes y las pruebas de estrés:
```bash
go test -mod=vendor -v ./tests/...
```

### Paso 4: Inicializar la base de datos y cargar la Semana 1 (Manual v0.7)
Al ejecutar cualquier orden por primera vez, el sistema crea automáticamente `axios.db` y aplica las migraciones SQL:
```bash
./axios cargar data/senales_semana1.txt
```
*(En Windows usa `.\axios.exe cargar data/senales_semana1.txt`)*

### Paso 5: Traducir oraciones y revisar la traza interna de 8 fases
```bash
./axios traducir "¿Cuándo vendrán ustedes?" --traza
./axios traducir "Nosotros esperaremos en seis ciclos."
./axios traducir "¿Quieren tierra?"
```

### Paso 6: Incorporar la Semana 2 (Manual v0.8) SIN recompilar
```bash
./axios cargar data/senales_semana2.txt
```
Comprueba cómo `teka` pasa de significar `"tierra"` a `"territorio reclamado"` sin recompilar el binario:
```bash
./axios traducir "¿Quieren tierra?"
./axios traducir "Ellos no quieren territorios reclamados."
```

### Paso 7: Auditar palabras, historial y retrotraducción
```bash
# Evolución histórica (SCD Tipo 2) y señales donde aparece un término
./axios palabra teka

# Qué significaba una palabra en una fecha concreta (SCD Tipo 2)
./axios palabra teka en 2026-03-10

# Historial completo o filtrado por fecha ISO
./axios historial
./axios historial desde 2026-03-01

# Retrotraducción de Kethari u Ozh de vuelta al español
./axios retrotraducir kethari "anul parn thal"
./axios retrotraducir ozh "lom tho oruvi ilu"

# Ayuda interactiva en consola
./axios ayuda
```

---

## Opciones globales de la CLI
- `-db <ruta>`: Ruta al archivo SQLite (por defecto `axios.db`).
- `-migrations <dir>`: Carpeta de scripts SQL (por defecto `migrations`).
- `--no-color`: Desactiva los colores ANSI de la terminal.
