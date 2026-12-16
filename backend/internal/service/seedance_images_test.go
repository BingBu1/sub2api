//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"io"
	"net/http"
	"testing"
)

const frameTestBody = `{"model":"video","duration":5,"content":[{"type":"text","text":"pan"},{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/w8AAwMCAO+jRZkAAAAASUVORK5CYII="},"role":"first_frame"}]}`

func TestSeedanceFrameUpload(t *testing.T) {
	a := videosTestAccount()
	a.Credentials["base_url"] = "https://91token.299551.com"
	a.Credentials["openai_capabilities"] = []string{"seedance_ark_logs"}
	for _, bad := range []bool{false, true} {
		status := "active"
		if bad {
			status = "failed"
		}
		up := &grokMediaContentUpstreamStub{responses: []*http.Response{grokMediaContentStatusResponse(`{"asset_id":"asset-20261216-demo","status":"` + status + `"}`), grokMediaContentStatusResponse(`{"id":"cgt-demo"}`)}}
		s := &OpenAIGatewayService{httpUpstream: up}
		c, _ := grokMediaContentTestContext("POST", "/api/v3/contents/generations/tasks", nil)
		_, err := s.ForwardSeedance(context.Background(), c, a, SeedanceEndpointCreate, "", []byte(frameTestBody))
		require.Len(t, up.requests, 2)
		require.Equal(t, "/v1/assets", up.requests[0].URL.Path)
		require.Contains(t, up.requests[0].Header.Get("Content-Type"), "multipart/form-data")
		if bad {
			require.Error(t, err)
			require.Equal(t, "DELETE", up.requests[1].Method)
			continue
		}
		require.NoError(t, err)
		raw, err := io.ReadAll(up.requests[1].Body)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "base64")
		require.Equal(t, "asset://asset-20261216-demo", gjson.GetBytes(raw, "content.1.image_url.url").String())
		require.Equal(t, "first_frame", gjson.GetBytes(raw, "content.1.role").String())
	}
}
func TestSeedanceFrameValidation(t *testing.T) {
	_, _, err := seedanceAssetForm("data:image/png;base64,bm90YW5pbWFnZQ==")
	require.Error(t, err)
	s := &OpenAIGatewayService{}
	body := []byte(`{"content":[{"type":"image_url","image_url":{"url":"https://example.org/1.png"}},{"type":"image_url","image_url":{"url":"asset://asset-old"}}]}`)
	out, ids, err := s.prepareSeedanceImages(context.Background(), nil, "https://91token.299551.com/api/v3/contents/generations/tasks", body)
	require.NoError(t, err)
	require.Empty(t, ids)
	require.Equal(t, body, out)
}
