package item_test

import (
	"errors"
	"testing"
	"time"

	domainitem "family-resource-management/internal/domain/item"
)

func mustDate(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		t.Fatalf("parse date %q: %v", value, err)
	}
	return parsed
}

func newValidItem(t *testing.T) *domainitem.Item {
	t.Helper()
	now := mustDate(t, "2026-01-01")
	it, err := domainitem.New(domainitem.NewParams{
		ID:       "item-1",
		FamilyID: "family-1",
		Name:     "  咖啡豆  ",
		Category: " food ",
		Location: " 厨房 ",
		Quantity: domainitem.Quantity{Amount: 2, Unit: " 包 "},
		Notes:    "  备用  ",
	}, now)
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	return it
}

func TestNew(t *testing.T) {
	it := newValidItem(t)

	if it.FamilyID != "family-1" {
		t.Fatalf("family_id = %q, want family-1", it.FamilyID)
	}
	if it.Name != "咖啡豆" {
		t.Fatalf("name = %q, want 咖啡豆", it.Name)
	}
	if it.Category != "food" {
		t.Fatalf("category = %q, want food", it.Category)
	}
	if it.Location != "厨房" {
		t.Fatalf("location = %q, want 厨房", it.Location)
	}
	if it.Quantity.Unit != "包" {
		t.Fatalf("unit = %q, want 包", it.Quantity.Unit)
	}
	if it.Notes != "备用" {
		t.Fatalf("notes = %q, want 备用", it.Notes)
	}
	if !it.CreatedAt.Equal(mustDate(t, "2026-01-01")) {
		t.Fatalf("created_at = %v", it.CreatedAt)
	}
}

func TestNewValidation(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name    string
		params  domainitem.NewParams
		wantErr error
	}{
		{
			name:    "missing id",
			params:  domainitem.NewParams{FamilyID: "family-1", Name: "电池"},
			wantErr: domainitem.ErrIDRequired,
		},
		{
			name:    "missing family id",
			params:  domainitem.NewParams{ID: "1", Name: "电池"},
			wantErr: domainitem.ErrFamilyIDRequired,
		},
		{
			name:    "missing name",
			params:  domainitem.NewParams{ID: "1", FamilyID: "family-1", Name: "   "},
			wantErr: domainitem.ErrNameRequired,
		},
		{
			name:    "negative quantity",
			params:  domainitem.NewParams{ID: "1", FamilyID: "family-1", Name: "电池", Quantity: domainitem.Quantity{Amount: -1, Unit: "节"}},
			wantErr: domainitem.ErrQuantityNegative,
		},
		{
			name:    "missing unit",
			params:  domainitem.NewParams{ID: "1", FamilyID: "family-1", Name: "电池", Quantity: domainitem.Quantity{Amount: 1}},
			wantErr: domainitem.ErrUnitRequired,
		},
		{
			name:    "blank unit",
			params:  domainitem.NewParams{ID: "1", FamilyID: "family-1", Name: "电池", Quantity: domainitem.Quantity{Amount: 1, Unit: "   "}},
			wantErr: domainitem.ErrUnitRequired,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := domainitem.New(tc.params, now); !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestNewRejectsExpiryBeforePurchase(t *testing.T) {
	now := mustDate(t, "2026-01-01")
	expiry := mustDate(t, "2026-05-01")
	purchased := mustDate(t, "2026-06-01")

	_, err := domainitem.New(domainitem.NewParams{
		ID:          "item-1",
		FamilyID:    "family-1",
		Name:        "牛奶",
		ExpiryDate:  &expiry,
		PurchasedAt: &purchased,
	}, now)
	if !errors.Is(err, domainitem.ErrExpiryBeforePurchase) {
		t.Fatalf("error = %v, want ErrExpiryBeforePurchase", err)
	}

	// The same calendar date is allowed for both fields.
	_, err = domainitem.New(domainitem.NewParams{
		ID:          "item-2",
		FamilyID:    "family-1",
		Name:        "牛奶",
		ExpiryDate:  &expiry,
		PurchasedAt: &expiry,
	}, now)
	if err != nil {
		t.Fatalf("same-day expiry should be allowed: %v", err)
	}
}

func TestMoveTo(t *testing.T) {
	it := newValidItem(t)
	now := mustDate(t, "2026-02-01")

	if err := it.MoveTo(" 储藏室 ", now); err != nil {
		t.Fatalf("move: %v", err)
	}
	if it.Location != "储藏室" {
		t.Fatalf("location = %q, want 储藏室", it.Location)
	}
	if !it.UpdatedAt.Equal(now) {
		t.Fatalf("updated_at = %v, want %v", it.UpdatedAt, now)
	}

	if err := it.MoveTo("  ", now); !errors.Is(err, domainitem.ErrLocationRequired) {
		t.Fatalf("error = %v, want ErrLocationRequired", err)
	}
	if it.Location != "储藏室" {
		t.Fatalf("location changed after failed move: %q", it.Location)
	}
}

func TestAdjustQuantity(t *testing.T) {
	it := newValidItem(t)
	now := mustDate(t, "2026-02-01")

	if err := it.AdjustQuantity(-1, "", now); err != nil {
		t.Fatalf("adjust: %v", err)
	}
	if it.Quantity.Amount != 1 || it.Quantity.Unit != "包" {
		t.Fatalf("quantity = %+v, want 1 包", it.Quantity)
	}

	if err := it.AdjustQuantity(-5, "", now); !errors.Is(err, domainitem.ErrQuantityNegative) {
		t.Fatalf("error = %v, want ErrQuantityNegative", err)
	}
	if it.Quantity.Amount != 1 {
		t.Fatalf("quantity changed after failed adjustment: %v", it.Quantity.Amount)
	}

	if err := it.AdjustQuantity(1, "瓶", now); !errors.Is(err, domainitem.ErrUnitMismatch) {
		t.Fatalf("error = %v, want ErrUnitMismatch", err)
	}
}

func TestIsExpiringBefore(t *testing.T) {
	it := newValidItem(t)

	if it.IsExpiringBefore(mustDate(t, "2026-12-31")) {
		t.Fatal("item without expiry date must not expire")
	}

	expiry := mustDate(t, "2026-06-30")
	it.ExpiryDate = &expiry

	if !it.IsExpiringBefore(mustDate(t, "2026-06-30")) {
		t.Fatal("item expiring on the deadline must be included")
	}
	if it.IsExpiringBefore(mustDate(t, "2026-06-29")) {
		t.Fatal("item expiring after the deadline must be excluded")
	}
}
