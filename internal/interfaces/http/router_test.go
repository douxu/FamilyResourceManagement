package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	itemapp "family-resource-management/internal/application/item"
	"family-resource-management/internal/domain/access"
	domainitem "family-resource-management/internal/domain/item"
	httpapi "family-resource-management/internal/interfaces/http"
	"family-resource-management/internal/interfaces/http/dto"
	"family-resource-management/pkg/apitoken"
)

const testToken = "frm_test-token"

type fakeAuthenticator struct{}

func (fakeAuthenticator) Authenticate(_ context.Context, tokenHash string) (*access.Principal, error) {
	if tokenHash != apitoken.Hash(testToken) {
		return nil, access.ErrInvalidToken
	}
	return &access.Principal{TokenID: "token-test", UserID: "user-test", FamilyID: "family-test"}, nil
}

type fakeItemRepository struct {
	created        *domainitem.Item
	createCalls    int
	createErr      error
	searchFilter   domainitem.SearchFilter
	expiringFilter domainitem.ExpiringFilter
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
	return nil, 0, nil
}

func (r *fakeItemRepository) ListExpiring(_ context.Context, filter domainitem.ExpiringFilter) ([]*domainitem.Item, int64, error) {
	r.expiringFilter = filter
	return nil, 0, nil
}

func (r *fakeItemRepository) Update(_ context.Context, _ *domainitem.Item) error {
	return nil
}

func newTestRouter() *gin.Engine {
	return newTestRouterWithRepo(&fakeItemRepository{})
}

func newTestRouterWithRepo(repo domainitem.Repository) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return httpapi.NewRouter(httpapi.Dependencies{
		ItemService:   itemapp.NewService(repo),
		Authenticator: fakeAuthenticator{},
		Logger:        logger,
	})
}

func performJSONRequest(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+testToken)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func performAuthenticatedRequest(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Authorization", "Bearer "+testToken)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestLiveness(t *testing.T) {
	router := newTestRouter()

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestReadinessWithoutDatabase(t *testing.T) {
	router := newTestRouter()

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
}

func TestRemainingItemEndpointsAreNotImplemented(t *testing.T) {
	router := newTestRouter()

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"get_item", http.MethodGet, "/api/v1/items/item-1", ""},
		{"move_item", http.MethodPatch, "/api/v1/items/item-1/location", `{"location":"储藏室"}`},
		{"adjust_quantity", http.MethodPost, "/api/v1/items/item-1/quantity-adjustments", `{"delta":-1,"reason":"用掉一瓶"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder := performAuthenticatedRequest(router, tc.method, tc.path, tc.body)
			if recorder.Code != http.StatusNotImplemented {
				t.Fatalf("status = %d, want %d; body = %s",
					recorder.Code, http.StatusNotImplemented, recorder.Body.String())
			}
		})
	}
}

func TestSearchItems(t *testing.T) {
	repo := &fakeItemRepository{}
	router := newTestRouterWithRepo(repo)

	recorder := performAuthenticatedRequest(router, http.MethodGet,
		"/api/v1/items?name=电池&category=日用品&location=储藏室&page=2&page_size=10", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", recorder.Code, recorder.Body.String())
	}
	if repo.searchFilter.FamilyID != "family-test" {
		t.Fatalf("family = %q, want family-test", repo.searchFilter.FamilyID)
	}
	if repo.searchFilter.Keyword != "电池" || repo.searchFilter.Category != "日用品" || repo.searchFilter.Location != "储藏室" {
		t.Fatalf("filter = %+v", repo.searchFilter)
	}
	if repo.searchFilter.Limit != 10 || repo.searchFilter.Offset != 10 {
		t.Fatalf("pagination = limit:%d offset:%d", repo.searchFilter.Limit, repo.searchFilter.Offset)
	}
}

func TestListExpiringItems(t *testing.T) {
	repo := &fakeItemRepository{}
	router := newTestRouterWithRepo(repo)
	before := time.Now().UTC()

	recorder := performAuthenticatedRequest(router, http.MethodGet,
		"/api/v1/items/expiring?within_days=7&category=食品&page=1&page_size=20", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", recorder.Code, recorder.Body.String())
	}
	if repo.expiringFilter.FamilyID != "family-test" || repo.expiringFilter.Category != "食品" {
		t.Fatalf("filter = %+v", repo.expiringFilter)
	}
	if repo.expiringFilter.Deadline.Before(before.AddDate(0, 0, 6)) || repo.expiringFilter.Deadline.After(before.AddDate(0, 0, 8)) {
		t.Fatalf("deadline = %v, want approximately 7 days", repo.expiringFilter.Deadline)
	}
}

func TestCreateItem(t *testing.T) {
	repo := &fakeItemRepository{}
	router := newTestRouterWithRepo(repo)

	recorder := performJSONRequest(router, http.MethodPost, "/api/v1/items", `{
		"name": "  咖啡豆  ",
		"category": "  食品  ",
		"location": "  厨房  ",
		"quantity": {"amount": 2, "unit": " 包 "},
		"expiry_date": "2027-01-31",
		"purchased_at": "2026-11-07",
		"notes": "  刚买的  "
	}`)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s",
			recorder.Code, http.StatusCreated, recorder.Body.String())
	}

	var response struct {
		Data dto.ItemResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	item := response.Data
	if item.ID == "" {
		t.Fatal("response item id is empty")
	}
	if item.Name != "咖啡豆" || item.Category != "食品" || item.Location != "厨房" {
		t.Fatalf("unexpected normalized fields: %+v", item)
	}
	if item.Quantity.Amount != 2 || item.Quantity.Unit != "包" {
		t.Fatalf("quantity = %+v, want 2 包", item.Quantity)
	}
	if item.Notes != "刚买的" {
		t.Fatalf("notes = %q, want 刚买的", item.Notes)
	}
	if item.ExpiryDate == nil || *item.ExpiryDate != "2027-01-31" {
		t.Fatalf("expiry_date = %v, want 2027-01-31", item.ExpiryDate)
	}
	if item.PurchasedAt == nil || *item.PurchasedAt != "2026-11-07" {
		t.Fatalf("purchased_at = %v, want 2026-11-07", item.PurchasedAt)
	}
	if item.CreatedAt == "" || item.UpdatedAt == "" {
		t.Fatalf("timestamps are empty: created_at=%q updated_at=%q", item.CreatedAt, item.UpdatedAt)
	}

	if repo.createCalls != 1 {
		t.Fatalf("repository create calls = %d, want 1", repo.createCalls)
	}
	if repo.created == nil || repo.created.ID != item.ID {
		t.Fatalf("persisted item = %+v, response id = %q", repo.created, item.ID)
	}
	if repo.created.FamilyID != "family-test" {
		t.Fatalf("persisted family = %q, want family-test", repo.created.FamilyID)
	}
}

func TestCreateItemWithNameOnly(t *testing.T) {
	repo := &fakeItemRepository{}
	router := newTestRouterWithRepo(repo)

	recorder := performJSONRequest(router, http.MethodPost, "/api/v1/items", `{"name":"备用电池"}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s",
			recorder.Code, http.StatusCreated, recorder.Body.String())
	}

	var response struct {
		Data dto.ItemResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	item := response.Data
	if item.ID == "" || item.Name != "备用电池" {
		t.Fatalf("unexpected item: %+v", item)
	}
	if item.Quantity.Amount != 0 || item.Quantity.Unit != "" {
		t.Fatalf("quantity = %+v, want 0 empty", item.Quantity)
	}
	if item.Category != "" || item.Location != "" || item.Notes != "" {
		t.Fatalf("unexpected empty fields: %+v", item)
	}
	if item.ExpiryDate != nil || item.PurchasedAt != nil {
		t.Fatalf("dates should be null: %+v", item)
	}
	if repo.created == nil || repo.created.FamilyID != "family-test" {
		t.Fatalf("persisted family = %+v, want family-test", repo.created)
	}
}

