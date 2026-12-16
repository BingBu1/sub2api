//go:build unit

package repository

import (
	"context"
	"database/sql"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"os"
	"sync"
	"testing"
)

// Use an isolated schema in a disposable PostgreSQL database, never real users.
func TestSeedancePostgresHold(t *testing.T) {
	dsn := os.Getenv("SEEDANCE_TEST_PG")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL DSN")
	}
	ctx := context.Background()
	schema := "hold_" + uuid.NewString()[:8]
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	defer db.Close()
	exec := func(q string) { _, err := db.Exec(q); require.NoError(t, err) }
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	raw, err := os.ReadFile("../../migrations/301_seedance_holds.sql")
	require.NoError(t, err)
	exec(string(raw))
	exec(`CREATE TABLE users(id bigint primary key,balance numeric(20,8),frozen_balance numeric(20,8),deleted_at timestamptz,updated_at timestamptz);
 INSERT INTO users VALUES (1,20,0),(2,-16.19,0);
 CREATE TABLE usage_billing_dedup(id bigserial primary key,request_id text,api_key_id bigint,request_fingerprint text,unique(request_id,api_key_id));CREATE TABLE usage_billing_dedup_archive (LIKE usage_billing_dedup);`)
	r := &usageBillingRepository{db: db}
	var wg sync.WaitGroup
	wins := make(chan *service.SeedanceHold, 16)
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h := &service.SeedanceHold{ID: uuid.NewString(), UserID: 1, KeyID: int64(i + 1), AccountID: 7, Amount: 20}
			if err := r.ReserveSeedance(ctx, h); err == nil {
				wins <- h
			} else if err != service.ErrInsufficientBalance {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	close(wins)
	require.Len(t, wins, 1)
	h := <-wins
	check := func(want, frozen float64) {
		var b, f, old float64
		require.NoError(t, db.QueryRow(`SELECT balance,frozen_balance,(SELECT balance FROM users WHERE id=2) FROM users WHERE id=1`).Scan(&b, &f, &old))
		require.Equal(t, want, b)
		require.Equal(t, frozen, f)
		require.Equal(t, -16.19, old)
	}
	check(0, 20)
	require.NoError(t, r.BindSeedance(ctx, h.ID, "seedance:xyz"))
	exec("UPDATE seedance_holds SET next_check=now()")
	r = &usageBillingRepository{db: db}
	found, err := r.DueSeedance(ctx)
	require.NoError(t, err)
	require.Equal(t, h.ID, found.ID)
	require.Equal(t, "seedance:xyz", found.Task)
	cmd := service.UsageBillingCommand{RequestID: service.StableGrokVideoBillingRequestID(found.Task), SeedanceHoldID: h.ID, UserID: 1, APIKeyID: h.KeyID, AccountID: 7, BalanceCost: 21}
	_, err = r.Apply(ctx, &cmd)
	require.Error(t, err)
	check(0, 20)
	cmd.BalanceCost = 18.1944
	cmd.RequestFingerprint = ""
	result, err := r.Apply(ctx, &cmd)
	require.NoError(t, err)
	require.True(t, result.Applied)
	check(1.8056, 0)
	result, err = r.Apply(ctx, &cmd)
	require.NoError(t, err)
	require.False(t, result.Applied)
	require.Error(t, r.ReleaseSeedance(ctx, h))
	check(1.8056, 0)
	h.ID = uuid.NewString()
	h.Amount = 1
	require.NoError(t, r.ReserveSeedance(ctx, h))
	check(.8056, 1)
	require.NoError(t, r.ReleaseSeedance(ctx, h))
	check(1.8056, 0)
	h.ID = uuid.NewString()
	h.Pending.Submission = "queued"
	require.NoError(t, r.ReserveSeedance(ctx, h))
	require.Error(t, r.ReserveSeedance(ctx, h))
	check(.8056, 1)
	wrong, err := r.StudioSubmission(ctx, h.ID, h.UserID, h.KeyID+1)
	require.NoError(t, err)
	require.Nil(t, wrong)
	ok, err := r.TransitionSubmission(ctx, h.ID, "queued", "sending")
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = r.TransitionSubmission(ctx, h.ID, "queued", "unsent")
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = r.TransitionSubmission(ctx, h.ID, "sending", "unknown")
	require.NoError(t, err)
	require.True(t, ok)
	current, err := r.StudioSubmission(ctx, h.ID, h.UserID, h.KeyID)
	require.NoError(t, err)
	require.Equal(t, "unconfirmed", current.StudioStatus())
	check(.8056, 1)
}
