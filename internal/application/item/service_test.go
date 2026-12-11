package item

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	domainitem "family-resource-management/internal/domain/item"
)

type fakeItemRepository struct {
	created        *domainitem.Item
	createErr      error
	createCalls    int
	searchFilter   domainitem.SearchFilter
	searchItems    []*domainitem.Item
	searchTotal    int64
	expiringFilter domainitem.ExpiringFilter
	expiringItems  []*domainitem.Item
	expiringTotal  int64
}

func (r *fakeItemRepository) Create(_ context.Context, it *domainitem.Item) error {
	r.createCalls++
	if r.createErr != nil {
		return r.createErr
	}
	r.created = it
	return nil
}

func (r *fakeItemRepository) GetByID(_ context.Context, _ string) (*domainitem.Item, error) {
	return nil, domainitem.ErrNotFound
}

func (r *fakeItemRepository) Search(_ context.Context, filter domainitem.SearchFilter) ([]*domainitem.Item, int64, error) {
	r.searchFilter = filter
	return r.searchItems, r.searchTotal, nil
}

func (r *fakeItemRepository) ListExpiring(_ context.Context, filter domainitem.ExpiringFilter) ([]*domainitem.Item, int64, error) {
	r.expiringFilter = filter
	return r.expiringItems, r.expiringTotal, nil
}

func (r *fakeItemRepository) Update(_ context.Context, _ *domainitem.Item) error {
	return nil
}

func newFixedService(repo domainitem.Repository, now time.Time) *service {
	return &service{
		repo:  repo,
		now:   func() time.Time { return now },
		newID: func() string { return "fixed-id" },
	}
}

