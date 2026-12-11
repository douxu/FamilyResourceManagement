package handler

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"family-resource-management/internal/interfaces/http/httpx"
)

// HealthHandler exposes liveness and readiness probes.
type HealthHandler struct {
	db *sql.DB
}

// NewHealthHandler creates a HealthHandler.
func NewHealthHandler(db *sql.DB) *HealthHandler {
	return &HealthHandler{db: db}
}

// Live handles GET /healthz.
func (h *HealthHandler) Live(c *gin.Context) {
	httpx.OK(c, gin.H{"status": "ok"})
}

// Ready handles GET /readyz and verifies the database connection.
func (h *HealthHandler) Ready(c *gin.Context) {
	if h.db == nil {
		httpx.Fail(c, http.StatusServiceUnavailable, "NOT_READY", "database is not configured")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		httpx.Fail(c, http.StatusServiceUnavailable, "NOT_READY", "database is unreachable")
		return
	}

	httpx.OK(c, gin.H{"status": "ready"})
}
