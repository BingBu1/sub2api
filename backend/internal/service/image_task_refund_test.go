package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

type imageRefundStub struct {
	UsageBillingRepository
	calls   int
	missing int
	err     error
}

func (r *imageRefundStub) RefundImageTask(ctx context.Context, cmd UsageBillingCommand) (bool, error) {
	r.calls++
	return r.calls > r.missing && r.err == nil, r.err
}

type flakyImageStorage struct{ calls, fail int }

func (s *flakyImageStorage) Save(context.Context, string, string, []byte) (string, error) {
	s.calls++
	if s.calls <= s.fail {
		return "", errors.New("simulated outage")
	}
	return "https://example.test/image.png", nil
}

func TestImageRefundCompletion(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		fail, writes, refunds int
		dbError, refunded     bool
	}{
		{"recovers", 2, 3, 0, false, false}, {"exhausted", 4, 4, 1, false, true}, {"db unavailable", 4, 4, 1, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &imageTaskMemoryStore{}
			storage := &flakyImageStorage{fail: tc.fail}
			svc := NewImageTaskServiceWithUploader(store, NewImageResultUploader(storage, "images/", 0, nil), time.Hour, time.Minute)
			svc.offloadBackoff = []time.Duration{0, 0, 0}
			owner := ImageTaskOwner{UserID: 1, APIKeyID: 2}
			created, err := svc.Create(context.Background(), owner)
			require.NoError(t, err)
			ctx := WithImageTaskBilling(context.Background(), created.ID)
			b := imageBillingFrom(ctx)
			repo := &imageRefundStub{}
			if tc.dbError {
				repo.err = errors.New("db error")
			}
			b.record(ctx, UsageBillingCommand{RequestID: b.requestID, UserID: 1, APIKeyID: 2, BalanceCost: .1}, repo, nil, nil, nil)
			raw := json.RawMessage(`{"data":[{"b64_json":"AQ=="}]}`)
			require.NoError(t, svc.Complete(ctx, created.ID, 200, raw))
			got, err := svc.Get(ctx, owner, created.ID)
			require.NoError(t, err)
			require.Equal(t, tc.writes, storage.calls)
			require.Equal(t, tc.refunds, repo.calls)
			require.Equal(t, tc.refunded, got.Refunded)
			if tc.refunds == 0 {
				require.Equal(t, ImageTaskStatusCompleted, got.Status)
				return
			}
			require.Equal(t, ImageTaskStatusFailed, got.Status)
			require.Equal(t, 502, got.HTTPStatus)
			require.Empty(t, got.Result)
			if tc.refunded {
				require.Contains(t, string(got.Error), "has been refunded")
			} else {
				require.Contains(t, string(got.Error), "Refund pending")
			}
		})
	}
}

func TestImageRefundDownloadExpired(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(403) }))
	defer server.Close()
	u := NewImageResultUploader(&flakyImageStorage{}, "images/", 0, server.Client())
	svc := &ImageTaskService{offloadBackoff: []time.Duration{0, 0, 0}}
	_, err := svc.rewriteWithRetry(context.Background(), u, "abc", json.RawMessage(`{"data":[{"url":"`+server.URL+`"}]}`))
	require.Error(t, err)
	require.EqualValues(t, 1, hits.Load())
}

func TestImageRefundLateDebitAndTimeout(t *testing.T) {
	task := &ImageTaskRecord{ID: "imgtask_abc", UserID: 1, APIKeyID: 2}
	ctx := WithImageTaskBilling(context.Background(), task.ID)
	b := imageBillingFrom(ctx)
	repo := &imageRefundStub{missing: 1}
	timeout, cancel := context.WithTimeout(ctx, time.Millisecond)
	defer cancel()
	ok, err := b.refund(timeout, task, time.Millisecond)
	require.NoError(t, err)
	require.False(t, ok)
	require.Zero(t, repo.calls)
	go func() {
		time.Sleep(time.Millisecond)
		b.record(ctx, UsageBillingCommand{RequestID: b.requestID, UserID: 1, APIKeyID: 2, BalanceCost: .1}, repo, nil, nil, nil)
	}()
	wait, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	ok, err = b.refund(wait, task, time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, 2, repo.calls)
}

func TestImageRefundIDIsolation(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxkey.RequestID, "local")
	require.Equal(t, "local:local", resolveUsageBillingRequestID(ctx, "provider"))
	ctx = context.WithValue(ctx, ctxkey.ClientRequestID, "client")
	require.Equal(t, "client:client", resolveUsageBillingRequestID(ctx, "image_task:spoof"))
	async := WithImageTaskBilling(ctx, "imgtask_abc")
	worker := CopyImageTaskBilling(async, ctx)
	require.Equal(t, "image_task:imgtask_abc", resolveUsageBillingRequestID(worker, imageBillingFrom(worker).requestID))
	require.Nil(t, imageBillingFrom(ctx))
}

type refundTestCache struct {
	BillingCache
	APIKeyQuotaUpdater
	balance, auth int
}

func (c *refundTestCache) InvalidateUserBalance(context.Context, int64) error {
	c.balance++
	return nil
}

func (c *refundTestCache) InvalidateAuthCacheByKey(context.Context, string) { c.auth++ }

func (r *imageRefundStub) Apply(context.Context, *UsageBillingCommand) (*UsageBillingApplyResult, error) {
	return &UsageBillingApplyResult{Applied: true}, nil
}

func TestImageRefundCommittedReceipt(t *testing.T) {
	repo := &imageRefundStub{}
	cache := &refundTestCache{}
	ctx := WithImageTaskBilling(context.Background(), "imgtask_test")
	worker := CopyImageTaskBilling(ctx, context.Background())
	p := &postUsageBillingParams{Cost: &CostBreakdown{ActualCost: .1000000001, TotalCost: .1}, User: &User{ID: 1}, APIKey: &APIKey{ID: 2, Key: "test", Quota: 2}, APIKeyService: cache, Account: &Account{ID: 3}}
	deps := &billingDeps{deferredService: &DeferredService{}, billingCacheService: &BillingCacheService{cache: cache}}
	row := &UsageLog{ActualCost: p.Cost.ActualCost, ImageCount: 1}
	applied, err := applyUsageBilling(worker, ImageTaskBillingRequestID(worker), row, p, deps, repo)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, 1, cache.balance)
	require.Equal(t, 1, cache.auth)
	b := imageBillingFrom(ctx)
	require.Equal(t, .1, b.receipt.BalanceCost)
	require.Equal(t, .1, b.receipt.APIKeyQuotaCost)
	require.NotEmpty(t, b.receipt.RequestFingerprint)
	require.Equal(t, .1, row.ActualCost)
	wait, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	ok, err := b.refund(wait, &ImageTaskRecord{ID: "imgtask_test", UserID: 1, APIKeyID: 2}, time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, 2, cache.balance)
	require.Equal(t, 2, cache.auth)
}
