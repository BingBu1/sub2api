package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

type QualityRules struct {
	MinSamples    int              `json:"min_samples"`
	MismatchPct   float64          `json:"mismatch_pct"`
	MissingPct    float64          `json:"missing_pct"`
	MinBaseline   int              `json:"min_baseline"`
	CostFactor    float64          `json:"cost_factor"`
	MinOutput     int              `json:"min_output"`
	MinTPS        float64          `json:"min_tps"`
	MaxTPS        float64          `json:"max_tps"`
	TolerancePct  float64          `json:"tolerance_pct"`
	USDToCNY      float64          `json:"usd_to_cny"`
	ContextLimits map[string]int64 `json:"context_limits"`
}

func DefaultQualityRules() QualityRules {
	return QualityRules{MinSamples: 30, MismatchPct: 5, MissingPct: 95, MinBaseline: 1000, CostFactor: 3, MinOutput: 100, MinTPS: 1, MaxTPS: 500, TolerancePct: 5, USDToCNY: 7, ContextLimits: map[string]int64{}}
}

func (r QualityRules) Validate() error {
	if r.MinSamples < 1 || r.MinSamples > 1000000 || r.MinBaseline < 1 || r.MinBaseline > 10000000 ||
		r.MinOutput < 1 || r.MinOutput > 1000000 || r.MismatchPct <= 0 || r.MismatchPct > 100 ||
		r.MissingPct <= 0 || r.MissingPct > 100 || r.CostFactor <= 1 || r.CostFactor > 1000 ||
		r.MinTPS < 0 || r.MaxTPS <= r.MinTPS || r.MaxTPS > 1000000 || r.TolerancePct < 0 ||
		r.TolerancePct > 100 || r.USDToCNY <= 0 || r.USDToCNY > 100 || len(r.ContextLimits) > 500 {
		return channelMonitorV3Invalid("invalid quality thresholds")
	}
	for model, n := range r.ContextLimits {
		if strings.TrimSpace(model) == "" || model != strings.TrimSpace(model) || len(model) > 400 || n < 1 || n > 1000000000 {
			return channelMonitorV3Invalid("invalid model context limit")
		}
	}
	return nil
}

type QualitySample struct {
	GroupID, AccountID                                          int64
	Model, Upstream, Response, Platform, ServiceTier, Reasoning string
	Mismatch                                                    *bool
	Mapped, Stream                                              bool
	At                                                          time.Time
	Tokens                                                      UsageTokens
	ContextLimit                                                int64
	Duration, FirstToken                                        *int64
	Actual, Total, Rate, AccountRate, ConfiguredRate            float64
	Stats, P999                                                 *float64
	Images, Videos                                              int
}
type QualityFinding struct {
	At        time.Time `json:"at"`
	Value     float64   `json:"value"`
	Reference float64   `json:"reference"`
	Count     int       `json:"count"`
}
type QualitySummary struct {
	GroupID     int64                     `json:"group_id"`
	Model       string                    `json:"model"`
	AccountID   int64                     `json:"account_id"`
	GroupName   string                    `json:"group_name"`
	AccountName string                    `json:"account_name"`
	Samples     int                       `json:"samples"`
	Routed      int                       `json:"routed"`
	Mapped      int                       `json:"mapped"`
	Declared    int                       `json:"declared"`
	Different   int                       `json:"different"`
	Unexpected  int                       `json:"unexpected"`
	Missing     int                       `json:"missing"`
	Text        int                       `json:"text"`
	Checked     int                       `json:"checked"`
	Findings    map[string]QualityFinding `json:"findings"`
	cacheReads  int
}
type QualityReport struct {
	Rules   QualityRules     `json:"rules"`
	Through *time.Time       `json:"through"`
	Items   []QualitySummary `json:"items"`
}
type QualityRepository interface {
	QualityReport(context.Context) (*QualityReport, error)
	SaveQualityRules(context.Context, QualityRules) error
	ReviewQuality(context.Context, time.Time, func(int64) (*Channel, error)) error
}

func (s *ChannelMonitorV3Service) QualityReport(ctx context.Context) (*QualityReport, error) {
	return s.repo.QualityReport(ctx)
}

func (s *ChannelMonitorV3Service) SaveQualityRules(ctx context.Context, r QualityRules) error {
	if err := r.Validate(); err != nil {
		return err
	}
	return s.repo.SaveQualityRules(ctx, r)
}

// Keep one representative value and its time per reason, plus total occurrences.
func (a *QualitySummary) flag(code string, at time.Time, v, ref float64) {
	f := a.Findings[code]
	f.Count++
	if !at.Before(f.At) {
		f.At = at
		f.Value = v
		f.Reference = ref
	}
	a.Findings[code] = f
}

// AddWithChannel mirrors the pricing rule precedence used at settlement.
// Applying the customer tariff to account stats is not independent evidence
// of the USD purchase cost. Exclude that fallback from margin comparisons.
func (a *QualitySummary) AddWithChannel(x QualitySample, r QualityRules, ch *Channel) {
	var configured *float64
	if ch != nil {
		configured = tryCustomRules(ch, x.AccountID, x.GroupID, x.Platform, x.Upstream, x.Tokens, max(x.Images, 1), x.Reasoning)
		if configured == nil && ch.ApplyPricingToAccountStats {
			x.Stats = nil
		}
	}
	a.add(x, r, configured)
}

