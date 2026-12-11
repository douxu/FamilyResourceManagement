package sqlite_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"family-resource-management/internal/infrastructure/persistence/sqlite"
)

func TestOpenAppliesMigrations(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var table string
	if err := db.QueryRowContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'items'`,
	).Scan(&table); err != nil {
		t.Fatalf("items table not found: %v", err)
	}
	if table != "items" {
		t.Fatalf("table = %q, want items", table)
	}

	var applied int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM schema_migrations WHERE version = '001_init.sql'`,
	).Scan(&applied); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if applied != 1 {
		t.Fatalf("applied migrations = %d, want 1", applied)
	}
}

func TestMigrationAssignsLegacyFamilyToExistingItems(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw database: %v", err)
	}

	initSQL, err := os.ReadFile("migrations/001_init.sql")
	if err != nil {
		t.Fatalf("read 001 migration: %v", err)
	}
	if _, err := raw.ExecContext(ctx, string(initSQL)); err != nil {
		t.Fatalf("apply 001 schema: %v", err)
	}
	if _, err := raw.ExecContext(ctx, `
CREATE TABLE schema_migrations (
    version    TEXT PRIMARY KEY,
    applied_at TEXT NOT NULL
)`); err != nil {
		t.Fatalf("create schema_migrations: %v", err)
	}
	if _, err := raw.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, applied_at) VALUES ('001_init.sql', '2026-01-01T00:00:00Z')`,
	); err != nil {
		t.Fatalf("record 001 migration: %v", err)
	}
	if _, err := raw.ExecContext(ctx, `
INSERT INTO items (
    id, name, category, location, quantity_amount, quantity_unit,
    expiry_date, purchased_at, notes, created_at, updated_at
) VALUES ('legacy-item', '旧物品', '', '', 1, '件', NULL, NULL, '', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
	); err != nil {
		t.Fatalf("insert legacy item: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close raw database: %v", err)
	}

	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open migrated database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var familyID string
	if err := db.QueryRowContext(ctx,
		`SELECT family_id FROM items WHERE id = 'legacy-item'`,
	).Scan(&familyID); err != nil {
		t.Fatalf("query legacy item family: %v", err)
	}
	if familyID != "legacy" {
		t.Fatalf("family_id = %q, want legacy", familyID)
	}

	var legacyFamilies int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM families WHERE id = 'legacy'`,
	).Scan(&legacyFamilies); err != nil {
		t.Fatalf("query legacy family: %v", err)
	}
	if legacyFamilies != 1 {
		t.Fatalf("legacy families = %d, want 1", legacyFamilies)
	}

	var applied int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM schema_migrations`,
	).Scan(&applied); err != nil {
		t.Fatalf("query migrations: %v", err)
	}
	if applied != 2 {
		t.Fatalf("applied migrations = %d, want 2", applied)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	db, err = sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var applied int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM schema_migrations`,
	).Scan(&applied); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if applied != 2 {
		t.Fatalf("applied migrations = %d, want 2", applied)
	}
}
