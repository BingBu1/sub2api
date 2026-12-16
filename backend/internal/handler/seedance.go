package handler

import (
	"context"
	"mime"
	"net/http"
	"strings"
	"time"

	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// SeedanceTasks exposes Ark's native asynchronous video task protocol.
func (h *OpenAIGatewayHandler) SeedanceTasks(c *gin.Context) {
	if c.Request.Method == http.MethodPost && c.GetHeader("Content-Type") != "" {
		mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "application/json" {
			h.errorResponse(c, http.StatusUnsupportedMediaType, "invalid_request_error", "Seedance requires application/json")
			return
		}
	}
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key.Group == nil || (key.Group.Platform != service.PlatformOpenAI && key.Group.Platform != service.PlatformComposite) {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "Seedance requires an OpenAI or composite group")
		return
	}
	endpoint := service.SeedanceEndpointCreate
	setActualUpstreamEndpoint(c, EndpointSeedanceTasks)
	taskID := ""
	if c.Request.Method != http.MethodPost {
		taskID = service.SeedanceTaskKey(c.Param("task_id"))
		endpoint = service.SeedanceEndpointStatus
		if c.Request.Method == http.MethodDelete {
			endpoint = service.SeedanceEndpointDelete
		}
		if strings.HasSuffix(c.Request.URL.Path, "/content") {
			endpoint = service.SeedanceVideosEndpointContent
		}
	}
	local := c.Param("task_id")
	if endpoint == service.SeedanceEndpointCreate && c.GetHeader("X-Studio-Submission") != "" {
		local = service.StudioVideoPrefix + c.GetHeader("X-Studio-Submission")
	}
	if (endpoint == service.SeedanceEndpointStatus || endpoint == service.SeedanceEndpointCreate) && strings.HasPrefix(local, service.StudioVideoPrefix) {
		c.Header("Cache-Control", "private, no-store")
		hold, err := h.gatewayService.StudioVideo(c.Request.Context(), local, key)
		if err != nil {
			h.errorResponse(c, 503, "billing_unavailable", "Video submission lookup unavailable")
			return
		}
		if hold != nil {
			c.JSON(200, gin.H{"id": local, "status": hold.StudioStatus(), "provider_task": strings.TrimPrefix(hold.Task, "seedance:")})
			return
		}
		if endpoint == service.SeedanceEndpointStatus {
			h.errorResponse(c, 404, "not_found_error", "Video submission not found")
			return
		}
	}
	h.handleGrokMedia(c, endpoint, taskID)
}

// SeedanceVideos exposes JSON /v1/videos for explicitly enabled Videos relays.
func (h *OpenAIGatewayHandler) SeedanceVideos(c *gin.Context) {
	endpoint, taskID := service.SeedanceVideosEndpointCreate, ""
	if c.Request.Method != http.MethodPost {
		taskID = service.SeedanceTaskKey(c.Param("request_id"))
		endpoint = service.SeedanceVideosEndpointStatus
		if strings.HasSuffix(c.Request.URL.Path, "/content") {
			endpoint = service.SeedanceVideosEndpointContent
		}
	} else {
		mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "application/json" {
			h.errorResponse(c, http.StatusUnsupportedMediaType, "invalid_request_error", "Seedance Videos requires application/json")
			return
		}
	}
	setActualUpstreamEndpoint(c, "/v1/videos")
	h.handleGrokMedia(c, endpoint, taskID)
}

// Ark reports actual completion tokens. Never infer tokens from duration or use
// Grok's per-second video tariff. Repeated polls share the durable task dedup key.
func prepareSeedanceCompletionBilling(ctx context.Context, h *OpenAIGatewayHandler, key *service.APIKey, subject middleware.AuthSubject, taskID string, result *service.OpenAIForwardResult) *service.OpenAIForwardResult {
	if result == nil || result.Usage.OutputTokens <= 0 {
		return nil
	}
	pending, err := h.gatewayService.LoadGrokVideoPendingBilling(ctx, taskID, subject.UserID, key.ID)
	if err != nil || pending == nil {
		return nil
	}
	var costCNY *float64
	if pending.SeedanceVideosTariff != nil || result.SeedanceVideosUsage != nil {
		cost, costErr := pending.SeedanceVideosTariff.CostCNY(result.SeedanceVideosUsage)
		if costErr != nil {
			return nil
		}
		costCNY = &cost
	}
	claimed, err := h.gatewayService.ClaimGrokVideoBilling(ctx, taskID, subject.UserID, key.ID)
	if err != nil || !claimed {
		return nil
	}
	merged := *result
	merged.SeedanceVideosCostCNY = costCNY
	merged.Model = pending.Model
	merged.BillingModel = firstNonEmptyString(pending.BillingModel, pending.Model)
	merged.UpstreamModel = firstNonEmptyString(pending.UpstreamModel, result.UpstreamModel)
	merged.RequestID = service.StableGrokVideoBillingRequestID(taskID)
	merged.ResponseID = taskID
	merged.Duration = service.GrokVideoE2EDuration(pending.CreatedAt, time.Now())
	return &merged
}
