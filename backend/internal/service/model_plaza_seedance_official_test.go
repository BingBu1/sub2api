//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPlazaSeedanceOfficialAliasesMatchSettlement(t *testing.T) {
	for _, tc := range []struct {
		alias, model string
		rates        map[string][2]float64
	}{
		{"Seedance2.0-官转", "doubao-seedance-2-0-260128", map[string][2]float64{"480p": {46, 28}, "720p": {46, 28}, "1080p": {51, 31}, "4k": {26, 16}}},
		{"Seedance2.0-Fast-官转", "doubao-seedance-2-0-fast-260128", map[string][2]float64{"480p": {37, 22}, "720p": {37, 22}}},
		{"Seedance2.0-Mini-官转", "doubao-seedance-2-0-mini-260615", map[string][2]float64{"480p": {23, 14}, "720p": {23, 14}}},
		{"Seedance2.5-官转", "doubao-seedance-2-5-260628", map[string][2]float64{"480p": {70, 42}, "720p": {70, 42}, "1080p": {77, 46}, "4k": {31, 19}}},
		{"Seedance2.5-Flash-官转", "doubao-seedance-2-5-flash-261115", map[string][2]float64{"480p": {46, 28}, "720p": {46, 28}}},
	} {
		t.Run(tc.alias, func(t *testing.T) {
			a := arkLogsTestAccount()
			a.Credentials["model_mapping"] = map[string]any{tc.alias: tc.alias}
			tariff := plazaSeedanceTariff([]Account{*a}, 19, PlatformOpenAI, tc.alias)
			require.NotNil(t, tariff)
			require.Equal(t, tc.model, tariff.Model)
			tiers := plazaSeedanceVideoTokenTiers(tariff)
			require.Len(t, tiers, 2*len(tc.rates))
			for _, tier := range tiers {
				require.False(t, tier.Estimated)
				input, index := "none", 0
				if tier.ReferenceVideo {
					input, index = "video", 1
				}
				want := tc.rates[tier.Resolution][index]
				cost, err := tariff.CostCNY(&SeedanceVideosUsage{Model: tc.model, Tokens: 1_000_000, Resolution: tier.Resolution, VideoInput: input})
				require.NoError(t, err)
				require.Equal(t, want, cost)
				require.InDelta(t, cost, tier.OutputPrice*1e6, 1e-9)
			}
		})
	}
}
