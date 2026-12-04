package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	_ "modernc.org/sqlite"
)

// OpenAndMigrate abre la base de datos SQLite local con pragmas estrictos
// y aplica las migraciones iniciales y evolutivas de forma idempotente.
func OpenAndMigrate(ctx context.Context, dbPath string, migrationsDir string) (*sql.DB, error) {
	if dbPath != ":memory:" {
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("creando directorio de BD: %w", err)
			}
		}
	}

	dsn := dbPath
	if dbPath != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate", dbPath)
	} else {
		dsn = "file::memory:?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	}

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abriendo SQLite: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("verificando conexión SQLite: %w", err)
	}

	if _, err := sqlDB.ExecContext(ctx, `PRAGMA foreign_keys = ON;`); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("activando foreign_keys: %w", err)
	}

	if err := ensureMigrated(ctx, sqlDB, migrationsDir); err != nil {
		sqlDB.Close()
		return nil, err
	}

	return sqlDB, nil
}

func ensureMigrated(ctx context.Context, sqlDB *sql.DB, migrationsDir string) error {
	schemaPath := filepath.Join(migrationsDir, "001_schema.sql")
	schemaBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		return fmt.Errorf("leyendo %s: %w", schemaPath, err)
	}
	if _, err := sqlDB.ExecContext(ctx, string(schemaBytes)); err != nil {
		return fmt.Errorf("ejecutando esquema inicial: %w", err)
	}

	var count int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM manual_versions`).Scan(&count); err != nil {
		return fmt.Errorf("consultando manual_versions: %w", err)
	}
	if count == 0 {
		seedPath := filepath.Join(migrationsDir, "002_seed_v07.sql")
		seedBytes, err := os.ReadFile(seedPath)
		if err != nil {
			return fmt.Errorf("leyendo %s: %w", seedPath, err)
		}
		if _, err := sqlDB.ExecContext(ctx, string(seedBytes)); err != nil {
			return fmt.Errorf("ejecutando semilla v0.7: %w", err)
		}
	}

	// Migraciones evolutivas (003, 004, ...): se aplican en orden alfabético en cada
	// arranque, por eso cada una debe ser idempotente (ON CONFLICT, UPDATE, IF NOT EXISTS).
	evolutive, err := filepath.Glob(filepath.Join(migrationsDir, "*.sql"))
	if err != nil {
		return fmt.Errorf("listando migraciones: %w", err)
	}
	sort.Strings(evolutive)
	for _, path := range evolutive {
		name := filepath.Base(path)
		if name == "001_schema.sql" || name == "002_seed_v07.sql" {
			continue
		}
		migBytes, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("leyendo %s: %w", name, err)
		}
		if _, execErr := sqlDB.ExecContext(ctx, string(migBytes)); execErr != nil {
			return fmt.Errorf("ejecutando migración %s: %w", name, execErr)
		}
	}

	return nil
}
