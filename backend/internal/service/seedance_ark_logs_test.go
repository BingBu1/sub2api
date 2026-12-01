//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func arkLogsTestAccount() *Account {
	a := videosTestAccount()
	a.Credentials["openai_capabilities"] = []string{"seedance_ark_logs"}
	a.Credentials["base_url"] = "https://relay.example/api/v3/"
	return a
}

func TestSeedanceArkLogsPreservesNativeBody(t *testing.T) {
	body := []byte(`{"model":"video","content":[{"type":"text","text":"waves"},{"type":"video_url","video_url":{"url":"https://example.com/input.mp4"},"role":"reference_video"}],"duration":5,"resolution":"720p","camera_fixed":true,"return_last_frame":true,"omni_reference_task_type":"reference"}`)
	upstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`{"id":"task-1"}`)}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	c, w := grokMediaContentTestContext(http.MethodPost, "/api/v3/contents/generations/tasks", nil)
	result, err := svc.ForwardSeedance(context.Background(), c, arkLogsTestAccount(), SeedanceEndpointCreate, "", body)
	require.NoError(t, err)
	require.JSONEq(t, `{"id":"task-1"}`, w.Body.String())
	require.Equal(t, "https://relay.example/api/v3/contents/generations/tasks", upstream.request.URL.String())
	require.NotNil(t, result.SeedanceVideosTariff)
	forwarded, err := io.ReadAll(upstream.request.Body)
	require.NoError(t, err)
	for _, field := range []string{"content", "duration", "resolution", "camera_fixed", "return_last_frame", "omni_reference_task_type"} {
		require.Equal(t, gjson.GetBytes(body, field).Raw, gjson.GetBytes(forwarded, field).Raw)
	}
	require.Equal(t, videosTestModel, gjson.GetBytes(forwarded, "model").String())
	require.False(t, gjson.GetBytes(forwarded, "prompt").Exists())
}

func TestSeedanceArkLogsCorrectsQuotaAndRequiresFinalSettlement(t *testing.T) {
	for _, final := range []bool{true, false} {
		upstream := &grokMediaContentUpstreamStub{responses: []*http.Response{
			grokMediaContentStatusResponse(`{"id":"task-1","status":"succeeded","content":{"video_url":"https://cdn.example/result.mp4"},"usage":{"completion_tokens":275052}}`),
			grokMediaContentStatusResponse(videosTestLogs(videosTestLog("task-1", 87299, final))),
		}}
		svc := &OpenAIGatewayService{httpUpstream: upstream}
		tariff, err := seedanceVideosTariff(videosTestModel)
		require.NoError(t, err)
		c, w := grokMediaContentTestContext(http.MethodGet, "/api/v3/contents/generations/tasks/task-1", nil)
		result, err := svc.ForwardSeedance(WithSeedanceVideosTariff(context.Background(), tariff), c, arkLogsTestAccount(), SeedanceEndpointStatus, "seedance:task-1", nil)
		if !final {
			require.Error(t, err)
			require.Nil(t, result)
			require.Equal(t, 503, w.Code)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, 87299, result.Usage.OutputTokens)
		require.Equal(t, videosTestModel, result.UpstreamModel)
		require.Equal(t, int64(87299), gjson.Get(w.Body.String(), "usage.completion_tokens").Int())
		require.Equal(t, int64(87299), gjson.Get(w.Body.String(), "usage.total_tokens").Int())
		require.Equal(t, "https://cdn.example/result.mp4", gjson.Get(w.Body.String(), "content.video_url").String())
		require.Equal(t, "/api/log/token", upstream.requests[1].URL.Path)
	}
}

func TestSeedanceFinalPartialRefundStillHasActualUsage(t *testing.T) {
	row := videosTestLog("task-1", 108899, true)
	row["type"] = 6
	usage, err := parseSeedanceVideosSettlement([]byte(videosTestLogs(row)), "task-1", videosTestModel)
	require.NoError(t, err)
	require.Equal(t, 108899, usage.Tokens)
}

func TestSeedanceArkLogsOfficialFlashAlias(t *testing.T) {
	const alias = "Seedance2.5-Flash-官转"
	const native = "doubao-seedance-2-5-flash-261115"
	a := arkLogsTestAccount()
	a.Credentials["model_mapping"] = map[string]any{alias: alias}
	row := videosTestLog("task-1", 108000, true)
	row["model_name"] = alias
	upstream := &grokMediaContentUpstreamStub{responses: []*http.Response{
		grokMediaContentStatusResponse(`{"id":"task-1","status":"queued"}`),
		grokMediaContentStatusResponse(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":999999}}`),
		grokMediaContentStatusResponse(videosTestLogs(row)),
	}}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	c, _ := grokMediaContentTestContext(http.MethodPost, "/api/v3/contents/generations/tasks", nil)
	body := []byte(`{"model":"Seedance2.5-Flash-官转","content":[{"type":"text","text":"waves"}],"duration":30,"resolution":"480p"}`)
	created, err := svc.ForwardSeedance(context.Background(), c, a, SeedanceEndpointCreate, "", body)
	require.NoError(t, err)
	require.Equal(t, alias, created.Model)
	require.Equal(t, native, created.SeedanceVideosTariff.Model)
	forwarded, err := io.ReadAll(upstream.requests[0].Body)
	require.NoError(t, err)
	require.Equal(t, native, gjson.GetBytes(forwarded, "model").String())
	c, _ = grokMediaContentTestContext(http.MethodGet, "/api/v3/contents/generations/tasks/task-1", nil)
	completed, err := svc.ForwardSeedance(WithSeedanceVideosTariff(context.Background(), created.SeedanceVideosTariff), c, a, SeedanceEndpointStatus, "seedance:task-1", nil)
	require.NoError(t, err)
	require.Equal(t, 108000, completed.Usage.OutputTokens)
	cost, err := created.SeedanceVideosTariff.CostCNY(completed.SeedanceVideosUsage)
	require.NoError(t, err)
	require.InDelta(t, 4.968, cost, 1e-9)
}
