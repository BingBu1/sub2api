package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQualityReviewScope(t *testing.T) {
	repo := &monitorV3RepoFake{components: []ChannelMonitorV3Component{
		{ID: 1, GroupID: 1, Enabled: true, GroupStatus: StatusActive, Model: "only"},
		{ID: 2, GroupID: 2, Enabled: false}, {ID: 3, GroupID: 3, Enabled: true, GroupDeleted: true}, {ID: 4, GroupID: 4, Enabled: true, GroupStatus: StatusDisabled}}}
	visible, groups, err := monitorV3Service(repo).visibleComponents(context.Background(), ChannelMonitorV3Viewer{Admin: true})
	require.NoError(t, err)
	require.Equal(t, []int64{1}, groups)
	require.Len(t, visible, 1)
	require.Equal(t, "only", visible[0].Model)
}

func TestQualityReviewBoundaries(t *testing.T) {
	r := DefaultQualityRules()
	require.NoError(t, r.Validate())
	r.MinSamples = 2
	r.MismatchPct = 50
	base, stats := 1.0, 0.1
	ms, first := int64(1200), int64(1000)
	x := QualitySample{Model: "a", Upstream: "b", Mapped: true, Response: "b", Actual: 3, Total: 3, Rate: 1, AccountRate: 1, ConfiguredRate: 1, Stats: &stats, P999: &base, Stream: true, Duration: &ms, FirstToken: &first, Tokens: UsageTokens{InputTokens: 50, OutputTokens: 100}, ContextLimit: 50, Platform: PlatformAnthropic}
	var a QualitySummary
	a.add(x, r, nil)
	a.Finish(time.Now(), r)
	require.Empty(t, a.Findings, "no false alarms at limit, mapped response, or low volume")
	x.Tokens.InputTokens++
	x.Tokens.OutputTokens++
	x.Actual += 0.01
	x.Response = "other"
	configured := 0.3
	a.add(x, r, &configured)
	a.Finish(time.Now(), r)
	for _, kind := range []string{"context", "fast", "cost", "response", "price", "fields", "cache"} {
		require.Contains(t, a.Findings, kind)
	}
	require.Equal(t, 2, a.Different)
	require.Equal(t, 1, a.Unexpected)
	require.Equal(t, 50.0, a.Findings["response"].Value)
	r.USDToCNY = 0
	require.Error(t, r.Validate())
	r = DefaultQualityRules()
	r.MaxTPS = r.MinTPS
	require.Error(t, r.Validate())
}

func TestQualityReviewCurrencyAndMissingPrice(t *testing.T) {
	r := DefaultQualityRules()
	r.USDToCNY = 8
	cost := 0.25
	x := QualitySample{Actual: 1, Total: 2, Rate: 0.5, AccountRate: 0.5, ConfiguredRate: 0.5}
	var a QualitySummary
	a.add(x, r, nil)
	require.Empty(t, a.Findings)
	require.Zero(t, a.Checked)
	x.Stats = &cost
	a.AddWithChannel(x, r, &Channel{ApplyPricingToAccountStats: true})
	require.Empty(t, a.Findings)
	require.Zero(t, a.Checked, "customer tariff is not a USD purchase price")
	a.add(x, r, nil)
	require.Equal(t, 1.0, a.Findings["margin"].Value)
	require.Equal(t, 1, a.Checked)
}

func TestQualityReviewModelAliases(t *testing.T) {
	r := DefaultQualityRules()
	r.MinSamples = 1
	x := QualitySample{Model: "Grok-4.5", Upstream: "grok-4.5", Response: "grok-4.5-build"}
	var a QualitySummary
	a.add(x, r, nil)
	matched := false
	x.Mismatch = &matched
	x.Response = "historical-alias"
	a.add(x, r, nil)
	a.Finish(time.Now(), r)
	require.Equal(t, 1, a.Different)
	require.Zero(t, a.Unexpected)
	require.Empty(t, a.Findings)
}
