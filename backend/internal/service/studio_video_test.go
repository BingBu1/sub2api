//go:build unit

package service

import (
	"context"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"net/http"
	"testing"
	"time"
)

type studioTestStore struct {
	holdTestStore
	events chan string
}

func (r *studioTestStore) StudioSubmission(context.Context, string, int64, int64) (*SeedanceHold, error) {
	return r.reserved, nil
}
func (r *studioTestStore) TransitionSubmission(_ context.Context, id, from, to string) (bool, error) {
	r.events <- to
	return true, nil
}
func (r *studioTestStore) BindSeedance(_ context.Context, id, task string) error {
	r.events <- task
	return nil
}
func (r *studioTestStore) ReleaseSeedance(_ context.Context, h *SeedanceHold) error {
	r.events <- "refund"
	return nil
}

type studioTestUpstream struct {
	grokMediaContentUpstreamStub
	wait   chan struct{}
	status int
}

func (u *studioTestUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	select {
	case <-u.wait:
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	resp := grokMediaContentStatusResponse(`{"id":"task-abc"}`)
	resp.StatusCode = u.status
	return resp, nil
}
func TestStudioSeedanceDisconnect(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{{200, "seedance:task-abc"}, {400, "unsent"}, {524, "unknown"}} {
		repo := &studioTestStore{events: make(chan string, 6)}
		repo.budget = 100
		up := &studioTestUpstream{wait: make(chan struct{}), status: tc.status}
		s := &OpenAIGatewayService{httpUpstream: up, usageBillingRepo: repo}
		key := &APIKey{ID: 3, UserID: 1, User: &User{ID: 1}, Group: &Group{ID: 2, Platform: PlatformOpenAI, RateMultiplier: .8}}
		key.GroupID = &key.Group.ID
		ctx, cancel := context.WithCancel(WithSeedanceAdmission(WithSeedanceBillingCurrency(WithRequestPricingSnapshot(context.Background())), key, nil, false))
		c, w := grokMediaContentTestContext("POST", "/api/v3/contents/generations/tasks", nil)
		id := uuid.NewString()
		c.Request.Header.Set("X-Studio-Submission", id)
		_, err := s.ForwardSeedance(ctx, c, videosTestAccount(), SeedanceEndpointCreate, "", []byte(`{"model":"video","duration":5,"content":[{"type":"text","text":"waves"}]}`))
		cancel()
		require.NoError(t, err)
		require.Equal(t, 202, w.Code)
		require.Equal(t, "studio-"+id, gjson.Get(w.Body.String(), "id").String())
		close(up.wait)
		expect := func(want string) {
			select {
			case event := <-repo.events:
				require.Equal(t, want, event)
			case <-time.After(3 * time.Second):
				t.Fatal("missing event", want)
			}
		}
		expect("sending")
		expect(tc.want)
		if tc.status == 400 {
			expect("refund")
		}
	}
}
func TestStudioSeedanceRecovery(t *testing.T) {
	h := &SeedanceHold{ID: "abc", Pending: GrokVideoPendingBilling{SeedanceArk: true, UpstreamModel: "example"}}
	raw := []byte(`{"data":[{"request_id":"abc","model_name":"example","other":{"task_id":"cgt-123"}}]}`)
	require.Equal(t, "cgt-123", studioRecoveryID(raw, h))
	h.ID = "different"
	require.Empty(t, studioRecoveryID(raw, h))
}
