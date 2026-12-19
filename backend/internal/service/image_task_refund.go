package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

// The debit must be committed AND independently matched to usage_logs before
// issuing credit. Only Apply's normalized receipt knows which quotas were charged.
type ImageRefundRepository interface {
	RefundImageTask(context.Context, UsageBillingCommand) (bool, error)
}

type imageBillingKey struct{}
type imageBilling struct {
	requestID  string
	ready      chan struct{}
	once       sync.Once
	receipt    UsageBillingCommand
	repo       ImageRefundRepository
	invalidate func(context.Context)
}

// WithImageTaskBilling links an offloaded image to its mandatory usage worker.
func WithImageTaskBilling(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, imageBillingKey{}, &imageBilling{requestID: "image_task:" + id, ready: make(chan struct{})})
}

func imageBillingFrom(ctx context.Context) *imageBilling {
	if ctx == nil {
		return nil
	}
	b, _ := ctx.Value(imageBillingKey{}).(*imageBilling)
	return b
}

// ImageTaskBillingRequestID returns the trusted task ID even in a detached usage worker.
func ImageTaskBillingRequestID(ctx context.Context) string {
	if b := imageBillingFrom(ctx); b != nil {
		return b.requestID
	}
	return ""
}

// CopyImageTaskBilling shares only the billing receipt, never the request body.
func CopyImageTaskBilling(parent, dst context.Context) context.Context {
	if b := imageBillingFrom(parent); b != nil {
		return context.WithValue(dst, imageBillingKey{}, b)
	}
	return dst
}

func (b *imageBilling) record(ctx context.Context, cmd UsageBillingCommand, repo UsageBillingRepository, cache *BillingCacheService, keys APIKeyQuotaUpdater, key *APIKey) {
	b.once.Do(func() {
		b.receipt = cmd
		b.repo, _ = repo.(ImageRefundRepository)
		var groupID int64
		var keyValue string
		if key != nil {
			keyValue = key.Key
			if key.GroupID != nil {
				groupID = *key.GroupID
			}
		}
		b.invalidate = func(ctx context.Context) {
			if cache != nil {
				var err error
				if cmd.BalanceCost > 0 {
					err = cache.InvalidateUserBalance(ctx, cmd.UserID)
				}
				if cmd.SubscriptionCost > 0 && groupID > 0 {
					err = cache.InvalidateSubscription(ctx, cmd.UserID, groupID)
				}
				if cmd.APIKeyRateLimitCost > 0 {
					err = errors.Join(err, cache.InvalidateAPIKeyRateLimit(ctx, cmd.APIKeyID))
				}
				if err != nil {
					logger.L().Warn("image_task.billing_cache_failed", zap.Int64("user_id", cmd.UserID))
				}
			}
			if inv, ok := keys.(apiKeyAuthCacheInvalidator); ok && keyValue != "" {
				inv.InvalidateAuthCacheByKey(ctx, keyValue)
			}
		}
		// Invalidate before releasing the receipt. An enqueued debit could otherwise
		// run after a fast refund and make a fresh cache appear overdrawn.
		b.invalidate(ctx)
		close(b.ready)
	})
}

// Wait for the mandatory usage worker first, then for the separately buffered
// usage log. Neither an absent receipt nor a missing audit row authorizes credit.
func (b *imageBilling) refund(ctx context.Context, task *ImageTaskRecord, interval time.Duration) (bool, error) {
	if b == nil || b.requestID != "image_task:"+task.ID {
		return false, nil
	}
	select {
	case <-ctx.Done():
		return false, nil
	case <-b.ready:
	}
	cmd := b.receipt
	if cmd.UserID != task.UserID || cmd.APIKeyID != task.APIKeyID || cmd.RequestID != b.requestID || b.repo == nil {
		return false, errors.New("invalid image debit receipt")
	}
	if cmd.BalanceCost <= 0 && cmd.SubscriptionCost <= 0 {
		return false, nil
	}
	for {
		ok, err := b.repo.RefundImageTask(ctx, cmd)
		if err != nil {
			return false, err
		}
		if ok {
			if b.invalidate != nil {
				refresh, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer cancel()
				b.invalidate(refresh)
			}
			return true, nil
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-time.After(interval):
		}
	}
}

func (s *ImageTaskService) rewriteWithRetry(ctx context.Context, uploader *ImageResultUploader, id string, result json.RawMessage) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	backoff := s.offloadBackoff
	if backoff == nil {
		backoff = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}
	}
	for attempt := 0; ; attempt++ {
		data, err := uploader.Rewrite(ctx, id, result)
		var status imageDownloadStatus
		if err == nil || attempt >= len(backoff) || (errors.As(err, &status) && status >= 400 && status < 500) {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff[attempt]):
		}
	}
}

func (s *ImageTaskService) offloadFailed(ctx context.Context, id string, cause error) error {
	// Do not log provider URLs, signed query strings or storage credentials.
	fields := []zap.Field{zap.String("task_id", id), zap.String("cause", fmt.Sprintf("%T", cause))}
	var status imageDownloadStatus
	if errors.As(cause, &status) {
		fields = append(fields, zap.Int("download_status", int(status)))
	}
	logger.L().Error("image_task.offload_failed", fields...)
	task, err := s.store.Get(ctx, id)
	if err != nil {
		logger.L().Error("image_task.refund_failed", append(fields, zap.String("stage", "load_task"))...)
		return ErrImageTaskUnavailable.WithCause(err)
	}
	if task.Status != ImageTaskStatusProcessing {
		return nil
	}
	fields = append(fields, zap.Int64("user_id", task.UserID), zap.Int64("api_key_id", task.APIKeyID))
	refundCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer cancel()
	ok, err := imageBillingFrom(ctx).refund(refundCtx, task, 2*time.Second)
	msg := "Could not save the image to object storage. Refund pending. Contact support if the credit does not arrive."
	switch {
	case ok:
		msg = "Image was generated but could not be saved; the charge has been refunded."
		logger.L().Info("image_task.refunded", fields...)
	case err != nil && !errors.Is(err, context.DeadlineExceeded):
		logger.L().Error("image_task.refund_failed", append(fields, zap.String("error_type", fmt.Sprintf("%T", err)))...)
	default:
		logger.L().Error("image_task.refund_pending", fields...)
	}
	return s.finishWithRefund(ctx, id, ImageTaskStatusFailed, http.StatusBadGateway, nil, imageTaskErrorJSON("image_save_failed", msg), ok)
}
