package item

import (
	"context"
	"time"
)

// SearchFilter describes the criteria supported by search_items.
type SearchFilter struct {
	FamilyID string
	Keyword  string
	Category string
	Location string
	Limit    int
	Offset   int
}

// ExpiringFilter describes the criteria supported by list_expiring_items.
type ExpiringFilter struct {
	FamilyID string
	Deadline time.Time
	Category string
	Limit    int
	Offset   int
}

// Repository is the persistence port for the Item aggregate. It is defined in
// the domain layer and implemented by the infrastructure layer.
type Repository interface {
	Create(ctx context.Context, it *Item) error
	GetByID(ctx context.Context, id string) (*Item, error)
	Search(ctx context.Context, filter SearchFilter) ([]*Item, int64, error)
	ListExpiring(ctx context.Context, filter ExpiringFilter) ([]*Item, int64, error)
	Update(ctx context.Context, it *Item) error
}
