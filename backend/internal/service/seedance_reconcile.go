package service

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http/httptest"
	"time"
)

// Held jobs use the DB dedup transaction. Legacy polls keep their Redis claim.
func (s *OpenAIGatewayService) PrepareHeldSeedance(ctx context.Context, task string, key *APIKey, keys *APIKeyService, a *Account, result *OpenAIForwardResult) (bool, *OpenAIForwardResult, error) {
	h, err := s.seedanceHold(ctx, task, key.UserID, key.ID)
	if err != nil {
		return true, nil, err
	}
	if h == nil {
		return false, nil, nil
	}
	merged, err := s.heldSeedanceResult(ctx, h, key, keys, a, result)
	return true, merged, err
}
func (s *OpenAIGatewayService) heldSeedanceResult(ctx context.Context, h *SeedanceHold, key *APIKey, keys *APIKeyService, a *Account, result *OpenAIForwardResult) (*OpenAIForwardResult, error) {
	p := h.Pending
	if h.State != "pending" || result == nil {
		return nil, nil
	}
	if a.ID != h.AccountID || key.ID != h.KeyID || key.UserID != h.UserID || key.Group == nil || key.Group.ID != p.SeedanceGroup || result.ResponseID != h.Task {
		return nil, errors.New("Seedance hold identity mismatch")
	}
	if len(p.TempFrameIDs) > 0 {
		switch result.SeedanceStatus {
		case "failed", "cancelled", "canceled", "expired", "completed", "succeeded":
			go s.removeSeedanceImages(a, a.GetCredential("base_url"), p.TempFrameIDs)
		}
	}
	switch result.SeedanceStatus {
	case "failed", "cancelled", "canceled", "expired":
		if result.Usage.OutputTokens == 0 {
			s.releaseSeedance(ctx, h, keys)
		}
		return nil, nil
	}
	if result.Usage.OutputTokens <= 0 {
		return nil, nil
	}
	if err := restoreBillingCurrencySnapshot(ctx, p.BillingCurrencies); err != nil {
		return nil, err
	}
	cost, err := p.SeedanceVideosTariff.CostCNY(result.SeedanceVideosUsage)
	if err != nil {
		return nil, err
	}
	merged := *result
	merged.SeedanceHoldID = h.ID
	merged.SeedanceRate = p.SeedanceRate
	merged.SeedanceVideosCostCNY = &cost
	merged.Model = p.Model
	merged.BillingModel = p.BillingModel
	merged.UpstreamModel = p.UpstreamModel
	merged.RequestID = StableGrokVideoBillingRequestID(h.Task)
	merged.Duration = GrokVideoE2EDuration(p.CreatedAt, time.Now())
	return &merged, nil
}

// Lease a small batch of status reads. Never retry creation or expire money by age.
func (s *OpenAIGatewayService) StartSeedanceReconciler(keys *APIKeyService) {
	store, ok := s.usageBillingRepo.(SeedanceHoldStore)
	if !ok || keys == nil || s.seedanceStop != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.seedanceStop = cancel
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for range 32 {
					op, done := context.WithTimeout(ctx, 25*time.Second)
					h, err := store.DueSeedance(op)
					if err != nil || h == nil {
						done()
						if err != nil {
							slog.Warn("Seedance reconciliation query failed", "error", err)
						}
						break
					}
					s.reconcileSeedance(op, h, keys)
					done()
				}
			}
		}
	}()
}
func (s *OpenAIGatewayService) reconcileSeedance(ctx context.Context, h *SeedanceHold, keys *APIKeyService) {
	defer func() {
		if recover() != nil {
			slog.Error("Seedance reconciliation interrupted", "hold", h.ID)
		}
	}()
	if h.Task == "" && h.Pending.Submission != "" {
		s.recoverStudioSubmission(ctx, h, keys)
		return
	}
	if h.Task == "" {
		slog.Error("Seedance creation outcome unknown; verify upstream before releasing", "hold", h.ID, "account", h.AccountID)
		return
	}
	key, err := keys.GetByID(ctx, h.KeyID)
	if err != nil || key.User == nil || key.UserID != h.UserID {
		slog.Warn("Seedance key unavailable", "hold", h.ID)
		return
	}
	a, err := s.accountRepo.GetByID(ctx, h.AccountID)
	if err != nil || a == nil {
		slog.Warn("Seedance account unavailable", "hold", h.ID)
		return
	}
	ctx = WithSeedanceVideosTariff(WithSeedanceBillingCurrency(WithRequestPricingSnapshot(ctx)), h.Pending.SeedanceVideosTariff)
	endpoint := SeedanceVideosEndpointStatus
	if h.Pending.SeedanceArk {
		endpoint = SeedanceEndpointStatus
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(ctx, "GET", "/", nil)
	result, err := s.ForwardSeedance(ctx, c, a, endpoint, h.Task, nil)
	if err != nil {
		slog.Warn("Seedance status unavailable; retaining hold", "hold", h.ID)
		return
	}
	bill, err := s.heldSeedanceResult(ctx, h, key, keys, a, result)
	if err == nil && bill != nil {
		err = s.RecordUsage(ctx, &OpenAIRecordUsageInput{Result: bill, APIKey: key, User: key.User, Account: a, APIKeyService: keys, RequestPayloadHash: HashUsageRequestPayload([]byte(h.Task)), InboundEndpoint: result.UpstreamEndpoint, UpstreamEndpoint: result.UpstreamEndpoint})
	}
	if err != nil {
		slog.Error("Seedance capture needs reconciliation", "hold", h.ID, "error", err)
	}
}
