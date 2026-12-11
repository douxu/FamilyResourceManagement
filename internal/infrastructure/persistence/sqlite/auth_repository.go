package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"family-resource-management/internal/domain/access"
)

// AuthRepository implements access.Repository on SQLite.
type AuthRepository struct {
	db *sql.DB
}

var _ access.Repository = (*AuthRepository)(nil)

// NewAuthRepository creates the SQLite authentication repository.
func NewAuthRepository(db *sql.DB) *AuthRepository {
	return &AuthRepository{db: db}
}

func (r *AuthRepository) Authenticate(ctx context.Context, tokenHash string) (*access.Principal, error) {
	const query = `
SELECT t.id, t.user_id, t.family_id
FROM api_tokens t
JOIN users u ON u.id = t.user_id AND u.family_id = t.family_id
JOIN families f ON f.id = t.family_id
WHERE t.token_hash = ? AND t.revoked_at IS NULL`

	var principal access.Principal
	err := r.db.QueryRowContext(ctx, query, tokenHash).Scan(
		&principal.TokenID,
		&principal.UserID,
		&principal.FamilyID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, access.ErrInvalidToken
	}
	if err != nil {
		return nil, fmt.Errorf("authenticate token: %w", err)
	}

	// Best-effort usage metadata; authentication must not fail because of it.
	_, _ = r.db.ExecContext(ctx,
		`UPDATE api_tokens SET last_used_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), principal.TokenID,
	)

	return &principal, nil
}

func (r *AuthRepository) CreateFamily(ctx context.Context, family access.Family) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO families (id, name, created_at) VALUES (?, ?, ?)`,
		family.ID, family.Name, family.CreatedAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert family: %w", err)
	}
	return nil
}

func (r *AuthRepository) CreateUser(ctx context.Context, user access.User) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, family_id, name, created_at) VALUES (?, ?, ?, ?)`,
		user.ID, user.FamilyID, user.Name, user.CreatedAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func (r *AuthRepository) CreateToken(ctx context.Context, token access.Token) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO api_tokens (
    id, family_id, user_id, token_hash, token_prefix, created_at
) VALUES (?, ?, ?, ?, ?, ?)`,
		token.ID,
		token.FamilyID,
		token.UserID,
		token.TokenHash,
		token.TokenPrefix,
		token.CreatedAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert token: %w", err)
	}
	return nil
}

func (r *AuthRepository) RevokeToken(ctx context.Context, tokenID string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		time.Now().UTC().Format(time.RFC3339), tokenID,
	)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke token rows affected: %w", err)
	}
	if affected == 0 {
		return access.ErrTokenNotFound
	}
	return nil
}

func (r *AuthRepository) ClaimLegacyItems(ctx context.Context, familyID string) (int64, error) {
	result, err := r.db.ExecContext(ctx,
		`UPDATE items SET family_id = ? WHERE family_id = 'legacy'`,
		familyID,
	)
	if err != nil {
		return 0, fmt.Errorf("claim legacy items: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("claim legacy items rows affected: %w", err)
	}
	return affected, nil
}
