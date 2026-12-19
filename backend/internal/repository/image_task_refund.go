package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// RefundImageTask returns false,nil only while the original log is not visible.
// The receipt is private to the worker which committed Apply. Match its identity,
// fingerprint and exact amount against both persisted records before claiming.
func (r *usageBillingRepository) RefundImageTask(ctx context.Context, c service.UsageBillingCommand) (bool, error) {
	id, ok := strings.CutPrefix(c.RequestID, "image_task:")
	if !ok || id == "" || c.RequestFingerprint == "" || (c.BalanceCost > 0) == (c.SubscriptionCost > 0) {
		return false, service.ErrUsageBillingRequestConflict
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var logID int64
	var chargedAt time.Time
	var cost float64
	var sub sql.NullInt64
	err = tx.QueryRowContext(ctx, `
		SELECT l.id, l.actual_cost, l.subscription_id, d.created_at
		FROM usage_logs l JOIN usage_billing_dedup d ON d.request_id=l.request_id AND d.api_key_id=l.api_key_id
		WHERE l.request_id=$1 AND l.api_key_id=$2 AND l.user_id=$3 AND l.account_id=$4
		AND d.request_fingerprint=$5 FOR SHARE OF l, d
	`, c.RequestID, c.APIKeyID, c.UserID, c.AccountID, c.RequestFingerprint).Scan(&logID, &cost, &sub, &chargedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	amount := service.QuantizeUsageBillingAmount(cost)
	if amount <= 0 || amount != c.BalanceCost+c.SubscriptionCost ||
		(c.APIKeyQuotaCost != 0 && c.APIKeyQuotaCost != amount) ||
		(c.APIKeyRateLimitCost != 0 && c.APIKeyRateLimitCost != amount) ||
		(c.SubscriptionCost > 0 && (!sub.Valid || c.SubscriptionID == nil || sub.Int64 != *c.SubscriptionID)) {
		return false, service.ErrUsageBillingRequestConflict
	}
	refundID := "image_task_refund:" + id
	applied, err := r.claimUsageBillingRequest(ctx, tx, refundID, c.APIKeyID, c.RequestFingerprint)
	if err != nil {
		return false, err
	}
	if !applied {
		// A matching claim and its effects were committed together.
		return true, nil
	}
	if c.SubscriptionCost > 0 {
		// A reset since the debit must never create new quota in the next window.
		err = refundOne(ctx, tx, `
		UPDATE user_subscriptions SET
		  daily_usage_usd=CASE WHEN daily_window_start>$2 THEN daily_usage_usd ELSE greatest(0, daily_usage_usd-$1) END,
		  weekly_usage_usd=CASE WHEN weekly_window_start>$2 THEN weekly_usage_usd ELSE greatest(0, weekly_usage_usd-$1) END,
		  monthly_usage_usd=CASE WHEN monthly_window_start>$2 THEN monthly_usage_usd ELSE greatest(0, monthly_usage_usd-$1) END,
		  updated_at=now() WHERE id=$3 AND user_id=$4 AND deleted_at IS NULL
	`, amount, chargedAt, sub.Int64, c.UserID)
	} else {
		err = refundOne(ctx, tx, `UPDATE users SET balance=balance+$1,updated_at=now() WHERE id=$2 AND deleted_at IS NULL`, amount, c.UserID)
	}
	if err != nil {
		return false, err
	}
	if c.APIKeyQuotaCost > 0 || c.APIKeyRateLimitCost > 0 {
		// Match the original key, not a replacement. Deleted keys cannot spend quota.
		_, err = tx.ExecContext(ctx, `
		UPDATE api_keys SET
		  status=CASE WHEN $1::numeric>0 AND status=$6 AND (quota=0 OR quota_used-$1<quota) THEN $7 ELSE status END,
		  quota_used=greatest(quota_used-$1, 0),
		  usage_5h=CASE WHEN window_5h_start<=$3 AND window_5h_start+interval '5 hours'>now() THEN greatest(0, usage_5h-$2) ELSE usage_5h END,
		  usage_1d=CASE WHEN window_1d_start<=$3 AND window_1d_start+interval '24 hours'>now() THEN greatest(0, usage_1d-$2) ELSE usage_1d END,
		  usage_7d=CASE WHEN window_7d_start<=$3 AND window_7d_start+interval '7 days'>now() THEN greatest(0, usage_7d-$2) ELSE usage_7d END,
		  updated_at=now() WHERE id=$4 AND user_id=$5 AND deleted_at IS NULL
	`, c.APIKeyQuotaCost, c.APIKeyRateLimitCost, chargedAt, c.APIKeyID, c.UserID, service.StatusAPIKeyQuotaExhausted, service.StatusAPIKeyActive)
		if err != nil {
			return false, err
		}
	}
	// No upstream reversal and no second generated image in usage statistics.
	err = refundOne(ctx, tx, `
		INSERT INTO usage_logs
		(request_id, user_id, api_key_id, account_id, group_id, subscription_id, model, requested_model, billing_type, billing_mode,
		 billing_currency, billing_usd_to_cny, actual_cost, total_cost, account_stats_cost, image_count, created_at)
		SELECT $1, user_id, api_key_id, account_id, group_id, subscription_id, model, requested_model, billing_type, billing_mode,
		 billing_currency, billing_usd_to_cny, -$3::numeric, 0, 0, 0, now() FROM usage_logs WHERE id=$2
	`, refundID, logID, amount)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func refundOne(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("missing image refund target")
	}
	return nil
}
