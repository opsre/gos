package httpapi

import (
	"errors"
	"github.com/gin-gonic/gin"
	ac "gos/internal/application/capability"
	c "gos/internal/domain/capability"
)

type CapabilityHandler struct {
	directory   *ac.Directory
	permissions ac.ViewPermissions
}

func NewCapabilityHandler(dir *ac.Directory, permissions ac.ViewPermissions) *CapabilityHandler {
	return &CapabilityHandler{dir, permissions}
}
func (h *CapabilityHandler) RegisterRoutes(router gin.IRouter) {
	router.GET("/api/v2/capabilities", h.List)
}

// List godoc
// @Summary 能力契约与已授权的应用环境绑定（只读）
// @Description 需 capability.view；绑定另需该应用环境 release.view。声明不代表实例在线。
// @Tags CapabilitiesV2
// @Produce json
// @Success 200 {array} ac.Entry
// @Failure 401,403,500 {object} map[string]string
// @Router /api/v2/capabilities [get]
func (h *CapabilityHandler) List(ctx *gin.Context) {
	actor, ok := getCurrentUser(ctx)
	if !ok {
		ctx.JSON(401, gin.H{"error": "unauthorized"})
		return
	}
	items, err := h.directory.List(ctx.Request.Context(), actor, h.permissions)
	switch {
	case errors.Is(err, c.ErrDenied):
		ctx.JSON(403, gin.H{"error": "forbidden"})
	case err != nil:
		ctx.JSON(500, gin.H{"error": "internal server error"})
	default:
		ctx.Header("Cache-Control", "private, no-store")
		ctx.JSON(200, items)
	}
}
