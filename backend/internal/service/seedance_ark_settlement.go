package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
)

const seedanceArkAliasProbeLimit = 4

// Some relays return cgt-* in Ark but write settlement under task_*.
// A nearby log narrows the search. Only the same completed Ark output and
// timestamps establish identity. Actual billable usage still comes from the log.
func (s *OpenAIGatewayService) seedanceArkAliasSettlement(ctx context.Context, account *Account, base, model string, arkStatus, logs []byte) (*SeedanceVideosUsage, error) {
	status := gjson.ParseBytes(arkStatus)
	createdAt := status.Get("created_at").Int()
	updatedAt := status.Get("updated_at").Int()
	videoURL := status.Get("content.video_url").String()
	resolution := status.Get("resolution").String()
	if createdAt <= 0 || updatedAt < createdAt || videoURL == "" || resolution == "" {
		return nil, errSeedanceSettlementIDMissing
	}

	ids := make(map[string]struct{})
	for _, row := range gjson.GetBytes(logs, "data").Array() {
		if seedanceNativeModel(row.Get("model_name").String()) != model {
			continue
		}
		at := row.Get("created_at").Int()
		if at < createdAt || at-updatedAt > 120 {
			continue
		}
		other := gjson.Parse(row.Get("other").String())
		id := other.Get("task_id").String()
		if !strings.HasPrefix(id, "task_") || validateUpstreamPathSegment("Seedance settlement task ID", id) != nil ||
			other.Get("actual_quota").Type != gjson.Number || other.Get("usage_facts.resolution").String() != resolution {
			continue
		}
		ids[id] = struct{}{}
		if len(ids) > seedanceArkAliasProbeLimit {
			return nil, fmt.Errorf("too many potential Seedance settlement aliases")
		}
	}

	var verified *SeedanceVideosUsage
	for id := range ids {
		alias, err := s.seedanceArkAliasStatus(ctx, account, base, id)
		if err != nil {
			return nil, err
		}
		if alias.Get("id").String() != id || alias.Get("status").String() != "succeeded" ||
			seedanceNativeModel(alias.Get("model").String()) != model || alias.Get("resolution").String() != resolution ||
			alias.Get("created_at").Int() != createdAt || alias.Get("updated_at").Int() != updatedAt ||
			alias.Get("content.video_url").String() != videoURL {
			continue
		}
		usage, err := parseSeedanceVideosSettlement(logs, id, model)
		if err != nil {
			return nil, err
		}
		if verified != nil {
			return nil, fmt.Errorf("multiple aliases for Seedance settlement")
		}
		verified = usage
	}
	if verified == nil {
		return nil, errSeedanceSettlementIDMissing
	}
	return verified, nil
}

func (s *OpenAIGatewayService) seedanceArkAliasStatus(ctx context.Context, account *Account, base, id string) (gjson.Result, error) {
	target, err := buildSeedanceURL(base, SeedanceEndpointStatus, id)
	if err != nil {
		return gjson.Result{}, err
	}
	resp, err := s.seedanceVideosRequest(ctx, account, http.MethodGet, target, nil)
	if err != nil {
		return gjson.Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden {
		return gjson.Result{}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return gjson.Result{}, fmt.Errorf("Seedance settlement alias status %d", resp.StatusCode)
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return gjson.Result{}, err
	}
	if len(raw) > limit || !gjson.ValidBytes(raw) {
		return gjson.Result{}, fmt.Errorf("invalid Seedance settlement alias status")
	}
	return gjson.ParseBytes(raw), nil
}