func (a *QualitySummary) add(x QualitySample, r QualityRules, configured *float64) {
	if a.Samples == 0 {
		a.GroupID = x.GroupID
		a.Model = x.Model
		a.AccountID = x.AccountID
		a.Findings = map[string]QualityFinding{}
	}
	a.Samples++
	if !upstreamModelsMatchForAudit(x.Model, x.Upstream) {
		a.Routed++
	}
	if x.Mapped {
		a.Mapped++
	}
	if x.Response != "" {
		a.Declared++
		if !upstreamModelsMatchForAudit(x.Model, x.Response) {
			a.Different++
		}
		// Keep the original audit verdict when available. Older rows may
		// lack one; use the same alias and case handling as the gateway.
		mismatch := x.Mismatch
		if mismatch == nil {
			mismatch = upstreamModelMismatch(x.Upstream, x.Response)
		}
		if mismatch != nil && *mismatch {
			a.Unexpected++
		}
	}
	t := x.Tokens
	if x.Images == 0 && x.Videos == 0 && t.InputTokens+t.CacheCreationTokens+t.CacheReadTokens > 0 {
		a.Text++
		if t.CacheReadTokens > 0 {
			a.cacheReads++
		}
		if (x.Platform == PlatformAnthropic && t.CacheCreationTokens+t.CacheReadTokens == 0) || (x.Platform == PlatformOpenAI && x.ServiceTier == "") {
			a.Missing++
		}
		if limit := r.ContextLimits[x.Model]; limit > 0 {
			x.ContextLimit = limit
		}
		if x.ContextLimit > 0 && int64(t.InputTokens) > x.ContextLimit {
			a.flag("context", x.At, float64(t.InputTokens), float64(x.ContextLimit))
		}
		if x.Stream && t.OutputTokens >= r.MinOutput && x.Duration != nil && x.FirstToken != nil && *x.FirstToken >= 0 && *x.Duration > *x.FirstToken {
			speed := 1000 * float64(t.OutputTokens) / float64(*x.Duration-*x.FirstToken)
			if speed < r.MinTPS {
				a.flag("slow", x.At, speed, r.MinTPS)
			} else if speed > r.MaxTPS {
				a.flag("fast", x.At, speed, r.MaxTPS)
			}
		}
	}
	if x.P999 != nil && *x.P999 > 0 && x.Actual > *x.P999*r.CostFactor {
		a.flag("cost", x.At, x.Actual, *x.P999*r.CostFactor)
	}
	compare := func(code string, v, ref float64) {
		if math.Abs(v-ref) > math.Max(1e-8, math.Abs(ref)*r.TolerancePct/100) {
			a.flag(code, x.At, v, ref)
		}
	}
	compare("accountRate", x.AccountRate, x.ConfiguredRate)
	if x.Total > 0 {
		compare("sale", x.Actual, x.Total*x.Rate)
	}
	// A nil account cost can also mean a fallback to customer pricing. Never
	// relabel a customer price as a verified USD purchase price.
	if configured != nil && x.Stats != nil {
		compare("price", *x.Stats, *configured)
	}
	cost := x.Stats
	if cost == nil {
		cost = configured
	}
	if cost != nil {
		a.Checked++
		purchase := *cost * x.AccountRate * r.USDToCNY
		if purchase >= x.Actual && x.Actual > 0 {
			a.flag("margin", x.At, purchase, x.Actual)
		}
	}
}

func (a *QualitySummary) Finish(end time.Time, r QualityRules) {
	rate := func(code string, n, d int, threshold float64) {
		if d >= r.MinSamples && float64(n)*100 >= threshold*float64(d) {
			a.flag(code, end, 100*float64(n)/float64(d), threshold)
		}
	}
	rate("response", a.Unexpected, a.Declared, r.MismatchPct)
	rate("route", a.Routed, a.Samples, r.MismatchPct)
	rate("unknown", a.Samples-a.Declared, a.Samples, r.MissingPct)
	rate("fields", a.Missing, a.Text, r.MissingPct)
	if a.Text >= r.MinSamples && a.cacheReads == 0 {
		a.flag("cache", end, 0, float64(a.Text))
	}
}

// Independent from idle probes. A transaction lock and durable watermark
// make restarts and concurrent background nodes safe.
type QualityWorker struct {
	repo     QualityRepository
	settings channelMonitorRuntimeReader
	channels *ChannelService
	ctx      context.Context
	cancel   context.CancelFunc
}

func (w *QualityWorker) Start() {
	go func() {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			if err := w.review(time.Now()); err != nil && w.ctx.Err() == nil {
				logger.LegacyPrintf("service.channel_monitor_v3", "passive quality report failed: %T", err)
			}
			select {
			case <-w.ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (w *QualityWorker) Stop() { w.cancel() }
func (w *QualityWorker) review(now time.Time) error {
	ctx, cancel := context.WithTimeout(w.ctx, 3*time.Minute)
	defer cancel()
	if !w.settings.GetChannelMonitorRuntime(ctx).V3Active() {
		return nil
	}
	end := now.UTC().Add(8 * time.Hour).Truncate(24 * time.Hour).Add(-8 * time.Hour)
	cache := map[int64]*Channel{}
	return w.repo.ReviewQuality(ctx, end, func(groupID int64) (*Channel, error) {
		if ch, ok := cache[groupID]; ok {
			return ch, nil
		}
		ch, err := w.channels.GetChannelForGroup(ctx, groupID)
		if err != nil {
			return nil, err
		}
		cache[groupID] = ch
		return ch, nil
	})
}
