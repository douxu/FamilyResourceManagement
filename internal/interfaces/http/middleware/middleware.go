// Package middleware contains the cross-cutting HTTP concerns.
package middleware

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"family-resource-management/internal/interfaces/http/httpx"
)

// AccessLog emits one structured log line per request.
func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		logger.InfoContext(c.Request.Context(), "http request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", httpx.RequestIDFrom(c),
			"client_ip", c.ClientIP(),
		)
	}
}

// Recovery converts panics into a 500 response and logs the stack trace.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, recovered any) {
		logger.ErrorContext(c.Request.Context(), "panic recovered",
			"error", fmt.Sprint(recovered),
			"path", c.Request.URL.Path,
			"request_id", httpx.RequestIDFrom(c),
		)
		httpx.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务内部错误")
		c.Abort()
	})
}
