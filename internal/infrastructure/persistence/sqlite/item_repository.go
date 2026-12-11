package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	domainitem "family-resource-management/internal/domain/item"
)

// ErrRepositoryNotImplemented is returned by repository methods that are still
// pending.
var ErrRepositoryNotImplemented = errors.New("sqlite item repository is not implemented yet")

// ItemRepository is the SQLite implementation of domainitem.Repository.
// Create, Search and ListExpiring are implemented; GetByID and Update remain
// pending for a later iteration.
type ItemRepository struct {
	db *sql.DB
}

var _ domainitem.Repository = (*ItemRepository)(nil)

// NewItemRepository creates the SQLite item repository.
func NewItemRepository(db *sql.DB) *ItemRepository {
	return &ItemRepository{db: db}
}

func (r *ItemRepository) Create(ctx context.Context, it *domainitem.Item) error {
	if it == nil {
		return errors.New("item is nil")
	}

	const query = `
INSERT INTO items (
    id, family_id, name, category, location,
    quantity_amount, quantity_unit,
    expiry_date, purchased_at, notes,
    created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		it.ID,
		it.FamilyID,
		it.Name,
		it.Category,
		it.Location,
		it.Quantity.Amount,
		it.Quantity.Unit,
		encodeNullableTime(it.ExpiryDate),
		encodeNullableTime(it.PurchasedAt),
		it.Notes,
		it.CreatedAt.UTC().Format(time.RFC3339),
		it.UpdatedAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert item: %w", err)
	}

	return nil
}

func encodeNullableTime(value *time.Time) sql.NullString {
	if value == nil {
		return sql.NullString{}
	}
	return sql.NullString{
		String: value.UTC().Format(time.RFC3339),
		Valid:  true,
	}
}

func (r *ItemRepository) GetByID(_ context.Context, _ string) (*domainitem.Item, error) {
	return nil, ErrRepositoryNotImplemented
}

func (r *ItemRepository) Search(ctx context.Context, filter domainitem.SearchFilter) ([]*domainitem.Item, int64, error) {
	where := []string{"family_id = ?"}
	args := []any{filter.FamilyID}

	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		where = append(where, `name LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLike(keyword)+"%")
	}
	if category := strings.TrimSpace(filter.Category); category != "" {
		where = append(where, "category = ?")
		args = append(args, category)
	}
	if location := strings.TrimSpace(filter.Location); location != "" {
		where = append(where, "location = ?")
		args = append(args, location)
	}

	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM items WHERE `+whereSQL, args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count items: %w", err)
	}

	limit, offset := normalizeLimitOffset(filter.Limit, filter.Offset)
	query := `
SELECT id, family_id, name, category, location,
       quantity_amount, quantity_unit,
       expiry_date, purchased_at, notes,
       created_at, updated_at
FROM items
WHERE ` + whereSQL + `
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?`

	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("search items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]*domainitem.Item, 0)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate items: %w", err)
	}

	return items, total, nil
}

func (r *ItemRepository) ListExpiring(ctx context.Context, filter domainitem.ExpiringFilter) ([]*domainitem.Item, int64, error) {
	where := []string{"family_id = ?", "expiry_date IS NOT NULL", "expiry_date <= ?"}
	args := []any{filter.FamilyID, filter.Deadline.UTC().Format(time.RFC3339)}

	if category := strings.TrimSpace(filter.Category); category != "" {
		where = append(where, "category = ?")
		args = append(args, category)
	}

	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM items WHERE `+whereSQL, args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count expiring items: %w", err)
	}

	limit, offset := normalizeLimitOffset(filter.Limit, filter.Offset)
	query := `
SELECT id, family_id, name, category, location,
       quantity_amount, quantity_unit,
       expiry_date, purchased_at, notes,
       created_at, updated_at
FROM items
WHERE ` + whereSQL + `
ORDER BY expiry_date ASC, id ASC
LIMIT ? OFFSET ?`

	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list expiring items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]*domainitem.Item, 0)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate expiring items: %w", err)
	}

	return items, total, nil
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

func normalizeLimitOffset(limit, offset int) (int, int) {
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanItem(scanner rowScanner) (*domainitem.Item, error) {
	var (
		it                         domainitem.Item
		quantityAmount             float64
		quantityUnit, notes        string
		expiryRaw, purchasedRaw    sql.NullString
		createdAtRaw, updatedAtRaw string
	)
	if err := scanner.Scan(
		&it.ID, &it.FamilyID, &it.Name, &it.Category, &it.Location,
		&quantityAmount, &quantityUnit,
		&expiryRaw, &purchasedRaw, &notes,
		&createdAtRaw, &updatedAtRaw,
	); err != nil {
		return nil, fmt.Errorf("scan item: %w", err)
	}

	expiry, err := decodeNullableTime(expiryRaw)
	if err != nil {
		return nil, fmt.Errorf("decode expiry date: %w", err)
	}
	purchased, err := decodeNullableTime(purchasedRaw)
	if err != nil {
		return nil, fmt.Errorf("decode purchase date: %w", err)
	}
	createdAt, err := time.Parse(time.RFC3339, createdAtRaw)
	if err != nil {
		return nil, fmt.Errorf("decode created_at: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339, updatedAtRaw)
	if err != nil {
		return nil, fmt.Errorf("decode updated_at: %w", err)
	}

	it.Quantity = domainitem.Quantity{Amount: quantityAmount, Unit: quantityUnit}
	it.ExpiryDate = expiry
	it.PurchasedAt = purchased
	it.Notes = notes
	it.CreatedAt = createdAt
	it.UpdatedAt = updatedAt
	return &it, nil
}

func decodeNullableTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func (r *ItemRepository) Update(_ context.Context, _ *domainitem.Item) error {
	return ErrRepositoryNotImplemented
}
