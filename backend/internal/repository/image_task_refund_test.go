package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// Run only against an empty, disposable PostgreSQL instance on loopback.
// No application DSN or existing customer data is used.
func TestImageRefundPostgres(t *testing.T) {
	if os.Getenv("RUN_IMAGE_REFUND_POSTGRES") != "1" {
		t.Skip("requires a disposable image_refund_test database")
	}
	db, err := sql.Open("postgres", "host=127.0.0.1 port=5432 user=postgres dbname=image_refund_test sslmode=disable")
	require.NoError(t, err)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var empty bool
	require.NoError(t, db.QueryRowContext(ctx, "SELECT NOT EXISTS (SELECT FROM pg_tables WHERE schemaname='public')").Scan(&empty))
	require.True(t, empty)
	require.NoError(t, ApplyMigrations(ctx, db))
	repo := &usageBillingRepository{db: db}
	for i, name := range []string{"balance concurrent", "subscription", "rolled windows", "rollback", "no key limits"} {
		t.Run(name, func(t *testing.T) {
			id := int64(7001 + i)
			exec := func(q string, args ...any) {
				t.Helper()
				_, err := db.ExecContext(ctx, q, args...)
				require.NoError(t, err)
			}
			check := func(q string, want float64) {
				t.Helper()
				var value float64
				require.NoError(t, db.QueryRowContext(ctx, q, id).Scan(&value))
				require.Equal(t, want, value, q)
			}
			exec("INSERT INTO users(id,email,password_hash,balance) VALUES($1,$1::bigint::text||'@example.test','unused',10)", id)
			exec("INSERT INTO groups(id,name) VALUES($1,'images-'||$1::bigint::text)", id)
			exec("INSERT INTO accounts(id,name,platform,type) VALUES($1,'test','openai','apikey')", id)
			exec("INSERT INTO api_keys(id,user_id,group_id,key,name,quota,quota_used) VALUES($1,$1,$1,'test-'||$1::bigint::text,'test',1,0.9)", id)
			exec("INSERT INTO user_subscriptions(id,user_id,group_id,starts_at,expires_at,daily_usage_usd,weekly_usage_usd,monthly_usage_usd) VALUES($1,$1,$1,now(),now()+interval '1 day',1,2,3)", id)
			cmd := service.UsageBillingCommand{RequestID: "image_task:" + name, UserID: id, AccountID: id, APIKeyID: id, AccountType: service.AccountTypeAPIKey, AccountQuotaCost: .07, BalanceCost: .1, APIKeyQuotaCost: .1, APIKeyRateLimitCost: .1}
			if name == "subscription" || name == "rolled windows" {
				cmd.SubscriptionID = &id
				cmd.SubscriptionCost = .1
				cmd.BalanceCost = 0
			}
			if name == "no key limits" {
				cmd.APIKeyQuotaCost = 0
				cmd.APIKeyRateLimitCost = 0
			}
			result, err := repo.Apply(ctx, &cmd)
			require.NoError(t, err)
			require.True(t, result.Applied)
			ok, err := repo.RefundImageTask(ctx, cmd)
			require.NoError(t, err)
			require.False(t, ok, "missing usage row")
			exec("INSERT INTO usage_logs(user_id,api_key_id,account_id,group_id,request_id,subscription_id,model,actual_cost,image_count) VALUES($1,$1,$1,$1,$2,$3,'image-test',0.1000000001,1)", id, cmd.RequestID, cmd.SubscriptionID)
			if name == "balance concurrent" {
				wrong := cmd
				wrong.UserID++
				ok, err = repo.RefundImageTask(ctx, wrong)
				require.NoError(t, err)
				require.False(t, ok)
				wrong = cmd
				wrong.RequestFingerprint = "unmatched"
				ok, err = repo.RefundImageTask(ctx, wrong)
				require.NoError(t, err)
				require.False(t, ok)
				wrong = cmd
				wrong.BalanceCost = .2
				ok, err = repo.RefundImageTask(ctx, wrong)
				require.Error(t, err)
				require.False(t, ok)
				check("SELECT balance FROM users WHERE id=$1", 9.9)
			}
			if name == "rolled windows" {
				exec("UPDATE user_subscriptions SET daily_window_start=now(),daily_usage_usd=4 WHERE id=$1", id)
				exec("UPDATE api_keys SET window_5h_start=now(),usage_5h=2,window_1d_start=now()-interval '2 days',usage_1d=3 WHERE id=$1", id)
			}
			if name == "rollback" {
				exec("ALTER TABLE usage_logs ADD CONSTRAINT simulate_audit_failure CHECK(actual_cost>=0) NOT VALID")
				ok, err = repo.RefundImageTask(ctx, cmd)
				require.Error(t, err)
				require.False(t, ok)
				check("SELECT balance FROM users WHERE id=$1", 9.9)
				check("SELECT quota_used FROM api_keys WHERE id=$1", 1)
				check("SELECT count(*) FROM usage_billing_dedup WHERE api_key_id=$1", 1)
				exec("ALTER TABLE usage_logs DROP CONSTRAINT simulate_audit_failure")
			}
			type outcome struct {
				ok  bool
				err error
			}
			done := make(chan outcome, 8)
			for range cap(done) {
				go func() { ok, err := repo.RefundImageTask(ctx, cmd); done <- outcome{ok, err} }()
			}
			for range cap(done) {
				o := <-done
				require.NoError(t, o.err)
				require.True(t, o.ok)
			}
			check("SELECT count(*) FROM usage_billing_dedup WHERE api_key_id=$1", 2)
			check("SELECT count(*) FROM usage_logs WHERE api_key_id=$1", 2)
			check("SELECT actual_cost FROM usage_logs WHERE api_key_id=$1 AND request_id LIKE 'image_task_refund:%' AND image_count=0 AND account_stats_cost=0", -.1)
			check("SELECT balance FROM users WHERE id=$1", 10)
			check("SELECT (extra->>'quota_used')::numeric FROM accounts WHERE id=$1", .07)
			check("SELECT quota_used FROM api_keys WHERE id=$1 AND status='active'", .9)
			check("SELECT usage_7d FROM api_keys WHERE id=$1", 0)
			check("SELECT weekly_usage_usd FROM user_subscriptions WHERE id=$1", 2)
			check("SELECT monthly_usage_usd FROM user_subscriptions WHERE id=$1", 3)
			if name == "rolled windows" {
				check("SELECT daily_usage_usd FROM user_subscriptions WHERE id=$1", 4)
				check("SELECT usage_5h FROM api_keys WHERE id=$1", 2)
				check("SELECT usage_1d FROM api_keys WHERE id=$1", 3)
			} else {
				check("SELECT daily_usage_usd FROM user_subscriptions WHERE id=$1", 1)
				check("SELECT usage_5h+usage_1d FROM api_keys WHERE id=$1", 0)
			}
		})
	}
}
