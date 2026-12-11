// Package httpx contains small HTTP helpers shared by the interface layer.
package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"family-resource-management/pkg/idgen"
)

const (
	// RequestIDHeader is returned to clients so they can correlate logs.
	RequestIDHeader = "X-Request-ID"
	requestIDKey    = "request_id"
)

// RequestID assigns an ID to every request (or reuses an incoming one).
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader(RequestIDHeader)
		if requestID == "" {
			requestID = idgen.New()
		}
		c.Set(requestIDKey, requestID)
		c.Header(RequestIDHeader, requestID)
		c.Next()
	}
}

// RequestIDFrom returns the request ID stored on the context.
func RequestIDFrom(c *gin.Context) string {
	value, ok := c.Get(requestIDKey)
	if !ok {
		return ""
	}
	requestID, _ := value.(string)
	return requestID
}

// ErrorBody is the machine-readable error payload.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Envelope is the uniform response body used by every endpoint.
type Envelope struct {
	Data      any        `json:"data,omitempty"`
	Error     *ErrorBody `json:"error,omitempty"`
	RequestID string     `json:"request_id,omitempty"`
}

// OK writes a 200 response.
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{Data: data, RequestID: RequestIDFrom(c)})
}

// Created writes a 201 response.
func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, Envelope{Data: data, RequestID: RequestIDFrom(c)})
}

// Fail writes an error response using the uniform envelope.
func Fail(c *gin.Context, status int, code, message string) {
	c.JSON(status, Envelope{
		Error:     &ErrorBody{Code: code, Message: message},
		RequestID: RequestIDFrom(c),
	})
}
