// Package handler contains the Gin handlers. Handlers translate HTTP into
// application commands/queries and map application errors back to HTTP.
package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	itemapp "family-resource-management/internal/application/item"
	domainitem "family-resource-management/internal/domain/item"
	"family-resource-management/internal/interfaces/http/dto"
	"family-resource-management/internal/interfaces/http/httpx"
)

// ItemHandler serves the inventory endpoints.
type ItemHandler struct {
	service itemapp.Service
}

// NewItemHandler creates an ItemHandler.
func NewItemHandler(service itemapp.Service) *ItemHandler {
	return &ItemHandler{service: service}
}

// Search handles GET /api/v1/items (MCP: search_items).
func (h *ItemHandler) Search(c *gin.Context) {
	var request dto.SearchItemsRequest
	if err := c.ShouldBindQuery(&request); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}

	principal, ok := httpx.PrincipalFrom(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "缺少或无效的访问令牌")
		return
	}

	result, err := h.service.Search(c.Request.Context(), request.ToQuery(principal.FamilyID))
	if err != nil {
		writeError(c, err)
		return
	}

	httpx.OK(c, dto.NewListItemsResponse(result))
}

// Get handles GET /api/v1/items/{id} (MCP: get_item).
func (h *ItemHandler) Get(c *gin.Context) {
	result, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	if result == nil {
		writeError(c, errors.New("application returned an empty item"))
		return
	}

	httpx.OK(c, dto.NewItemResponse(*result))
}

// ListExpiring handles GET /api/v1/items/expiring
// (MCP: list_expiring_items).
func (h *ItemHandler) ListExpiring(c *gin.Context) {
	var request dto.ListExpiringRequest
	if err := c.ShouldBindQuery(&request); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}

	principal, ok := httpx.PrincipalFrom(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "缺少或无效的访问令牌")
		return
	}

	result, err := h.service.ListExpiring(c.Request.Context(), request.ToQuery(principal.FamilyID))
	if err != nil {
		writeError(c, err)
		return
	}

	httpx.OK(c, dto.NewListItemsResponse(result))
}

// Create handles POST /api/v1/items (MCP: create_item).
func (h *ItemHandler) Create(c *gin.Context) {
	var request dto.CreateItemRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}

	command, err := request.ToCommand()
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}

	principal, ok := httpx.PrincipalFrom(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "缺少或无效的访问令牌")
		return
	}
	command.FamilyID = principal.FamilyID

	result, err := h.service.Create(c.Request.Context(), command)
	if err != nil {
		writeError(c, err)
		return
	}
	if result == nil {
		writeError(c, errors.New("application returned an empty item"))
		return
	}

	httpx.Created(c, dto.NewItemResponse(*result))
}

// Move handles PATCH /api/v1/items/{id}/location (MCP: move_item).
func (h *ItemHandler) Move(c *gin.Context) {
	var request dto.MoveItemRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}

	result, err := h.service.Move(c.Request.Context(), request.ToCommand(c.Param("id")))
	if err != nil {
		writeError(c, err)
		return
	}
	if result == nil {
		writeError(c, errors.New("application returned an empty item"))
		return
	}

	httpx.OK(c, dto.NewItemResponse(*result))
}

// AdjustQuantity handles POST /api/v1/items/{id}/quantity-adjustments
// (MCP: adjust_quantity).
func (h *ItemHandler) AdjustQuantity(c *gin.Context) {
	var request dto.AdjustQuantityRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}

	result, err := h.service.AdjustQuantity(c.Request.Context(), request.ToCommand(c.Param("id")))
	if err != nil {
		writeError(c, err)
		return
	}
	if result == nil {
		writeError(c, errors.New("application returned an empty item"))
		return
	}

	httpx.OK(c, dto.NewItemResponse(*result))
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, itemapp.ErrNotImplemented):
		httpx.Fail(c, http.StatusNotImplemented, "NOT_IMPLEMENTED",
			"接口已定义，业务逻辑将在后续迭代实现")
	case errors.Is(err, domainitem.ErrNotFound):
		httpx.Fail(c, http.StatusNotFound, "ITEM_NOT_FOUND", "物品不存在")
	case isValidationError(err):
		httpx.Fail(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
	default:
		slog.ErrorContext(c.Request.Context(), "unhandled application error",
			"error", err,
			"request_id", httpx.RequestIDFrom(c),
		)
		httpx.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "服务内部错误")
	}
}

func isValidationError(err error) bool {
	for _, target := range []error{
		domainitem.ErrIDRequired,
		domainitem.ErrNameRequired,
		domainitem.ErrLocationRequired,
		domainitem.ErrQuantityNegative,
		domainitem.ErrUnitRequired,
		domainitem.ErrUnitMismatch,
		domainitem.ErrExpiryBeforePurchase,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
