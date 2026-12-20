package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Use a dedicated test database; the fixtures live only on one connection.
func TestQualityReviewPostgres(t *testing.T) {
	dsn := os.Getenv("V3_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set V3_TEST_POSTGRES for PostgreSQL coverage")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	exec := func(q string) { _, err := db.ExecContext(ctx, q); require.NoError(t, err) }
	exec(`SET search_path TO pg_temp;
 CREATE TEMP TABLE groups(id bigint primary key,name text,status text,deleted_at timestamptz,platform text);
 INSERT INTO groups VALUES(1,'one','active',null,'anthropic'),(2,'two','active',null,'anthropic'),(3,'three','disabled',null,'anthropic'),(4,'four','active',null,'anthropic');
 CREATE TEMP TABLE accounts(id bigint,name text,rate_multiplier numeric,extra jsonb);
 INSERT INTO accounts VALUES (8,'a',1,'{"upstream_model_metadata":{"models":{"ok":{"context_window":10}}}}');
 CREATE TEMP TABLE channel_monitor_v3_components(group_id bigint,model text,enabled bool);
 INSERT INTO channel_monitor_v3_components VALUES (1,'ok',true),(1,'ok',true),(1,'skip',false),(2,'',false),(3,'',true);
 CREATE TEMP TABLE channel_monitor_v3_config(id int);INSERT INTO channel_monitor_v3_config VALUES(1);
 CREATE TEMP TABLE usage_logs AS SELECT g.id group_id,8::bigint account_id,m model,null::text requested_model,null::text upstream_model,m upstream_response_model,false upstream_model_mismatch,null::text model_mapping_chain,
 '2026-01-01 11:00Z'::timestamptz created_at,11 input_tokens,20 output_tokens,0 cache_creation_tokens,0 cache_read_tokens,0 cache_creation_5m_tokens,0 cache_creation_1h_tokens,
 0 image_input_tokens,0 image_output_tokens,0 image_count,0 video_count,false stream,null::int duration_ms,null::int first_token_ms,1.0 actual_cost,1.0 total_cost,1 rate_multiplier,1 account_rate_multiplier,null::numeric account_stats_cost,null::text service_tier,null::text reasoning_effort,0 request_type
 FROM groups g CROSS JOIN unnest(array['ok','skip']) m;`)
	migration, err := os.ReadFile("../../migrations/302_channel_monitor_v3_quality.sql")
	require.NoError(t, err)
	exec(string(migration))
	exec(string(migration))
	repo := &channelMonitorV3Repository{db: db}
	end := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	exec(`CREATE TEMP TABLE channel_monitor_v2_config AS SELECT 1 id,1 version,true enabled,60 refresh_interval_seconds,'auto' card_timeline_mode,
 '[]'::jsonb platforms,'{}'::bigint[] group_ids,'{}'::bigint[] group_order,'{}'::text[] ignored_error_categories,'{}'::jsonb health_thresholds,
 '[]'::jsonb candy_probes,20 candy_history_limit,now() updated_at,1 updated_by;
 CREATE TEMP TABLE channel_monitor_v2_metrics_1m AS SELECT group_id,model,created_at bucket_start,1 success_requests,0 error_requests,
 10 input_tokens,10 cache_creation_tokens,20 cache_read_tokens,250 ttft_sum_ms,1 ttft_count FROM usage_logs;
 CREATE TEMP TABLE channel_monitor_v2_error_metrics_1m(group_id bigint,model text,bucket_start timestamptz,error_category text,error_requests int,taxonomy_version int);
 CREATE TEMP TABLE channel_monitor_v2_latency_histograms_1m AS SELECT group_id,model,created_at bucket_start,0 user_id,'ttft' metric,300 upper_bound_ms,1 sample_count FROM usage_logs;
 CREATE TEMP TABLE channel_monitor_v3_probe_results(id bigserial,group_id bigint,model text,slot_start timestamptz,slot_minutes int,unique(group_id,model,slot_start));`)
	loadWindow := func() *service.ChannelMonitorV3Facts {
		facts, err := repo.SlotFacts(ctx, []int64{1, 2, 3, 4}, end.Add(-24*time.Hour), end, 5*time.Minute, true)
		require.NoError(t, err)
		return facts
	}
	facts := loadWindow()
	require.Len(t, facts.Metrics, 1)
	require.Len(t, facts.Latency, 1)
	metrics := facts.Indicators[service.ChannelMonitorV3Key{GroupID: 1, Model: "ok"}]
	require.Equal(t, 0.5, *metrics.CacheRate)
	require.Equal(t, 250.0, *metrics.TTFTAvgMs)
	require.Equal(t, int64(300), *metrics.TTFTP90Ms)
	id, err := repo.ClaimProbe(ctx, 1, "skip", end, 5)
	require.NoError(t, err)
	require.Zero(t, id)
	n := 0
	channel := func(_ int64) (*service.Channel, error) { n++; return nil, nil }
	for i := 0; i < 2; i++ {
		require.NoError(t, repo.ReviewQuality(ctx, end, channel))
	}
	require.Equal(t, 1, n)
	report, err := repo.QualityReport(ctx)
	require.NoError(t, err)
	require.Len(t, report.Items, 1)
	require.Equal(t, "ok", report.Items[0].Model)
	require.Contains(t, report.Items[0].Findings, "context")
	exec("UPDATE channel_monitor_v3_components SET enabled=false")
	report, err = repo.QualityReport(ctx)
	require.NoError(t, err)
	require.Empty(t, report.Items)
	require.Empty(t, loadWindow().Indicators)
	id, err = repo.ClaimProbe(ctx, 1, "ok", end, 5)
	require.NoError(t, err)
	require.Zero(t, id)
}