func TestCreateItemRejectsInvalidInput(t *testing.T) {
	repo := &fakeItemRepository{}
	router := newTestRouterWithRepo(repo)

	tests := []struct {
		name string
		body string
	}{
		{"blank name", `{"name":"   "}`},
		{"name too long", `{"name":"` + strings.Repeat("a", 129) + `"}`},
		{"negative quantity", `{"name":"电池","quantity":{"amount":-1,"unit":"节"}}`},
		{"positive quantity without unit", `{"name":"电池","quantity":{"amount":2}}`},
		{"invalid date format", `{"name":"牛奶","expiry_date":"2026/01/01"}`},
		{"expiry before purchase", `{"name":"牛奶","expiry_date":"2026-01-01","purchased_at":"2026-02-01"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder := performJSONRequest(router, http.MethodPost, "/api/v1/items", tc.body)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s",
					recorder.Code, http.StatusBadRequest, recorder.Body.String())
			}

			var response struct {
				Error *struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if response.Error == nil || response.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("error body = %+v, want INVALID_ARGUMENT", response.Error)
			}
		})
	}

	if repo.createCalls != 0 {
		t.Fatalf("repository create calls = %d, want 0", repo.createCalls)
	}
}

func TestCreateItemReturnsInternalErrorOnRepositoryFailure(t *testing.T) {
	repo := &fakeItemRepository{createErr: errors.New("database unavailable")}
	router := newTestRouterWithRepo(repo)

	recorder := performJSONRequest(router, http.MethodPost, "/api/v1/items", `{"name":"咖啡豆"}`)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body = %s",
			recorder.Code, http.StatusInternalServerError, recorder.Body.String())
	}

	var response struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error == nil || response.Error.Code != "INTERNAL_ERROR" {
		t.Fatalf("error body = %+v, want INTERNAL_ERROR", response.Error)
	}
}

func TestItemEndpointsRequireAuth(t *testing.T) {
	router := newTestRouter()

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/items", nil))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body = %s",
			recorder.Code, http.StatusUnauthorized, recorder.Body.String())
	}
}

func TestUnknownRoute(t *testing.T) {
	router := newTestRouter()

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/unknown", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}
