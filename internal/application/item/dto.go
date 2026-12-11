package item

import (
	"time"

	domainitem "family-resource-management/internal/domain/item"
)

// SearchQuery is the application-level input for search_items.
type SearchQuery struct {
	FamilyID string
	Keyword  string
	Category string
	Location string
	Page     int
	PageSize int
}

// ExpiringQuery is the application-level input for list_expiring_items.
type ExpiringQuery struct {
	FamilyID   string
	WithinDays int
	Category   string
	Page       int
	PageSize   int
}

// CreateCommand is the application-level input for create_item.
type CreateCommand struct {
	FamilyID       string
	Name           string
	Category       string
	Location       string
	QuantityAmount float64
	QuantityUnit   string
	ExpiryDate     *time.Time
	PurchasedAt    *time.Time
	Notes          string
}

// MoveCommand is the application-level input for move_item.
type MoveCommand struct {
	ID       string
	Location string
}

// AdjustQuantityCommand is the application-level input for adjust_quantity.
type AdjustQuantityCommand struct {
	ID     string
	Delta  float64
	Unit   string
	Reason string
}

// QuantityView is the read model for a quantity.
type QuantityView struct {
	Amount float64
	Unit   string
}

// ItemView is the read model returned by the application layer.
type ItemView struct {
	ID          string
	Name        string
	Category    string
	Location    string
	Quantity    QuantityView
	ExpiryDate  *time.Time
	PurchasedAt *time.Time
	Notes       string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ListResult is a page of items plus pagination metadata.
type ListResult struct {
	Items    []ItemView
	Total    int64
	Page     int
	PageSize int
}

// NewItemView maps the aggregate to the application read model.
func NewItemView(it *domainitem.Item) ItemView {
	if it == nil {
		return ItemView{}
	}

	return ItemView{
		ID:       it.ID,
		Name:     it.Name,
		Category: it.Category,
		Location: it.Location,
		Quantity: QuantityView{
			Amount: it.Quantity.Amount,
			Unit:   it.Quantity.Unit,
		},
		ExpiryDate:  it.ExpiryDate,
		PurchasedAt: it.PurchasedAt,
		Notes:       it.Notes,
		CreatedAt:   it.CreatedAt,
		UpdatedAt:   it.UpdatedAt,
	}
}