func TestServiceSearch(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	repo := &fakeItemRepository{
		searchItems: []*domainitem.Item{{
			ID:        "item-1",
			FamilyID:  "family-1",
			Name:      "电池",
			Location:  "储藏室",
			Quantity:  domainitem.Quantity{Amount: 2, Unit: "节"},
			CreatedAt: now,
			UpdatedAt: now,
		}},
		searchTotal: 1,
	}
	service := newFixedService(repo, now)

	result, err := service.Search(context.Background(), SearchQuery{
		FamilyID: "family-1",
		Keyword:  "电池",
		Category: "日用品",
		Location: "储藏室",
		Page:     2,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	if result.Total != 1 || result.Page != 2 || result.PageSize != 10 || len(result.Items) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if repo.searchFilter.FamilyID != "family-1" || repo.searchFilter.Limit != 10 || repo.searchFilter.Offset != 10 {
		t.Fatalf("filter = %+v", repo.searchFilter)
	}
	if result.Items[0].Name != "电池" || result.Items[0].Location != "储藏室" {
		t.Fatalf("view = %+v", result.Items[0])
	}
}

func TestServiceListExpiring(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	expiry := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	repo := &fakeItemRepository{
		expiringItems: []*domainitem.Item{{
			ID:         "item-1",
			FamilyID:   "family-1",
			Name:       "牛奶",
			Quantity:   domainitem.Quantity{Amount: 1, Unit: "盒"},
			ExpiryDate: &expiry,
			CreatedAt:  now,
			UpdatedAt:  now,
		}},
		expiringTotal: 1,
	}
	service := newFixedService(repo, now)

	result, err := service.ListExpiring(context.Background(), ExpiringQuery{
		FamilyID:   "family-1",
		WithinDays: 30,
		Category:   "食品",
		Page:       1,
		PageSize:   20,
	})
	if err != nil {
		t.Fatalf("list expiring: %v", err)
	}

	if result.Total != 1 || len(result.Items) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	wantDeadline := now.AddDate(0, 0, 30)
	if !repo.expiringFilter.Deadline.Equal(wantDeadline) {
		t.Fatalf("deadline = %v, want %v", repo.expiringFilter.Deadline, wantDeadline)
	}
	if repo.expiringFilter.FamilyID != "family-1" || repo.expiringFilter.Category != "食品" {
		t.Fatalf("filter = %+v", repo.expiringFilter)
	}
}

func TestServiceCreate(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	expiry := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	purchased := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)
	repo := &fakeItemRepository{}
	service := newFixedService(repo, now)

	view, err := service.Create(context.Background(), CreateCommand{
		FamilyID:       "family-1",
		Name:           "  咖啡豆  ",
		Category:       "  食品  ",
		Location:       "  厨房  ",
		QuantityAmount: 2,
		QuantityUnit:   " 包 ",
		ExpiryDate:     &expiry,
		PurchasedAt:    &purchased,
		Notes:          "  刚买的  ",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if view.ID != "fixed-id" {
		t.Fatalf("id = %q, want fixed-id", view.ID)
	}
	if view.Name != "咖啡豆" || view.Category != "食品" || view.Location != "厨房" {
		t.Fatalf("unexpected normalized fields: %+v", view)
	}
	if view.Quantity.Amount != 2 || view.Quantity.Unit != "包" {
		t.Fatalf("quantity = %+v, want 2 包", view.Quantity)
	}
	if view.Notes != "刚买的" {
		t.Fatalf("notes = %q, want 刚买的", view.Notes)
	}
	if !view.CreatedAt.Equal(now) || !view.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps = %v / %v, want %v", view.CreatedAt, view.UpdatedAt, now)
	}

	if repo.createCalls != 1 {
		t.Fatalf("create calls = %d, want 1", repo.createCalls)
	}
	if repo.created == nil {
		t.Fatal("repository did not receive an item")
	}
	if repo.created.ID != "fixed-id" || repo.created.Name != "咖啡豆" || repo.created.FamilyID != "family-1" {
		t.Fatalf("persisted item = %+v", repo.created)
	}
	if repo.created.ExpiryDate == nil || !repo.created.ExpiryDate.Equal(expiry) {
		t.Fatalf("expiry date = %v, want %v", repo.created.ExpiryDate, expiry)
	}
}

func TestServiceCreateRejectsExpiryBeforePurchase(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	expiry := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	purchased := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	repo := &fakeItemRepository{}
	service := newFixedService(repo, now)

	view, err := service.Create(context.Background(), CreateCommand{
		FamilyID:    "family-1",
		Name:        "牛奶",
		ExpiryDate:  &expiry,
		PurchasedAt: &purchased,
	})
	if !errors.Is(err, domainitem.ErrExpiryBeforePurchase) {
		t.Fatalf("error = %v, want ErrExpiryBeforePurchase", err)
	}
	if view != nil {
		t.Fatalf("view = %+v, want nil", view)
	}
	if repo.createCalls != 0 {
		t.Fatalf("repository called %d times, want 0", repo.createCalls)
	}
}

func TestServiceCreatePropagatesRepositoryError(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	sentinel := errors.New("database unavailable")
	repo := &fakeItemRepository{createErr: sentinel}
	service := newFixedService(repo, now)

	view, err := service.Create(context.Background(), CreateCommand{FamilyID: "family-1", Name: "咖啡豆"})
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want wrapped sentinel", err)
	}
	if view != nil {
		t.Fatalf("view = %+v, want nil", view)
	}
	if repo.createCalls != 1 {
		t.Fatalf("repository called %d times, want 1", repo.createCalls)
	}
}

func TestServiceCreateGeneratesDistinctIDs(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	repo := &fakeItemRepository{}
	nextID := 0
	service := &service{
		repo: repo,
		now:  func() time.Time { return now },
		newID: func() string {
			nextID++
			return fmt.Sprintf("item-%d", nextID)
		},
	}

	first, err := service.Create(context.Background(), CreateCommand{FamilyID: "family-1", Name: "咖啡豆"})
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	second, err := service.Create(context.Background(), CreateCommand{FamilyID: "family-1", Name: "咖啡豆"})
	if err != nil {
		t.Fatalf("second create: %v", err)
	}

	if first.ID == second.ID {
		t.Fatalf("IDs must differ, both are %q", first.ID)
	}
	if repo.createCalls != 2 {
		t.Fatalf("repository called %d times, want 2", repo.createCalls)
	}
}
