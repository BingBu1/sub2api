package service

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// Studio uses an opaque, persisted submission ID. The provider's ID is only
// exposed after it has been bound to the owner and billing snapshot.
type StudioSubmissionStore interface {
	StudioSubmission(context.Context, string, int64, int64) (*SeedanceHold, error)
	TransitionSubmission(context.Context, string, string, string) (bool, error)
}

const StudioVideoPrefix = "studio-"

func (s *OpenAIGatewayService) StudioVideo(ctx context.Context, local string, key *APIKey) (*SeedanceHold, error) {
	id := strings.TrimPrefix(local, StudioVideoPrefix)
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id || key.Group == nil {
		return nil, nil
	}
	store, ok := s.usageBillingRepo.(StudioSubmissionStore)
	if !ok {
		return nil, errors.New("studio video store unavailable")
	}
	h, err := store.StudioSubmission(ctx, id, key.UserID, key.ID)
	if err != nil || h == nil {
		return nil, err
	}
	if h.Pending.SeedanceGroup != key.Group.ID || h.Pending.Submission == "" {
		return nil, nil
	}
	return h, nil
}
func (h *SeedanceHold) StudioStatus() string {
	if h.State == "released" {
		return "failed"
	}
	if h.Task != "" {
		return "accepted"
	}
	if h.Pending.Submission == "unknown" || h.Pending.Submission == "unsent" {
		return "unconfirmed"
	}
	return "submitting"
}

// Bound in-memory images and independent HTTP calls even if clients disconnect.
var studioVideoSlots = make(chan struct{}, 8)

func (s *OpenAIGatewayService) launchStudioVideo(ctx context.Context, c *gin.Context, h *SeedanceHold, a *Account, target string, body []byte, result *OpenAIForwardResult) (*OpenAIForwardResult, error) {
	admission, _ := ctx.Value(seedanceAdmissionKey{}).(seedanceAdmission)
	select {
	case studioVideoSlots <- struct{}{}:
	default:
		s.releaseSeedance(ctx, h, admission.keys)
		c.JSON(429, gin.H{"error": gin.H{"message": "Video submission busy; please try again later"}})
		return nil, errors.New("studio video queue full")
	}
	// Do not capture the gin context or its request buffers in the worker.
	payload := append([]byte(nil), body...)
	go func() {
		defer func() {
			<-studioVideoSlots
			if recover() != nil {
				slog.Error("studio video worker interrupted", "hold", h.ID)
			}
		}()
		s.sendStudioVideo(h, a, target, payload, admission.keys)
	}()
	result.SeedanceHoldID = h.ID
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusAccepted, gin.H{"id": StudioVideoPrefix + h.ID, "status": "submitting"})
	return result, nil
}
func (s *OpenAIGatewayService) sendStudioVideo(h *SeedanceHold, a *Account, target string, body []byte, keys *APIKeyService) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	store := s.usageBillingRepo.(StudioSubmissionStore)
	// Only a successful queued -> sending transition permits a POST. A recovery
	// worker winning the race instead will release an unsent job, never replay it.
	claimed, err := store.TransitionSubmission(ctx, h.ID, "queued", "sending")
	if err != nil || !claimed {
		return
	}
	stage := "unknown"
	defer func() {
		if stage == "bound" {
			return
		}
		op, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if ok, e := store.TransitionSubmission(op, h.ID, "sending", stage); e == nil && ok && stage == "unsent" {
			s.releaseSeedance(op, h, keys)
		}
		if stage == "unknown" {
			slog.Warn("studio video awaiting provider confirmation", "hold", h.ID)
		}
	}()
	if strings.TrimSpace(a.GetCredential("api_key")) == "" {
		stage = "unsent"
		return
	}
	body, ids, err := s.stageSeedanceFrames(ctx, a, target, body, h)
	if err != nil {
		stage = "unsent"
		return
	}
	defer func() {
		if stage == "unsent" {
			s.removeSeedanceImages(a, target, ids)
		}
	}()
	resp, err := s.seedanceVideosRequest(context.WithValue(ctx, studioRequestKey{}, h.ID), a, http.MethodPost, target, body)
	if err != nil {
		var n *net.OpError
		if errors.As(err, &n) && n.Op == "dial" {
			stage = "unsent"
		}
		return
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 400, 401, 403, 404, 413, 415, 422, 429:
		stage = "unsent"
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || !gjson.ValidBytes(raw) {
		return
	}
	id := gjson.GetBytes(raw, "id")
	if id.Type != gjson.String || strings.TrimSpace(id.String()) == "" || validateUpstreamPathSegment("Seedance task ID", id.String()) != nil {
		return
	}
	if s.bindSeedance(ctx, h, SeedanceTaskKey(id.String())) == nil {
		stage = "bound"
	}
}

type studioRequestKey struct{}

// Never infer a refund from a missing entry in a bounded usage log. Only a
// provider echo of our exact correlation ID and a usable task ID may recover it.
func (s *OpenAIGatewayService) recoverStudioSubmission(ctx context.Context, h *SeedanceHold, keys *APIKeyService) {
	store, ok := s.usageBillingRepo.(StudioSubmissionStore)
	if !ok {
		return
	}
	switch h.Pending.Submission {
	case "queued":
		if won, err := store.TransitionSubmission(ctx, h.ID, "queued", "unsent"); err != nil || !won {
			return
		}
		fallthrough
	case "unsent":
		s.releaseSeedance(ctx, h, keys)
		return
	case "sending":
		if won, err := store.TransitionSubmission(ctx, h.ID, "sending", "unknown"); err != nil || !won {
			return
		}
	case "unknown":
	default:
		return
	}
	a, err := s.accountRepo.GetByID(ctx, h.AccountID)
	if err != nil || a == nil {
		return
	}
	base, err := s.validateUpstreamBaseURL(a.GetCredential("base_url"))
	if err != nil {
		return
	}
	base = strings.TrimSuffix(strings.TrimSuffix(seedanceVideosBase(base), "/api/v3"), "/v3")
	resp, err := s.seedanceVideosRequest(ctx, a, http.MethodGet, base+"/api/log/token", nil)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil || !gjson.ValidBytes(raw) {
		return
	}
	id := studioRecoveryID(raw, h)
	if id != "" {
		_ = s.bindSeedance(ctx, h, SeedanceTaskKey(id))
	}
}
func studioRecoveryID(raw []byte, h *SeedanceHold) string {
	var found string
	for _, row := range gjson.GetBytes(raw, "data").Array() {
		if row.Get("request_id").String() != h.ID || row.Get("model_name").String() != h.Pending.UpstreamModel {
			continue
		}
		other := gjson.Parse(row.Get("other").String())
		id := other.Get("task_id").String()
		if h.Pending.SeedanceArk && !strings.HasPrefix(id, "cgt-") {
			id = other.Get("ark_task_id").String()
			if !strings.HasPrefix(id, "cgt-") {
				continue
			}
		}
		if id == "" || validateUpstreamPathSegment("Seedance task ID", id) != nil {
			continue
		}
		if found != "" && id != found {
			return ""
		}
		found = id
	}
	return found
}
