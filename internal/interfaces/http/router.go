// Package httpapi assembles the Gin router for the public API.
package httpapi

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	itemapp "family-resource-management/internal/application/item"
	"family-resource-management/internal/domain/access"
	"family-resource-management/internal/interfaces/http/handler"
	"family-resource-management/internal/interfaces/http/httpx"
	"family-resource-management/internal/interfaces/http/middleware"
)

// Dependencies are the collaborators required to build the router.
type Dependencies struct {
	ItemService   itemapp.Service
	Authenticator access.Authenticator
	DB            *sql.DB
	Logger        *slog.Logger
}

// NewRouter builds the HTTP router. Every inventory route maps 1:1 to an MCP
// tool (see api/mcp-tools.json and api/openapi.yaml).
func NewRouter(deps Dependencies) *gin.Engine {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	router := gin.New()
	router.HandleMethodNotAllowed = true

	router.Use(httpx.RequestID())
	router.Use(middleware.Recovery(logger))
	router.Use(middleware.AccessLog(logger))

	healthHandler := handler.NewHealthHandler(deps.DB)
	router.GET("/healthz", healthHandler.Live)
	router.GET("/readyz", healthHandler.Ready)

	itemHandler := handler.NewItemHandler(deps.ItemService)

	api := router.Group("/api/v1")
	items := api.Group("/items")
	items.Use(middleware.Auth(deps.Authenticator))
	{
		items.GET("", itemHandler.Search)                                   // search_items
		items.POST("", itemHandler.Create)                                  // create_item
		items.GET("/expiring", itemHandler.ListExpiring)                    // list_expiring_items
		items.GET("/:id", itemHandler.Get)                                  // get_item
		items.PATCH("/:id/location", itemHandler.Move)                      // move_item
		items.POST("/:id/quantity-adjustments", itemHandler.AdjustQuantity) // adjust_quantity
	}

	router.NoRoute(func(c *gin.Context) {
		httpx.Fail(c, http.StatusNotFound, "NOT_FOUND", "接口不存在")
	})
	router.NoMethod(func(c *gin.Context) {
		httpx.Fail(c, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不支持")
	})

	return router
}
