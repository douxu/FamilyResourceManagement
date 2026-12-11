// Package item implements the application layer for inventory use cases.
//
// Create, Search and ListExpiring are implemented. Get, Move and
// AdjustQuantity remain pending for a later iteration.
package item

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainitem "family-resource-management/internal/domain/item"
	"family-resource-management/pkg/idgen"
)

// ErrNotImplemented is returned by use cases that are still pending.
var ErrNotImplemented = errors.New("use case is not implemented yet")

// Service is the inbound port of the inventory application layer.
type Service interface {
	Search(ctx context.Context, query SearchQuery) (*ListResult, error)
	Get(ctx context.Context, id string) (*ItemView, error)
	ListExpiring(ctx context.Context, query ExpiringQuery) (*ListResult, error)
	Create(ctx context.Context, command CreateCommand) (*ItemView, error)
	Move(ctx context.Context, command MoveCommand) (*ItemView, error)
	AdjustQuantity(ctx context.Context, command AdjustQuantityCommand) (*ItemView, error)
}

type service struct {
	repo  domainitem.Repository
	now   func() time.Time
	newID func() string
}

// NewService wires the application service with its outbound port.
func NewService(repo domainitem.Repository) Service {
	return &service{
		repo:  repo,
		now:   time.Now,
		newID: idgen.New,
	}
}

func notImplemented(useCase string) error {
	return fmt.Errorf("%w: %s", ErrNotImplemented, useCase)
}

func (s *service) Search(ctx context.Context, query SearchQuery) (*ListResult, error) {
	if query.FamilyID == "" {
		return nil, domainitem.ErrFamilyIDRequired
	}

	page, pageSize := normalizePage(query.Page, query.PageSize)
	items, total, err := s.repo.Search(ctx, domainitem.SearchFilter{
		FamilyID: query.FamilyID,
		Keyword:  query.Keyword,
		Category: query.Category,
		Location: query.Location,
		Limit:    pageSize,
		Offset:   (page - 1) * pageSize,
	})
	if err != nil {
		return nil, err
	}

	return newListResult(items, total, page, pageSize), nil
}

func (s *service) Get(_ context.Context, _ string) (*ItemView, error) {
	return nil, notImplemented("get_item")
}

func (s *service) ListExpiring(ctx context.Context, query ExpiringQuery) (*ListResult, error) {
	if query.FamilyID == "" {
		return nil, domainitem.ErrFamilyIDRequired
	}

	withinDays := query.WithinDays
	if withinDays <= 0 {
		withinDays = 30
	}
	page, pageSize := normalizePage(query.Page, query.PageSize)
	items, total, err := s.repo.ListExpiring(ctx, domainitem.ExpiringFilter{
		FamilyID: query.FamilyID,
		Deadline: s.now().UTC().AddDate(0, 0, withinDays),
		Category: query.Category,
		Limit:    pageSize,
		Offset:   (page - 1) * pageSize,
	})
	if err != nil {
		return nil, err
	}

	return newListResult(items, total, page, pageSize), nil
}

func (s *service) Create(ctx context.Context, command CreateCommand) (*ItemView, error) {
	quantity, err := domainitem.NewQuantity(command.QuantityAmount, command.QuantityUnit)
	if err != nil {
		return nil, err
	}

	now := s.now()
	it, err := domainitem.New(domainitem.NewParams{
		ID:          s.newID(),
		FamilyID:    command.FamilyID,
		Name:        command.Name,
		Category:    command.Category,
		Location:    command.Location,
		Quantity:    quantity,
		ExpiryDate:  command.ExpiryDate,
		PurchasedAt: command.PurchasedAt,
		Notes:       command.Notes,
	}, now)
	if err != nil {
		return nil, err
	}

	if err := s.repo.Create(ctx, it); err != nil {
		return nil, fmt.Errorf("create item: %w", err)
	}

	view := NewItemView(it)
	return &view, nil
}

func newListResult(items []*domainitem.Item, total int64, page, pageSize int) *ListResult {
	views := make([]ItemView, 0, len(items))
	for _, it := range items {
		views = append(views, NewItemView(it))
	}
	return &ListResult{Items: views, Total: total, Page: page, PageSize: pageSize}
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func (s *service) Move(_ context.Context, _ MoveCommand) (*ItemView, error) {
	return nil, notImplemented("move_item")
}

func (s *service) AdjustQuantity(_ context.Context, _ AdjustQuantityCommand) (*ItemView, error) {
	return nil, notImplemented("adjust_quantity")
}
