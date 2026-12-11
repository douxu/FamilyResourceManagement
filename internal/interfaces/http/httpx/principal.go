package httpx

import (
	"github.com/gin-gonic/gin"

	"family-resource-management/internal/domain/access"
)

const principalKey = "authenticated_principal"

// SetPrincipal stores the authenticated caller on the Gin context.
func SetPrincipal(c *gin.Context, principal *access.Principal) {
	c.Set(principalKey, principal)
}

// PrincipalFrom returns the authenticated caller, if any.
func PrincipalFrom(c *gin.Context) (*access.Principal, bool) {
	value, ok := c.Get(principalKey)
	if !ok {
		return nil, false
	}
	principal, ok := value.(*access.Principal)
	return principal, ok && principal != nil
}
