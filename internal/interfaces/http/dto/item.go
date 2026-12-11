package dto

import (
	"fmt"
	"time"

	itemapp "family-resource-management/internal/application/item"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
)

// SearchItemsRequest is the query string accepted by GET /api/v1/items.
type SearchItemsRequest struct {
	Name     string `form:"name"`
	Category string `form:"category"`
	Location string `form:"location"`
	Page     int    `form:"page" binding:"omitempty,gte=1"`
	PageSize int    `form:"page_size" binding:"omitempty,gte=1,lte=100"`
}

// ToQuery converts the HTTP request into an application query.
func (r SearchItemsRequest) ToQuery(familyID string) itemapp.SearchQuery {
	page, pageSize := normalizePage(r.Page, r.PageSize)
	return itemapp.SearchQuery{
		FamilyID: familyID,
		Keyword:  r.Name,
		Category: r.Category,
		Location: r.Location,
		Page:     page,
		PageSize: pageSize,
	}
}

// ListExpiringRequest is the query string accepted by
// GET /api/v1/items/expiring.
type ListExpiringRequest struct {
	WithinDays int    `form:"within_days" binding:"omitempty,gte=1,lte=3650"`
	Category   string `form:"category"`
	Page       int    `form:"page" binding:"omitempty,gte=1"`
	PageSize   int    `form:"page_size" binding:"omitempty,gte=1,lte=100"`
}

// ToQuery converts the HTTP request into an application query.
func (r ListExpiringRequest) ToQuery(familyID string) itemapp.ExpiringQuery {
	withinDays := r.WithinDays
	if withinDays <= 0 {
		withinDays = 30
	}
	page, pageSize := normalizePage(r.Page, r.PageSize)
	return itemapp.ExpiringQuery{
		FamilyID:   familyID,
		WithinDays: withinDays,
		Category:   r.Category,
		Page:       page,
		PageSize:   pageSize,
	}
}

// QuantityInput is the quantity object accepted when creating an item.
type QuantityInput struct {
	Amount float64 `json:"amount" binding:"gte=0"`
	Unit   string  `json:"unit" binding:"max=32"`
}

// CreateItemRequest is the JSON body accepted by POST /api/v1/items.
type CreateItemRequest struct {
	Name        string        `json:"name" binding:"required,max=128"`
	Category    string        `json:"category" binding:"max=64"`
	Location    string        `json:"location" binding:"max=128"`
	Quantity    QuantityInput `json:"quantity"`
	ExpiryDate  *string       `json:"expiry_date" binding:"omitempty,datetime=2006-01-02"`
	PurchasedAt *string       `json:"purchased_at" binding:"omitempty,datetime=2006-01-02"`
	Notes       string        `json:"notes" binding:"max=2000"`
}

// ToCommand converts the HTTP request into an application command.
func (r CreateItemRequest) ToCommand() (itemapp.CreateCommand, error) {
	expiryDate, err := parseDate(r.ExpiryDate)
	if err != nil {
		return itemapp.CreateCommand{}, fmt.Errorf("expiry_date: %w", err)
	}

	purchasedAt, err := parseDate(r.PurchasedAt)
	if err != nil {
		return itemapp.CreateCommand{}, fmt.Errorf("purchased_at: %w", err)
	}

	return itemapp.CreateCommand{
		Name:           r.Name,
		Category:       r.Category,
		Location:       r.Location,
		QuantityAmount: r.Quantity.Amount,
		QuantityUnit:   r.Quantity.Unit,
		ExpiryDate:     expiryDate,
		PurchasedAt:    purchasedAt,
		Notes:          r.Notes,
	}, nil
}

// MoveItemRequest is the JSON body accepted by
// PATCH /api/v1/items/{id}/location.
type MoveItemRequest struct {
	Location string `json:"location" binding:"required,max=128"`
}

// ToCommand converts the HTTP request into an application command.
func (r MoveItemRequest) ToCommand(id string) itemapp.MoveCommand {
	return itemapp.MoveCommand{ID: id, Location: r.Location}
}

// AdjustQuantityRequest is the JSON body accepted by
// POST /api/v1/items/{id}/quantity-adjustments.
type AdjustQuantityRequest struct {
	Delta  float64 `json:"delta" binding:"required"`
	Unit   string  `json:"unit" binding:"max=32"`
	Reason string  `json:"reason" binding:"max=256"`
}

// ToCommand converts the HTTP request into an application command.
func (r AdjustQuantityRequest) ToCommand(id string) itemapp.AdjustQuantityCommand {
	return itemapp.AdjustQuantityCommand{
		ID:     id,
		Delta:  r.Delta,
		Unit:   r.Unit,
		Reason: r.Reason,
	}
}

func normalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = defaultPage
	}
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func parseDate(value *string) (*time.Time, error) {
	if value == nil || *value == "" {
		return nil, nil
	}

	parsed, err := time.Parse("2006-01-02", *value)
	if err != nil {
		return nil, fmt.Errorf("expected YYYY-MM-DD, got %q", *value)
	}
	return &parsed, nil
}

// QuantityResponse is the HTTP representation of a quantity.
type QuantityResponse struct {
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit"`
}

// ItemResponse is the HTTP representation of an item.
type ItemResponse struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Category    string           `json:"category"`
	Location    string           `json:"location"`
	Quantity    QuantityResponse `json:"quantity"`
	ExpiryDate  *string          `json:"expiry_date"`
	PurchasedAt *string          `json:"purchased_at"`
	Notes       string           `json:"notes"`
	CreatedAt   string           `json:"created_at"`
	UpdatedAt   string           `json:"updated_at"`
}

// ListItemsResponse is the HTTP representation of a page of items.
type ListItemsResponse struct {
	Items    []ItemResponse `json:"items"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
	Total    int64          `json:"total"`
}

// NewItemResponse maps the application read model to HTTP.
func NewItemResponse(view itemapp.ItemView) ItemResponse {
	return ItemResponse{
		ID:       view.ID,
		Name:     view.Name,
		Category: view.Category,
		Location: view.Location,
		Quantity: QuantityResponse{
			Amount: view.Quantity.Amount,
			Unit:   view.Quantity.Unit,
		},
		ExpiryDate:  formatDate(view.ExpiryDate),
		PurchasedAt: formatDate(view.PurchasedAt),
		Notes:       view.Notes,
		CreatedAt:   formatTimestamp(view.CreatedAt),
		UpdatedAt:   formatTimestamp(view.UpdatedAt),
	}
}

// NewListItemsResponse maps a page of application read models to HTTP.
func NewListItemsResponse(result *itemapp.ListResult) ListItemsResponse {
	if result == nil {
		return ListItemsResponse{Items: []ItemResponse{}}
	}

	items := make([]ItemResponse, 0, len(result.Items))
	for _, view := range result.Items {
		items = append(items, NewItemResponse(view))
	}

	return ListItemsResponse{
		Items:    items,
		Page:     result.Page,
		PageSize: result.PageSize,
		Total:    result.Total,
	}
}

func formatDate(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.Format("2006-01-02")
	return &formatted
}

func formatTimestamp(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
