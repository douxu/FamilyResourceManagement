package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	domainitem "family-resource-management/internal/domain/item"
	"family-resource-management/internal/infrastructure/persistence/sqlite"
)

func openItemTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "items.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestItemRepositoryCreateFullItem(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	repo := sqlite.NewItemRepository(db)

	now := time.Date(2026, 11, 10, 12, 34, 56, 0, time.UTC)
	expiry := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	purchased := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)
	it, err := domainitem.New(domainitem.NewParams{
		ID:          "item-full",
		FamilyID:    "family-1",
		Name:        "咖啡豆",
		Category:    "食品",
		Location:    "厨房",
		Quantity:    domainitem.Quantity{Amount: 2, Unit: "包"},
		ExpiryDate:  &expiry,
		PurchasedAt: &purchased,
		Notes:       "刚买的",
	}, now)
	if err != nil {
		t.Fatalf("new item: %v", err)
	}

	if err := repo.Create(ctx, it); err != nil {
		t.Fatalf("create: %v", err)
	}

	var (
		id, name, category, location, unit, notes string
		amount                                    float64
		expiryRaw, purchasedRaw                   sql.NullString
		createdAt, updatedAt                      string
	)
	err = db.QueryRowContext(ctx, `
SELECT id, name, category, location,
       quantity_amount, quantity_unit,
       expiry_date, purchased_at, notes,
       created_at, updated_at
FROM items
WHERE id = ?`, it.ID).Scan(
		&id, &name, &category, &location,
		&amount, &unit,
		&expiryRaw, &purchasedRaw, &notes,
		&createdAt, &updatedAt,
	)
	if err != nil {
		t.Fatalf("query item: %v", err)
	}

	if id != "item-full" || name != "咖啡豆" || category != "食品" || location != "厨房" {
		t.Fatalf("unexpected item fields: id=%q name=%q category=%q location=%q", id, name, category, location)
	}
	if amount != 2 || unit != "包" || notes != "刚买的" {
		t.Fatalf("unexpected quantity/notes: amount=%v unit=%q notes=%q", amount, unit, notes)
	}
	if expiryRaw.Valid != true || expiryRaw.String != expiry.UTC().Format(time.RFC3339) {
		t.Fatalf("unexpected expiry_date: %+v", expiryRaw)
	}
	if purchasedRaw.Valid != true || purchasedRaw.String != purchased.UTC().Format(time.RFC3339) {
		t.Fatalf("unexpected purchased_at: %+v", purchasedRaw)
	}
	if createdAt != now.Format(time.RFC3339) || updatedAt != now.Format(time.RFC3339) {
		t.Fatalf("unexpected timestamps: created_at=%q updated_at=%q", createdAt, updatedAt)
	}
}

func TestItemRepositoryCreateMinimalItem(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	repo := sqlite.NewItemRepository(db)

	now := time.Date(2026, 11, 10, 12, 34, 56, 0, time.UTC)
	it, err := domainitem.New(domainitem.NewParams{
		ID:       "item-minimal",
		FamilyID: "family-1",
		Name:     "备用电池",
	}, now)
	if err != nil {
		t.Fatalf("new item: %v", err)
	}

	if err := repo.Create(ctx, it); err != nil {
		t.Fatalf("create: %v", err)
	}

	var expiryRaw, purchasedRaw sql.NullString
	var amount float64
	var unit, category, location, notes string
	err = db.QueryRowContext(ctx, `
SELECT quantity_amount, quantity_unit, category, location,
       expiry_date, purchased_at, notes
FROM items
WHERE id = ?`, it.ID).Scan(
		&amount, &unit, &category, &location,
		&expiryRaw, &purchasedRaw, &notes,
	)
	if err != nil {
		t.Fatalf("query item: %v", err)
	}

	if amount != 0 || unit != "" {
		t.Fatalf("quantity = %v %q, want 0 empty", amount, unit)
	}
	if category != "" || location != "" || notes != "" {
		t.Fatalf("unexpected empty fields: category=%q location=%q notes=%q", category, location, notes)
	}
	if expiryRaw.Valid || purchasedRaw.Valid {
		t.Fatalf("nullable dates should be NULL: expiry=%+v purchased=%+v", expiryRaw, purchasedRaw)
	}
}

