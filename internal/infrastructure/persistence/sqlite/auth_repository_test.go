package sqlite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"family-resource-management/internal/domain/access"
	domainitem "family-resource-management/internal/domain/item"
	"family-resource-management/internal/infrastructure/persistence/sqlite"
	"family-resource-management/pkg/apitoken"
)

func createTestToken(t *testing.T, repo *sqlite.AuthRepository) (access.Family, access.User, access.Token, string) {
	t.Helper()
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	plain, hash, prefix, err := apitoken.Generate()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	family := access.Family{ID: "family-a", Name: "家庭 A", CreatedAt: now}
	user := access.User{ID: "user-a", FamilyID: family.ID, Name: "用户 A", CreatedAt: now}
	token := access.Token{
		ID:          "token-a",
		FamilyID:    family.ID,
		UserID:      user.ID,
		TokenHash:   hash,
		TokenPrefix: prefix,
		CreatedAt:   now,
	}

	if err := repo.CreateFamily(context.Background(), family); err != nil {
		t.Fatalf("create family: %v", err)
	}
	if err := repo.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := repo.CreateToken(context.Background(), token); err != nil {
		t.Fatalf("create token: %v", err)
	}

	return family, user, token, plain
}

func TestAuthRepositoryAuthenticate(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	repo := sqlite.NewAuthRepository(db)
	_, _, token, plain := createTestToken(t, repo)

	var storedHash string
	if err := db.QueryRowContext(ctx,
		`SELECT token_hash FROM api_tokens WHERE id = ?`, token.ID,
	).Scan(&storedHash); err != nil {
		t.Fatalf("query token hash: %v", err)
	}
	if storedHash == plain {
		t.Fatal("plaintext token must not be stored")
	}
	if storedHash != apitoken.Hash(plain) {
		t.Fatal("stored hash does not match token hash")
	}

	principal, err := repo.Authenticate(ctx, apitoken.Hash(plain))
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if principal.FamilyID != "family-a" || principal.UserID != "user-a" {
		t.Fatalf("principal = %+v", principal)
	}
}

func TestAuthRepositoryRejectsInvalidAndRevokedTokens(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	repo := sqlite.NewAuthRepository(db)
	_, _, token, plain := createTestToken(t, repo)

	if _, err := repo.Authenticate(ctx, "missing-hash"); !errors.Is(err, access.ErrInvalidToken) {
		t.Fatalf("invalid token error = %v, want ErrInvalidToken", err)
	}

	if err := repo.RevokeToken(ctx, token.ID); err != nil {
		t.Fatalf("revoke token: %v", err)
	}
	if _, err := repo.Authenticate(ctx, apitoken.Hash(plain)); !errors.Is(err, access.ErrInvalidToken) {
		t.Fatalf("revoked token error = %v, want ErrInvalidToken", err)
	}
	if err := repo.RevokeToken(ctx, token.ID); !errors.Is(err, access.ErrTokenNotFound) {
		t.Fatalf("second revoke error = %v, want ErrTokenNotFound", err)
	}
}

func TestAuthRepositoryClaimLegacyItems(t *testing.T) {
	ctx := context.Background()
	db := openItemTestDB(t)
	itemRepo := sqlite.NewItemRepository(db)
	authRepo := sqlite.NewAuthRepository(db)

	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	it, err := domainitem.New(domainitem.NewParams{
		ID:       "legacy-item",
		FamilyID: "legacy",
		Name:     "旧物品",
	}, now)
	if err != nil {
		t.Fatalf("new item: %v", err)
	}
	if err := itemRepo.Create(ctx, it); err != nil {
		t.Fatalf("create item: %v", err)
	}

	affected, err := authRepo.ClaimLegacyItems(ctx, "family-a")
	if err != nil {
		t.Fatalf("claim legacy: %v", err)
	}
	if affected != 1 {
		t.Fatalf("affected = %d, want 1", affected)
	}

	var familyID string
	if err := db.QueryRowContext(ctx,
		`SELECT family_id FROM items WHERE id = ?`, it.ID,
	).Scan(&familyID); err != nil {
		t.Fatalf("query family: %v", err)
	}
	if familyID != "family-a" {
		t.Fatalf("family_id = %q, want family-a", familyID)
	}
}
