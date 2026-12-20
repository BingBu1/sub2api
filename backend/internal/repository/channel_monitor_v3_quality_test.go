package repository

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestMonitorV3WindowUsesV2(t *testing.T) {
	cfg := &service.ChannelMonitorV2Config{HealthThresholds: service.DefaultChannelMonitorV2HealthThresholds(), IgnoredErrorCategories: []string{"ignore"}}
	cfg.HealthThresholds.MinimumSample = 5
	a := newMetricAccumulator()
	a.addFact(channelMonitorV2Fact{Success: 20, Errors: 4, Input: 20, CacheCreation: 10, CacheRead: 70, TTFTSum: 11000, TTFTCount: 10})
	a.hist["ttft"] = map[int64]int64{1000: 8, 2000: 2}
	key := service.ChannelMonitorV3Key{GroupID: 1, Model: "x"}
	w := v3Window{key: a}
	out := w.indicators([]service.ChannelMonitorV3ErrorFact{{GroupID: 1, Model: "x", Category: "ignore", Errors: 3}}, cfg)[key]
	require.Equal(t, 0.7, *out.CacheRate)
	require.Equal(t, 1100.0, *out.TTFTAvgMs)
	require.Equal(t, int64(2000), *out.TTFTP90Ms)
	want := service.ChannelMonitorV2Metric{RequestCount: 21, ErrorRate: 1.0 / 21, CacheRate: 0.7, CacheRateDenominator: 100, TTFT: latencyMetric(11000, 10, a.hist["ttft"])}
	require.Equal(t, service.ChannelMonitorV2HealthForWithThresholds(want, cfg.HealthThresholds).Score, out.HealthScore)
	require.Empty(t, v3Window{key: newMetricAccumulator()}.indicators(nil, cfg))
	cfg.HealthThresholds.MinimumSample = 100
	require.Nil(t, w.indicators(nil, cfg)[key].HealthScore)
}