func createRepoItem(t *testing.T, repo *sqlite.ItemRepository, id, familyID, name, category, location string, amount float64, unit string, expiry *time.Time) *domainitem.Item {
	t.Helper()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	it, err := domainitem.New(domainitem.NewParams{
		ID:         id,
		FamilyID:   familyID,
		Name:       name,
		Category:   category,
		Location:   location,
		Quantity:   domainitem.Quantity{Amount: amount, Unit: unit},
		ExpiryDate: expiry,
	}, now)
	if err != nil {
		t.Fatalf("new item %s: %v", id, err)
	}
	if err := repo.Create(context.Background(), it); err != nil {
		t.Fatalf("create item %s: %v", id, err)
	}
	return it
}

func TestItemRepositorySearchFiltersAndPaginates(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	repo := sqlite.NewItemRepository(db)

	createRepoItem(t, repo, "a-battery", "family-a", "5 号电池", "日用品", "储藏室", 8, "节", nil)
	createRepoItem(t, repo, "a-coffee", "family-a", "咖啡豆", "食品", "厨房", 2, "包", nil)
	createRepoItem(t, repo, "b-battery", "family-b", "5 号电池", "日用品", "储藏室", 1, "节", nil)

	items, total, err := repo.Search(ctx, domainitem.SearchFilter{
		FamilyID: "family-a",
		Keyword:  "电池",
		Category: "日用品",
		Location: "储藏室",
		Limit:    20,
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != "a-battery" {
		t.Fatalf("search result = %+v total=%d", items, total)
	}

	items, total, err = repo.Search(ctx, domainitem.SearchFilter{
		FamilyID: "family-a",
		Limit:    1,
		Offset:   1,
	})
	if err != nil {
		t.Fatalf("paginated search: %v", err)
	}
	if total != 2 || len(items) != 1 {
		t.Fatalf("pagination result = %+v total=%d", items, total)
	}

	items, total, err = repo.Search(ctx, domainitem.SearchFilter{
		FamilyID: "family-a",
		Keyword:  "不存在",
		Limit:    20,
	})
	if err != nil {
		t.Fatalf("empty search: %v", err)
	}
	if total != 0 || len(items) != 0 {
		t.Fatalf("empty search result = %+v total=%d", items, total)
	}
}

func TestItemRepositoryListExpiring(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	repo := sqlite.NewItemRepository(db)

	near := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	far := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	deadline := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)

	createRepoItem(t, repo, "a-milk", "family-a", "牛奶", "食品", "冰箱", 1, "盒", &near)
	createRepoItem(t, repo, "a-coffee", "family-a", "咖啡豆", "食品", "厨房", 2, "包", &far)
	createRepoItem(t, repo, "a-no-expiry", "family-a", "纸巾", "日用品", "客厅", 3, "包", nil)
	createRepoItem(t, repo, "b-milk", "family-b", "牛奶", "食品", "冰箱", 1, "盒", &near)

	items, total, err := repo.ListExpiring(ctx, domainitem.ExpiringFilter{
		FamilyID: "family-a",
		Deadline: deadline,
		Category: "食品",
		Limit:    20,
	})
	if err != nil {
		t.Fatalf("list expiring: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != "a-milk" {
		t.Fatalf("expiring result = %+v total=%d", items, total)
	}

	items, total, err = repo.ListExpiring(ctx, domainitem.ExpiringFilter{
		FamilyID: "family-a",
		Deadline: deadline,
		Limit:    20,
	})
	if err != nil {
		t.Fatalf("list all expiring: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("all expiring result = %+v total=%d", items, total)
	}
}

func TestItemRepositoryCreateRejectsNilItem(t *testing.T) {
	db := openItemTestDB(t)
	repo := sqlite.NewItemRepository(db)

	if err := repo.Create(context.Background(), nil); err == nil {
		t.Fatal("expected an error for nil item")
	}
}

func TestItemRepositoryCreateRejectsDuplicateID(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	repo := sqlite.NewItemRepository(db)

	now := time.Date(2026, 11, 10, 12, 34, 56, 0, time.UTC)
	it, err := domainitem.New(domainitem.NewParams{ID: "duplicate-id", FamilyID: "family-1", Name: "咖啡豆"}, now)
	if err != nil {
		t.Fatalf("new item: %v", err)
	}

	if err := repo.Create(ctx, it); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := repo.Create(ctx, it); err == nil {
		t.Fatal("expected duplicate primary key error")
	} else if errors.Is(err, sqlite.ErrRepositoryNotImplemented) {
		t.Fatalf("unexpected not-implemented error: %v", err)
	}
}
