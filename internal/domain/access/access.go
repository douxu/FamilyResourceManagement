// Package access defines the authentication and family-scoping ports.
package access

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidToken  = errors.New("invalid or revoked token")
	ErrTokenNotFound = errors.New("token not found")
)

// Principal is the authenticated caller derived from an API token.
type Principal struct {
	TokenID  string
	UserID   string
	FamilyID string
}

// Family is a household account boundary.
type Family struct {
	ID        string
	Name      string
	CreatedAt time.Time
}

// User belongs to exactly one family.
type User struct {
	ID        string
	FamilyID  string
	Name      string
	CreatedAt time.Time
}

// Token is an API token record. The plaintext token is never stored.
type Token struct {
	ID          string
	FamilyID    string
	UserID      string
	TokenHash   string
	TokenPrefix string
	CreatedAt   time.Time
}

// Authenticator resolves a token hash to an authenticated principal.
type Authenticator interface {
	Authenticate(ctx context.Context, tokenHash string) (*Principal, error)
}

// Repository is the persistence port for authentication and provisioning.
type Repository interface {
	Authenticator
	CreateFamily(ctx context.Context, family Family) error
	CreateUser(ctx context.Context, user User) error
	CreateToken(ctx context.Context, token Token) error
	RevokeToken(ctx context.Context, tokenID string) error
	ClaimLegacyItems(ctx context.Context, familyID string) (int64, error)
}
