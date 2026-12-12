package repository

import (
	"context"
	"database/sql"
	"fmt"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.AffiliateAdminMutationRepository = (*affiliateRepository)(nil)

// All invitation graph writes (including signup) take the same transaction lock.
// This prevents concurrent A->B / B->A bindings from creating a cycle.
func lockAffiliateGraph(ctx context.Context, client affiliateQueryExecer) error {
	_, err := client.ExecContext(ctx, `SELECT pg_advisory_xact_lock(731824091)`)
	return err
}

func validateAffiliateGraph(ctx context.Context, client affiliateQueryExecer, inviteeID, inviterID int64) error {
	count, err := scanInt64(ctx, client, `WITH RECURSIVE ancestors AS (
 SELECT user_id, inviter_id FROM user_affiliates WHERE user_id = $1
 UNION
 SELECT ua.user_id, ua.inviter_id FROM user_affiliates ua JOIN ancestors a ON ua.user_id = a.inviter_id
) SELECT COUNT(*) FROM ancestors WHERE user_id = $2`, inviterID, inviteeID)
	if err != nil {
		return err
	}
	if count > 0 || inviteeID == inviterID {
		return service.ErrAffiliateRelationshipInvalid
	}
	return nil
}

func (r *affiliateRepository) ApplyAdminAffiliateOperation(ctx context.Context, in service.AffiliateAdminOperation) (*service.AffiliateAdminResult, error) {
	var result *service.AffiliateAdminResult
	err := r.withTx(ctx, func(ctx context.Context, client *dbent.Client) error {
		if err := lockAffiliateGraph(ctx, client); err != nil {
			return err
		}
		var err error
		result, err = findAffiliateAdminOperation(ctx, client, in)
		if err != nil || result != nil {
			return err
		}

		// Lock active users to prevent soft deletion during this operation.
		rows, err := client.QueryContext(ctx, `SELECT id FROM users WHERE id IN ($1, $2) AND deleted_at IS NULL ORDER BY id FOR SHARE`, in.InviterID, in.InviteeID)
		if err != nil {
			return err
		}
		count := 0
		for rows.Next() {
			count++
		}
		rowErr := rows.Err()
		_ = rows.Close()
		if rowErr != nil {
			return rowErr
		}
		if count != 2 {
			return service.ErrUserNotFound
		}
		if _, err = ensureUserAffiliateWithClient(ctx, client, in.InviterID); err != nil {
			return err
		}
		invitee, err := ensureUserAffiliateWithClient(ctx, client, in.InviteeID)
		if err != nil {
			return err
		}
		if invitee.InviterID != nil && *invitee.InviterID != in.InviterID {
			return service.ErrAffiliateAlreadyBound
		}
		if invitee.InviterID == nil {
			if err = validateAffiliateGraph(ctx, client, in.InviteeID, in.InviterID); err != nil {
				return err
			}
			if _, err = client.ExecContext(ctx, `UPDATE user_affiliates SET inviter_id = $1, updated_at = NOW() WHERE user_id = $2`, in.InviterID, in.InviteeID); err != nil {
				return err
			}
			if _, err = client.ExecContext(ctx, `UPDATE user_affiliates SET aff_count = aff_count + 1, updated_at = NOW() WHERE user_id = $1`, in.InviterID); err != nil {
				return err
			}
		}

		result = &service.AffiliateAdminResult{InviterID: in.InviterID, InviteeID: in.InviteeID, Amount: in.Amount}
		if in.Kind == "rebate" {
			// Explicit manual grants are immediately available; they do not charge the invitee
			// or apply the automatic recharge rate, freeze period, expiry or cap.
			if _, err = client.ExecContext(ctx, `UPDATE user_affiliates SET aff_quota = aff_quota + $1, aff_history_quota = aff_history_quota + $1, updated_at = NOW() WHERE user_id = $2`, in.Amount, in.InviterID); err != nil {
				return err
			}
			ledgerID, err := scanInt64(ctx, client, `INSERT INTO user_affiliate_ledger
 (user_id, action, amount, source_user_id, operation_id, admin_actor_id, admin_note,
 aff_quota_after, aff_frozen_quota_after, aff_history_quota_after, created_at, updated_at)
 SELECT user_id, 'accrue', $2, $3, $4, $5, $6, aff_quota, aff_frozen_quota, aff_history_quota, NOW(), NOW()
 FROM user_affiliates WHERE user_id = $1 RETURNING id`, in.InviterID, in.Amount, in.InviteeID, in.OperationID, in.ActorID, in.Note)
			if err != nil {
				return err
			}
			result.LedgerID = &ledgerID
		}
		snapshot, err := queryAffiliateTransferSnapshot(ctx, client, in.InviterID)
		if err != nil {
			return err
		}
		result.AvailableQuotaAfter = snapshot.AvailableQuotaAfter
		result.HistoryQuotaAfter = snapshot.HistoryQuotaAfter
		_, err = client.ExecContext(ctx, `INSERT INTO affiliate_admin_operations
 (operation_id, kind, inviter_id, invitee_id, actor_id, amount, note, ledger_id, available_quota_after, history_quota_after)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, in.OperationID, in.Kind, in.InviterID, in.InviteeID, in.ActorID, in.Amount, in.Note, nullableInt64Arg(result.LedgerID), result.AvailableQuotaAfter, result.HistoryQuotaAfter)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func findAffiliateAdminOperation(ctx context.Context, client affiliateQueryExecer, in service.AffiliateAdminOperation) (*service.AffiliateAdminResult, error) {
	rows, err := client.QueryContext(ctx, `SELECT kind, inviter_id, invitee_id, actor_id, amount::double precision, note, ledger_id,
 available_quota_after::double precision, history_quota_after::double precision
 FROM affiliate_admin_operations WHERE operation_id = $1`, in.OperationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var kind, note string
	var actorID int64
	var ledgerID sql.NullInt64
	out := &service.AffiliateAdminResult{Replayed: true}
	if err := rows.Scan(&kind, &out.InviterID, &out.InviteeID, &actorID, &out.Amount, &note, &ledgerID, &out.AvailableQuotaAfter, &out.HistoryQuotaAfter); err != nil {
		return nil, fmt.Errorf("read affiliate operation: %w", err)
	}
	if kind != in.Kind || out.InviterID != in.InviterID || out.InviteeID != in.InviteeID || actorID != in.ActorID || out.Amount != in.Amount || note != in.Note {
		return nil, service.ErrIdempotencyKeyConflict
	}
	out.LedgerID = nullableInt64Ptr(ledgerID)
	return out, rows.Err()
}
