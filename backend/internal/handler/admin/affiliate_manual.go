package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AffiliateHandler) BindInvitation(c *gin.Context)  { h.applyAffiliateOperation(c, "bind") }
func (h *AffiliateHandler) AddManualRebate(c *gin.Context) { h.applyAffiliateOperation(c, "rebate") }

func (h *AffiliateHandler) applyAffiliateOperation(c *gin.Context, kind string) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	role, _ := middleware.GetUserRoleFromContext(c)
	if !ok || subject.UserID <= 0 || role != service.RoleAdmin {
		response.Forbidden(c, "Administrator access required")
		return
	}
	var input service.AffiliateAdminOperation
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	input.Kind, input.ActorID = kind, subject.UserID
	result, err := h.affiliateService.AdminApplyAffiliateOperation(c.Request.Context(), input, c.GetHeader("Idempotency-Key"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if result.Replayed {
		c.Header("X-Idempotency-Replayed", "true")
	}
	response.Success(c, result)
}
