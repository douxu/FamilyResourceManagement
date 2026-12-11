package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"family-resource-management/internal/domain/access"
	"family-resource-management/internal/interfaces/http/httpx"
	"family-resource-management/pkg/apitoken"
)

const bearerPrefix = "Bearer "

// Auth authenticates an API token and stores the principal on the context.
func Auth(authenticator access.Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if len(header) <= len(bearerPrefix) || !strings.EqualFold(header[:len(bearerPrefix)], bearerPrefix) {
			unauthorized(c)
			return
		}

		plain := strings.TrimSpace(header[len(bearerPrefix):])
		if plain == "" {
			unauthorized(c)
			return
		}

		principal, err := authenticator.Authenticate(c.Request.Context(), apitoken.Hash(plain))
		if err != nil {
			unauthorized(c)
			return
		}

		httpx.SetPrincipal(c, principal)
		c.Next()
	}
}

func unauthorized(c *gin.Context) {
	httpx.Fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "缺少或无效的访问令牌")
	c.Abort()
}
