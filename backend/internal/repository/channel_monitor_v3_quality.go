package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func v3QualityState(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (*service.QualityReport, error) {
	report := &service.QualityReport{Rules: service.DefaultQualityRules(), Items: []service.QualitySummary{}}
	var raw []byte
	if err := db.QueryRowContext(ctx, "SELECT quality_rules,quality_through FROM channel_monitor_v3_config WHERE id=1").Scan(&raw, &report.Through); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &report.Rules); err != nil {
		return nil, err
	}
	return report, report.Rules.Validate()
}

func (r *channelMonitorV3Repository) SaveQualityRules(ctx context.Context, rules service.QualityRules) error {
	raw, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, "UPDATE channel_monitor_v3_config SET quality_rules=$1::jsonb WHERE id=1", string(raw))
	return err
}

func (r *channelMonitorV3Repository) QualityReport(ctx context.Context) (*service.QualityReport, error) {
	report, err := v3QualityState(ctx, r.db)
	if err != nil || report.Through == nil {
		return report, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT d.summary,g.name,coalesce(a.name,'') FROM channel_monitor_v3_quality_daily d
 JOIN groups g ON g.id=d.group_id LEFT JOIN accounts a ON a.id=d.account_id
 WHERE d.period_end=$1 AND `+monitorScope("d.group_id", "d.model")+` ORDER BY d.group_id,d.model,d.account_id`, *report.Through)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s service.QualitySummary
		var raw []byte
		var group, account string
		if err = rows.Scan(&raw, &group, &account); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		s.GroupName = group
		s.AccountName = account
		report.Items = append(report.Items, s)
	}
	return report, rows.Err()
}

// The reference window ends before the day being evaluated. EXISTS prevents
// overlapping whole-group and specific-model components from duplicating fees.
var qualityTrafficSQL = `WITH baseline AS (
 SELECT ul.group_id,` + channelMonitorV2ModelSQL + ` AS model,percentile_cont(0.999) WITHIN GROUP (ORDER BY ul.actual_cost::float8) AS p999
 FROM usage_logs ul WHERE ul.created_at >= $1 AND ul.created_at < $2 AND ` + usageLogSuccessFilterUL + ` AND coalesce(ul.request_type,0) NOT IN (4,6)
 AND ` + monitorScope("ul.group_id", channelMonitorV2ModelSQL) + ` GROUP BY 1,2 HAVING count(*) >= $4
)
SELECT ul.group_id,ul.account_id,m.requested,m.sent,coalesce(trim(ul.upstream_response_model),''),
 ul.upstream_model_mismatch,coalesce(trim(ul.model_mapping_chain),'')<>'',g.platform,ul.created_at,
 ul.input_tokens,ul.output_tokens,ul.cache_creation_tokens,ul.cache_read_tokens,ul.cache_creation_5m_tokens,ul.cache_creation_1h_tokens,
 coalesce(ul.image_input_tokens,0),coalesce(ul.image_output_tokens,0),ul.image_count,ul.video_count,
 ul.stream,ul.duration_ms,ul.first_token_ms,ul.actual_cost,ul.total_cost,ul.rate_multiplier,coalesce(ul.account_rate_multiplier,1),
 coalesce(a.rate_multiplier,1),ul.account_stats_cost,b.p999,coalesce(ul.service_tier,''),coalesce(ul.reasoning_effort,''),
 CASE WHEN limits.n ~ '^[0-9]{1,10}$' THEN limits.n::bigint ELSE 0 END
 FROM usage_logs ul JOIN groups g ON g.id=ul.group_id JOIN accounts a ON a.id=ul.account_id
 CROSS JOIN LATERAL (SELECT ` + channelMonitorV2ModelSQL + ` AS requested,coalesce(nullif(trim(ul.upstream_model),''),` + channelMonitorV2ModelSQL + `) AS sent) m
 CROSS JOIN LATERAL (SELECT a.extra->'upstream_model_metadata'->'models'->m.sent AS meta) info
 CROSS JOIN LATERAL (SELECT coalesce(nullif(info.meta->>'max_context_window','0'), info.meta->>'context_window') AS n) limits
 LEFT JOIN baseline b ON b.group_id=ul.group_id AND b.model=m.requested
 WHERE ul.created_at >= $2 AND ul.created_at < $3 AND ` + usageLogSuccessFilterUL + ` AND coalesce(ul.request_type,0) NOT IN (4,6)
 AND ` + monitorScope("ul.group_id", "m.requested")

func (r *channelMonitorV3Repository) ReviewQuality(ctx context.Context, end time.Time, channel func(int64) (*service.Channel, error)) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(732910302)").Scan(&locked); err != nil || !locked {
		return err
	}
	state, err := v3QualityState(ctx, tx)
	if err != nil {
		return err
	}
	if state.Through != nil && !state.Through.Before(end) {
		return nil
	}
	rules := state.Rules
	rows, err := tx.QueryContext(ctx, qualityTrafficSQL, end.Add(-8*24*time.Hour), end.Add(-24*time.Hour), end, rules.MinBaseline)
	if err != nil {
		return err
	}
	defer rows.Close()
	type key struct {
		group, account int64
		model          string
	}
	sums := map[key]*service.QualitySummary{}
	for rows.Next() {
		var x service.QualitySample
		t := &x.Tokens
		if err = rows.Scan(&x.GroupID, &x.AccountID, &x.Model, &x.Upstream, &x.Response, &x.Mismatch, &x.Mapped, &x.Platform, &x.At,
			&t.InputTokens, &t.OutputTokens, &t.CacheCreationTokens, &t.CacheReadTokens, &t.CacheCreation5mTokens, &t.CacheCreation1hTokens, &t.ImageInputTokens, &t.ImageOutputTokens, &x.Images, &x.Videos,
			&x.Stream, &x.Duration, &x.FirstToken, &x.Actual, &x.Total, &x.Rate, &x.AccountRate, &x.ConfiguredRate, &x.Stats, &x.P999, &x.ServiceTier, &x.Reasoning, &x.ContextLimit); err != nil {
			return err
		}
		ch, err := channel(x.GroupID)
		if err != nil {
			return err
		}
		k := key{x.GroupID, x.AccountID, x.Model}
		if sums[k] == nil {
			sums[k] = &service.QualitySummary{}
		}
		sums[k].AddWithChannel(x, rules, ch)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, s := range sums {
		s.Finish(end, rules)
		data, err := json.Marshal(s)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO channel_monitor_v3_quality_daily(period_end,group_id,model,account_id,summary)
 SELECT $1,$2::bigint,$3::text,$4,$5::jsonb WHERE `+monitorScope("$2::bigint", "$3::text"), end, s.GroupID, s.Model, s.AccountID, string(data)); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM channel_monitor_v3_quality_daily WHERE period_end <= $1", end.Add(-30*24*time.Hour)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE channel_monitor_v3_config SET quality_through=$1 WHERE id=1", end); err != nil {
		return err
	}
	return tx.Commit()
}
