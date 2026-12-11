package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"family-resource-management/internal/domain/access"
	"family-resource-management/internal/interfaces/http/httpx"
	"family-resource-management/internal/interfaces/http/middleware"
	"family-resource-management/pkg/apitoken"
)

type fakeAuthenticator struct {
	expectedHash string
	principal    *access.Principal
	err          error
}

func (f *fakeAuthenticator) Authenticate(_ context.Context, tokenHash string) (*access.Principal, error) {
	if f.err != nil {
		return nil, f.err
	}
	if tokenHash != f.expectedHash {
		return nil, access.ErrInvalidToken
	}
	return f.principal, nil
}

func newAuthRouter(authenticator access.Authenticator) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/protected", middleware.Auth(authenticator), func(c *gin.Context) {
		principal, ok := httpx.PrincipalFrom(c)
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"family_id": principal.FamilyID})
	})
	return router
}

func TestAuthRejectsMissingAndInvalidTokens(t *testing.T) {
	router := newAuthRouter(&fakeAuthenticator{expectedHash: "expected"})

	for _, header := range []string{"", "Bearer wrong", "Basic abc"} {
		request := httptest.NewRequest(http.MethodGet, "/protected", nil)
		if header != "" {
			request.Header.Set("Authorization", header)
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("header %q: status = %d, want 401; body = %s", header, recorder.Code, recorder.Body.String())
		}
	}
}

func TestAuthSetsPrincipal(t *testing.T) {
	token := "frm_valid"
	router := newAuthRouter(&fakeAuthenticator{
		expectedHash: apitoken.Hash(token),
		principal:    &access.Principal{TokenID: "token-1", UserID: "user-1", FamilyID: "family-1"},
	})

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", recorder.Code, recorder.Body.String())
	}
	if body := recorder.Body.String(); body != `{"family_id":"family-1"}` {
		t.Fatalf("body = %s", body)
	}
}
