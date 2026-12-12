package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

var counterAffiliateTest atomic.Int64

// Run only against a disposable empty database. Never use a production DSN.
func TestAffiliateAdminPostgres(t *testing.T) {
	dsn := os.Getenv("AFFILIATE_DISPOSABLE_TEST_DSN")
	if dsn == "" {
		t.Skip("set AFFILIATE_DISPOSABLE_TEST_DSN to a disposable PostgreSQL database")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	var tables int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='public'`).Scan(&tables))
	require.Zero(t, tables, "test database must be empty")
	require.NoError(t, ApplyMigrations(ctx, db))
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := &affiliateRepository{client: client}
	svc := service.NewAffiliateService(repo, nil, nil, nil)
	create := func() int64 {
		var id int64
		require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash,role,status,balance,concurrency) VALUES($1,'test','user','active',10,5) RETURNING id`, fmt.Sprintf("affiliate-%d@example.test", counterAffiliateTest.Add(1))).Scan(&id))
		return id
	}
	inviter, invitee, admin := create(), create(), create()
	in := service.AffiliateAdminOperation{Kind: "rebate", InviterID: inviter, InviteeID: invitee, ActorID: admin, Amount: 12.34567891, Note: "test grant"}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.AdminApplyAffiliateOperation(ctx, in, "concurrent")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	var quota, history, balance float64
	var count, ledgerCount, ops int
	require.NoError(t, db.QueryRow(`SELECT aff_quota,aff_history_quota,aff_count FROM user_affiliates WHERE user_id=$1`, inviter).Scan(&quota, &history, &count))
	require.InDelta(t, in.Amount, quota, 1e-8)
	require.InDelta(t, in.Amount, history, 1e-8)
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=$1`, invitee).Scan(&balance))
	require.Equal(t, 10.0, balance)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM user_affiliate_ledger WHERE user_id=$1`, inviter).Scan(&ledgerCount))
	require.Equal(t, 1, ledgerCount)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM affiliate_admin_operations`).Scan(&ops))
	require.Equal(t, 1, ops)
	records, total, err := repo.ListAffiliateRebateRecords(ctx, service.AffiliateRecordFilter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, &admin, records[0].AdminActorID)
	require.Equal(t, in.Note, records[0].AdminNote)
	result, err := svc.AdminApplyAffiliateOperation(ctx, in, "concurrent")
	require.NoError(t, err)
	require.True(t, result.Replayed)
	changed := in
	changed.Amount++
	_, err = svc.AdminApplyAffiliateOperation(ctx, changed, "concurrent")
	require.ErrorIs(t, err, service.ErrIdempotencyKeyConflict)
	changed = in
	changed.InviterID = create()
	_, err = svc.AdminApplyAffiliateOperation(ctx, changed, "conflict")
	require.ErrorIs(t, err, service.ErrAffiliateAlreadyBound)
	changed = in
	changed.Kind = "bind"
	changed.Amount = 0
	changed.InviterID = invitee
	changed.InviteeID = inviter
	_, err = svc.AdminApplyAffiliateOperation(ctx, changed, "cycle")
	require.ErrorIs(t, err, service.ErrAffiliateRelationshipInvalid)
	_, err = repo.BindInviter(ctx, inviter, invitee)
	require.ErrorIs(t, err, service.ErrAffiliateRelationshipInvalid)
	// Audit failure must roll back the relationship, count, grant and ledger together.
	_, err = db.Exec(`ALTER TABLE affiliate_admin_operations ADD CONSTRAINT reject_test_note CHECK(note <> 'fail-audit')`)
	require.NoError(t, err)
	failed := in
	failed.InviteeID = create()
	failed.Note = "fail-audit"
	_, err = svc.AdminApplyAffiliateOperation(ctx, failed, "rollback")
	require.Error(t, err)
	require.NoError(t, db.QueryRow(`SELECT aff_quota,aff_history_quota,aff_count FROM user_affiliates WHERE user_id=$1`, inviter).Scan(&quota, &history, &count))
	require.InDelta(t, in.Amount, quota, 1e-8)
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM user_affiliates WHERE user_id=$1 AND inviter_id IS NOT NULL`, failed.InviteeID).Scan(&count))
	require.Zero(t, count)
	// Existing relationship can be saved again without incrementing counts.
	bind := in
	bind.Kind = "bind"
	bind.Amount = 0
	_, err = svc.AdminApplyAffiliateOperation(ctx, bind, "bind-existing")
	require.NoError(t, err)
	newInvitee := create()
	bind.InviteeID = newInvitee
	_, err = svc.AdminApplyAffiliateOperation(ctx, bind, "bind-new")
	require.NoError(t, err)
	bound, err := repo.BindInviter(ctx, create(), inviter)
	require.NoError(t, err)
	require.True(t, bound)
	_, err = db.Exec(`UPDATE users SET deleted_at=NOW() WHERE id=$1`, newInvitee)
	require.NoError(t, err)
	_, err = svc.AdminApplyAffiliateOperation(ctx, bind, "deleted")
	require.ErrorIs(t, err, service.ErrUserNotFound)
}
