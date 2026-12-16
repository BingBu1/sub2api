package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

type SeedanceHold struct {
	ID, Task, State          string
	UserID, KeyID, AccountID int64
	Amount                   float64
	Pending                  GrokVideoPendingBilling
}
type SeedanceHoldStore interface {
	ReserveSeedance(context.Context, *SeedanceHold) error
	BindSeedance(context.Context, string, string) error
	ReleaseSeedance(context.Context, *SeedanceHold) error
	FindSeedance(context.Context, string, int64, int64) (*SeedanceHold, error)
	DueSeedance(context.Context) (*SeedanceHold, error)
}
type seedanceAdmission struct {
	key          *APIKey
	keys         *APIKeyService
	subscription bool
}
type seedanceAdmissionKey struct{}

func WithSeedanceAdmission(ctx context.Context, key *APIKey, keys *APIKeyService, sub bool) context.Context {
	return context.WithValue(ctx, seedanceAdmissionKey{}, seedanceAdmission{key, keys, sub})
}

// Use the largest documented canvas for each resolution (including adaptive),
// allow a fractional final second and use the model's *total* reference limit.
// Client-declared reference lengths are not an upper bound.
func seedanceCeiling(body []byte, ark bool, t *SeedanceVideosTariff) (float64, error) {
	if t == nil {
		return 0, errors.New("missing Seedance rate")
	}
	root := gjson.ParseBytes(body)
	// A relay using a last-key-wins JSON parser must see the same model, time
	// and tier as the gateway. Reject duplicate top-level Ark options.
	seen := make(map[string]bool)
	duplicate := false
	root.ForEach(func(k, v gjson.Result) bool {
		field := strings.ToLower(k.String())
		if seen[field] {
			duplicate = true
			return false
		}
		seen[field] = true
		return true
	})
	if duplicate {
		return 0, errors.New("duplicate video fields")
	}
	spec := root
	duration := root.Get("duration")
	if !ark {
		spec = root.Get("metadata")
		duration = root.Get("seconds")
	}
	seconds := t.maxDurationSeconds()
	if duration.Exists() {
		n := duration.Float()
		if duration.Type != gjson.Number || math.Trunc(n) != n || (n != -1 && (n < 4 || n > float64(seconds))) {
			return 0, errors.New("invalid duration")
		}
		if n != -1 {
			seconds = int(n)
		}
	}
	res := strings.ToLower(strings.TrimSpace(spec.Get("resolution").String()))
	if !spec.Get("resolution").Exists() {
		res = "720p"
	}
	pixels := map[string]int{"480p": 864 * 496, "720p": 1112 * 834, "1080p": 2206 * 946, "4k": 3326 * 2494}[res]
	rates, ok := t.Rates[res]
	if !ok || pixels == 0 {
		return 0, errors.New("unknown resolution")
	}
	for _, field := range []string{"frames", "n", "num_outputs", "size", "video_url", "reference_videos"} {
		if root.Get(field).Exists() || spec.Get(field).Exists() {
			return 0, errors.New("ambiguous Seedance parameters")
		}
	}
	if !ark && (root.Get("duration").Exists() || root.Get("resolution").Exists() || root.Get("content").Exists() || spec.Get("duration").Exists()) {
		return 0, errors.New("ambiguous video fields")
	}
	reference := false
	for _, item := range spec.Get("content").Array() {
		switch item.Get("type").String() {
		case "video_url":
			reference = true
		case "text", "image_url", "audio_url":
		default:
			return 0, errors.New("unknown media type")
		}
	}
	if t.EstimatedUsage != nil && isSeedanceDiscountModel(t.Model) && !reference {
		return t.CostCNY(t.EstimatedUsage)
	}
	// Reserve at least the no-reference price in case a relay ignores a reference.
	units := func(sec int) float64 { return math.Ceil(float64((sec+1)*24*pixels) / 1024) }
	cost := units(seconds) * rates[0]
	if reference {
		cost = math.Max(cost, units(seconds+t.maxDurationSeconds())*rates[1])
	}
	if t.EstimatedUsage != nil {
		estimated, err := t.CostCNY(t.EstimatedUsage)
		if err != nil {
			return 0, err
		}
		cost = math.Max(cost, estimated*1e6)
	}
	return cost / 1e6, nil
}
func (s *OpenAIGatewayService) invalidateSeedance(ctx context.Context, id int64, keys *APIKeyService) {
	if s.billingCacheService != nil {
		_ = s.billingCacheService.InvalidateUserBalance(ctx, id)
	}
	if keys != nil {
		keys.InvalidateAuthCacheByUserID(ctx, id)
	}
}
func (s *OpenAIGatewayService) reserveSeedance(ctx context.Context, c *gin.Context, a *Account, body []byte, ark bool, result *OpenAIForwardResult) (*SeedanceHold, error) {
	admission, ok := ctx.Value(seedanceAdmissionKey{}).(seedanceAdmission)
	if !ok && s.usageBillingRepo == nil && s.cfg == nil {
		return nil, nil
	} // unbilled protocol adapter
	key := admission.key
	if key == nil || key.User == nil || key.Group == nil {
		return nil, errors.New("missing Seedance billing identity")
	}
	if (admission.subscription && key.Group.IsSubscriptionType()) || (s.cfg != nil && s.cfg.RunMode == config.RunModeSimple) {
		return nil, nil
	}
	store, ok := s.usageBillingRepo.(SeedanceHoldStore)
	if !ok || s.regionalMetering != nil {
		return nil, errors.New("Seedance hold store unavailable")
	}
	raw, err := seedanceCeiling(body, ark, result.SeedanceVideosTariff)
	if err != nil {
		c.JSON(400, gin.H{"error": gin.H{"type": "invalid_request_error", "message": "Cannot determine Seedance charge limit; check model, duration and resolution"}})
		return nil, err
	}
	rate := s.ResolveUserGroupRateMultiplier(ctx, key.User.ID, key.Group.ID, key.Group.RateMultiplier) * a.UserGroupRateMultiplier()
	policy, err := s.resolver.billingCurrency(ctx, key.Group)
	if err != nil {
		return nil, err
	}
	cost := s.resolver.convertRawCost(ctx, key.Group, &CostBreakdown{TotalCost: raw / policy.USDToCNY, ActualCost: raw * rate / policy.USDToCNY})
	if cost == nil || cost.ActualCost <= 0 || math.IsNaN(cost.ActualCost) || math.IsInf(cost.ActualCost, 0) {
		return nil, errors.New("invalid Seedance cost ceiling")
	}
	h := &SeedanceHold{ID: uuid.NewString(), UserID: key.User.ID, KeyID: key.ID, AccountID: a.ID, Amount: math.Ceil(cost.ActualCost*1e8) / 1e8}
	h.Pending = GrokVideoPendingBilling{SeedanceHoldID: h.ID, SeedanceRate: rate, SeedanceGroup: key.Group.ID, SeedanceArk: ark, SeedanceVideosTariff: result.SeedanceVideosTariff, Model: result.Model, BillingModel: result.BillingModel, UpstreamModel: result.UpstreamModel, CreatedAt: GrokVideoPendingCreatedAtNow(), BillingCurrencies: exportBillingCurrencySnapshot(ctx)}
	if id := c.GetHeader("X-Studio-Submission"); id != "" && c.Request.Method == "POST" && strings.HasSuffix(c.Request.URL.Path, "/contents/generations/tasks") {
		parsed, parseErr := uuid.Parse(id)
		if parseErr != nil || parsed.String() != id || parsed.Version() != 4 || len(body) > 4<<20 {
			c.JSON(400, gin.H{"error": gin.H{"message": "Invalid submission ID or video request larger than 4 MiB"}})
			return nil, errors.New("invalid studio submission")
		}
		if _, ok := store.(StudioSubmissionStore); !ok {
			return nil, errors.New("missing studio video store")
		}
		h.ID = id
		h.Pending.SeedanceHoldID = id
		h.Pending.Submission = "queued"
	}
	if err = store.ReserveSeedance(ctx, h); err != nil {
		if errors.Is(err, ErrInsufficientBalance) {
			c.JSON(403, gin.H{"error": gin.H{"type": "insufficient_balance", "message": fmt.Sprintf("Insufficient balance; video requires a temporary hold of %.2f", math.Ceil(h.Amount*100)/100)}})
		} else {
			c.JSON(503, gin.H{"error": gin.H{"type": "billing_unavailable", "message": "Cannot reserve video balance"}})
		}
		return nil, err
	}
	s.invalidateSeedance(ctx, h.UserID, admission.keys)
	return h, nil
}
func (s *OpenAIGatewayService) bindSeedance(ctx context.Context, h *SeedanceHold, task string) error {
	if h == nil {
		return nil
	}
	store := s.usageBillingRepo.(SeedanceHoldStore)
	var err error
	for range 3 {
		op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		err = store.BindSeedance(op, h.ID, task)
		cancel()
		if err == nil {
			return nil
		}
	}
	slog.Error("Seedance binding needs recovery", "hold", h.ID, "task", task)
	return err
}
func (s *OpenAIGatewayService) releaseSeedance(ctx context.Context, h *SeedanceHold, keys *APIKeyService) {
	if h == nil {
		return
	}
	op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	if err := s.usageBillingRepo.(SeedanceHoldStore).ReleaseSeedance(op, h); err != nil {
		slog.Warn("Seedance release not applied", "hold", h.ID, "error", err)
		return
	}
	s.invalidateSeedance(op, h.UserID, keys)
}
func (s *OpenAIGatewayService) rejectSeedance(ctx context.Context, h *SeedanceHold, status int) {
	switch status {
	case 400, 401, 403, 404, 413, 415, 422, 429:
		admission, _ := ctx.Value(seedanceAdmissionKey{}).(seedanceAdmission)
		s.releaseSeedance(ctx, h, admission.keys)
	}
}
func (s *OpenAIGatewayService) seedanceHold(ctx context.Context, task string, user, key int64) (*SeedanceHold, error) {
	if store, ok := s.usageBillingRepo.(SeedanceHoldStore); ok && strings.HasPrefix(task, "seedance:") {
		return store.FindSeedance(ctx, task, user, key)
	}
	return nil, nil
}
