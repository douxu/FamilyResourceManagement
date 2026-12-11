package httpapi_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	itemapp "family-resource-management/internal/application/item"
	"family-resource-management/internal/domain/access"
	domainitem "family-resource-management/internal/domain/item"
	"family-resource-management/internal/infrastructure/persistence/sqlite"
	httpapi "family-resource-management/internal/interfaces/http"
	"family-resource-management/internal/interfaces/http/dto"
	"family-resource-management/pkg/apitoken"
)

func seedFamily(t *testing.T, repo *sqlite.AuthRepository, familyID, userID string) string {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	plain, hash, prefix, err := apitoken.Generate()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	if err := repo.CreateFamily(ctx, access.Family{ID: familyID, Name: familyID, CreatedAt: now}); err != nil {
		t.Fatalf("create family: %v", err)
	}
	if err := repo.CreateUser(ctx, access.User{ID: userID, FamilyID: familyID, Name: userID, CreatedAt: now}); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := repo.CreateToken(ctx, access.Token{
		ID:          "token-" + familyID,
		FamilyID:    familyID,
		UserID:      userID,
		TokenHash:   hash,
		TokenPrefix: prefix,
		CreatedAt:   now,
	}); err != nil {
		t.Fatalf("create token: %v", err)
	}
	return plain
}

func newIntegrationRouter(t *testing.T) (*gin.Engine, *sql.DB, *sqlite.ItemRepository, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "family.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	authRepo := sqlite.NewAuthRepository(db)
	itemRepo := sqlite.NewItemRepository(db)
	tokenA := seedFamily(t, authRepo, "family-a", "user-a")
	tokenB := seedFamily(t, authRepo, "family-b", "user-b")

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := httpapi.NewRouter(httpapi.Dependencies{
		ItemService:   itemapp.NewService(itemRepo),
		Authenticator: authRepo,
		DB:            db,
		Logger:        logger,
	})
	return router, db, itemRepo, tokenA, tokenB
}

func newItem(t *testing.T, repo *sqlite.ItemRepository, id, familyID, name, category, location string, expiry *time.Time) {
	t.Helper()
	now := time.Now().UTC()
	it, err := domainitem.New(domainitem.NewParams{
		ID:         id,
		FamilyID:   familyID,
		Name:       name,
		Category:   category,
		Location:   location,
		Quantity:   domainitem.Quantity{Amount: 1, Unit: "件"},
		ExpiryDate: expiry,
	}, now)
	if err != nil {
		t.Fatalf("new item: %v", err)
	}
	if err := repo.Create(context.Background(), it); err != nil {
		t.Fatalf("create item: %v", err)
	}
}

func authenticatedRequest(router *gin.Engine, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestCrossFamilyHTTPIsolation(t *testing.T) {
	router, db, itemRepo, tokenA, tokenB := newIntegrationRouter(t)

	near := time.Now().UTC().AddDate(0, 0, 5)
	newItem(t, itemRepo, "a-battery", "family-a", "备用电池", "日用品", "储藏室", nil)
	newItem(t, itemRepo, "b-battery", "family-b", "备用电池", "日用品", "储藏室", nil)
	newItem(t, itemRepo, "a-milk", "family-a", "牛奶", "食品", "冰箱", &near)
	newItem(t, itemRepo, "b-milk", "family-b", "牛奶", "食品", "冰箱", &near)

	// Family A sees only its own search result.
	recorder := authenticatedRequest(router, http.MethodGet, "/api/v1/items?name=电池", tokenA, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("search status = %d; body = %s", recorder.Code, recorder.Body.String())
	}
	var list struct {
		Data dto.ListItemsResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode search: %v", err)
	}
	if len(list.Data.Items) != 1 || list.Data.Items[0].ID != "a-battery" {
		t.Fatalf("family A search = %+v", list.Data.Items)
	}

	recorder = authenticatedRequest(router, http.MethodGet, "/api/v1/items?name=电池", tokenB, "")
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode family B search: %v", err)
	}
	if len(list.Data.Items) != 1 || list.Data.Items[0].ID != "b-battery" {
		t.Fatalf("family B search = %+v", list.Data.Items)
	}

	// Expiring queries are also family-scoped.
	recorder = authenticatedRequest(router, http.MethodGet, "/api/v1/items/expiring?within_days=7&category=食品", tokenA, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("expiring status = %d; body = %s", recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode expiring: %v", err)
	}
	if len(list.Data.Items) != 1 || list.Data.Items[0].ID != "a-milk" {
		t.Fatalf("family A expiring = %+v", list.Data.Items)
	}

	// A forged family_id in the body is ignored; the item belongs to token A.
	recorder = authenticatedRequest(router, http.MethodPost, "/api/v1/items", tokenA,
		`{"name":"咖啡豆","family_id":"family-b","quantity":{"amount":1,"unit":"包"}}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d; body = %s", recorder.Code, recorder.Body.String())
	}
	var created struct {
		Data dto.ItemResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	var familyID string
	if err := db.QueryRowContext(context.Background(),
		`SELECT family_id FROM items WHERE id = ?`, created.Data.ID,
	).Scan(&familyID); err != nil {
		t.Fatalf("query created item family: %v", err)
	}
	if familyID != "family-a" {
		t.Fatalf("created family_id = %q, want family-a", familyID)
	}

	// Missing token is rejected.
	recorder = authenticatedRequest(router, http.MethodGet, "/api/v1/items", "", "")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", recorder.Code)
	}
}
