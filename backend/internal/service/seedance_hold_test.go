//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
)

type holdTestStore struct {
	UsageBillingRepository
	SeedanceHoldStore
	reserved *SeedanceHold
	released bool
	budget   float64
}

func (r *holdTestStore) ReserveSeedance(_ context.Context, h *SeedanceHold) error {
	r.reserved = h
	if h.Amount > r.budget {
		return ErrInsufficientBalance
	}
	return nil
}
func (r *holdTestStore) BindSeedance(_ context.Context, id, task string) error {
	r.reserved.Task = task
	r.reserved.State = "pending"
	return nil
}
func (r *holdTestStore) ReleaseSeedance(_ context.Context, h *SeedanceHold) error {
	r.released = true
	return nil
}
func TestSeedanceHoldAdmission(t *testing.T) {
	for _, endpoint := range []GrokMediaEndpoint{SeedanceVideosEndpointCreate, SeedanceEndpointCreate} {
		body := []byte(`{"model":"video","seconds":15,"prompt":"waves"}`)
		if endpoint == SeedanceEndpointCreate {
			body = []byte(`{"model":"video","duration":15,"content":[{"type":"text","text":"waves"}]}`)
		}
		for _, status := range []int{0, 200, 400, 504} {
			a := videosTestAccount()
			a.Credentials["model_mapping"] = map[string]any{"video": "Seedance2.5-官转"}
			key := &APIKey{ID: 3, UserID: 1, User: &User{ID: 1}, Group: &Group{ID: 2, Platform: PlatformOpenAI, RateMultiplier: .8}}
			key.GroupID = &key.Group.ID
			ctx := WithSeedanceAdmission(WithSeedanceBillingCurrency(WithRequestPricingSnapshot(context.Background())), key, nil, false)
			repo := &holdTestStore{budget: 2}
			if status != 0 {
				repo.budget = 100
			}
			upstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`{"id":"test-id","status":"queued"}`)}
			upstream.response.StatusCode = status
			s := &OpenAIGatewayService{httpUpstream: upstream, usageBillingRepo: repo}
			c, w := grokMediaContentTestContext("POST", "/v1/videos", nil)
			_, err := s.ForwardSeedance(ctx, c, a, endpoint, "", body)
			require.NotNil(t, repo.reserved)
			require.GreaterOrEqual(t, repo.reserved.Amount, 18.1944)
			require.Equal(t, .8, repo.reserved.Pending.SeedanceRate)
			if status == 0 {
				require.Error(t, err)
				require.Equal(t, 403, w.Code)
				require.Empty(t, upstream.requests)
				continue
			}
			require.Len(t, upstream.requests, 1)
			require.Equal(t, status == 400, repo.released)
			if status == 200 {
				require.NoError(t, err)
				require.Equal(t, "seedance:test-id", repo.reserved.Task)
				_, err = s.heldSeedanceResult(ctx, repo.reserved, key, nil, a, &OpenAIForwardResult{ResponseID: repo.reserved.Task, SeedanceStatus: "failed"})
				require.NoError(t, err)
				require.True(t, repo.released)
			}
		}
	}
}
func TestSeedanceHoldBounds(t *testing.T) {
	tariff, err := seedanceVideosTariff("Seedance2.5-官转")
	require.NoError(t, err)
	quote := func(body string) float64 {
		n, err := seedanceCeiling([]byte(body), true, tariff)
		require.NoError(t, err)
		return n
	}
	require.Equal(t, quote(`{"duration":30}`), quote(`{"duration":-1}`))
	require.Equal(t, quote(`{}`), quote(`{"duration":30}`))
	require.Greater(t, quote(`{"duration":5,"content":[{"type":"video_url"}],"reference_video_seconds":0.01}`), quote(`{"duration":5}`))
	require.Greater(t, quote(`{"resolution":"4k"}`), quote(`{"resolution":"720p"}`))
	for _, bad := range []string{`{"duration":4,"duration":30}`, `{"duration":0}`, `{"resolution":"8k"}`, `{"duration":31}`, `{"frames":1000}`} {
		_, err := seedanceCeiling([]byte(bad), true, tariff)
		require.Error(t, err)
	}
}
