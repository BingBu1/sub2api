package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.SeedanceHoldStore = (*usageBillingRepository)(nil)

func (r *usageBillingRepository) ReserveSeedance(ctx context.Context, h *service.SeedanceHold) error {
	raw, err := json.Marshal(h.Pending)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO seedance_holds(id,user_id,api_key_id,account_id,amount,snapshot) VALUES($1,$2,$3,$4,$5,$6)`, h.ID, h.UserID, h.KeyID, h.AccountID, h.Amount, string(raw))
	if err != nil {
		return err
	}
	// All keys spend from the same user row. Recheck the predicate under its write lock.
	res, err := tx.ExecContext(ctx, `UPDATE users SET balance=balance-$1,frozen_balance=frozen_balance+$1,updated_at=now() WHERE id=$2 AND deleted_at IS NULL AND balance >= $1`, h.Amount, h.UserID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrInsufficientBalance
	}
	return tx.Commit()
}
func (r *usageBillingRepository) BindSeedance(ctx context.Context, id, task string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE seedance_holds SET task_id=$2,state='pending',updated_at=now(),next_check=now()+interval '1 minute' WHERE id=$1 AND (state='submitting' OR (state='pending' AND task_id=$2))`, id, task)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("cannot bind Seedance task")
	}
	return nil
}

// Lock and move money together. Never fall through to the ordinary overdraft path.
func finishSeedance(ctx context.Context, tx *sql.Tx, id string, userID int64, cmd *service.UsageBillingCommand) (float64, error) {
	var balance float64
	var charged float64
	state := "released"
	var key, account int64
	var task string
	if cmd != nil {
		state = "captured"
		charged = cmd.BalanceCost
		key = cmd.APIKeyID
		account = cmd.AccountID
		task = cmd.RequestID
		if charged <= 0 || cmd.SubscriptionCost != 0 {
			return 0, errors.New("invalid Seedance capture")
		}
	}
	err := tx.QueryRowContext(ctx, `WITH settled AS (
 UPDATE seedance_holds SET state=$3,charged=$4,updated_at=now() WHERE id=$1 AND user_id=$2 AND amount >= $4
 AND (($3='released' AND state IN ('pending','submitting')) OR
 ($3='captured' AND state='pending' AND api_key_id=$5 AND account_id=$6 AND 'grok-video:'||task_id=$7)) RETURNING amount)
 UPDATE users SET balance=balance+settled.amount-$4,frozen_balance=frozen_balance-settled.amount,updated_at=now() FROM settled
 WHERE users.id=$2 AND users.frozen_balance>=settled.amount RETURNING users.balance`, id, userID, state, charged, key, account, task).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.New("Seedance hold closed, mismatched or insufficient; reconciliation required")
	}
	return balance, err
}
func (r *usageBillingRepository) ReleaseSeedance(ctx context.Context, h *service.SeedanceHold) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = finishSeedance(ctx, tx, h.ID, h.UserID, nil); err != nil {
		return err
	}
	return tx.Commit()
}
func scanSeedance(row interface{ Scan(...any) error }) (*service.SeedanceHold, error) {
	var h service.SeedanceHold
	var raw []byte
	err := row.Scan(&h.ID, &h.UserID, &h.KeyID, &h.AccountID, &h.Task, &h.Amount, &raw, &h.State)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(raw, &h.Pending)
	return &h, err
}
func (r *usageBillingRepository) FindSeedance(ctx context.Context, task string, user, key int64) (*service.SeedanceHold, error) {
	return scanSeedance(r.db.QueryRowContext(ctx, `SELECT id,user_id,api_key_id,account_id,task_id,amount,snapshot,state FROM seedance_holds WHERE task_id=$1 AND user_id=$2 AND api_key_id=$3`, task, user, key))
}
func (r *usageBillingRepository) DueSeedance(ctx context.Context) (*service.SeedanceHold, error) {
	return scanSeedance(r.db.QueryRowContext(ctx, `UPDATE seedance_holds SET next_check=now()+CASE WHEN state='submitting' OR created_at < now()-interval '1 day' THEN interval '1 hour' ELSE interval '2 minutes' END
 WHERE id=(SELECT id FROM seedance_holds WHERE state IN ('pending','submitting') AND next_check<=now() ORDER BY next_check LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING id,user_id,api_key_id,account_id,coalesce(task_id,''),amount,snapshot,state`))
}

func (r *usageBillingRepository) StudioSubmission(ctx context.Context, id string, user, key int64) (*service.SeedanceHold, error) {
	return scanSeedance(r.db.QueryRowContext(ctx, `SELECT id,user_id,api_key_id,account_id,coalesce(task_id,''),amount,snapshot,state FROM seedance_holds WHERE id=$1 AND user_id=$2 AND api_key_id=$3`, id, user, key))
}
func (r *usageBillingRepository) TransitionSubmission(ctx context.Context, id, from, to string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE seedance_holds SET snapshot=jsonb_set(snapshot,'{submission}',to_jsonb($3::text)),updated_at=now(),next_check=now()+CASE WHEN $3='sending' THEN interval '6 minutes' ELSE interval '2 minutes' END WHERE id=$1 AND state='submitting' AND snapshot->>'submission'=$2`, id, from, to)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *usageBillingRepository) TrackSeedanceFrames(ctx context.Context, id string, frames []string) error {
	payload, err := json.Marshal(frames)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx, `UPDATE seedance_holds SET snapshot=jsonb_set(snapshot,'{temporary_frames}',$2::jsonb) WHERE id=$1 AND state='submitting'`, id, string(payload))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("frame tracking hold unavailable")
	}
	return nil
}
