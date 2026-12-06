//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSeedreamForwardingAndPerImageBilling(t *testing.T) {
	for _, model := range []struct {
		upstream string
		priceCNY float64
	}{
		{"seedream-5-0-pro", .60},
		{"seedream-5-0-flash", .12},
	} {
		alias := "doubao-" + model.upstream
		t.Run(alias, func(t *testing.T) {
			for _, tc := range []struct {
				name     string
				response string
				count    int
			}{
				{"partial_success", `{"data":[{"url":"https://images.example/output.png"},{"b64_json":"aW1hZ2U="},{"error":"failed"}],"usage":{"generated_images":2}}`, 2},
				{"empty_success_response", `{"data":[{"error":"failed"}],"usage":{"generated_images":3}}`, 0},
			} {
				t.Run(tc.name, func(t *testing.T) {
					const fx = 6.7
					ctx := context.Background()
					billing, resolver, settings, group := currencyTestEnv(t, PlatformOpenAI)
					group.ImageRateIndependent, group.ImageRateMultiplier = true, 1
					group.ModelPricing = []ChannelModelPricing{{Platform: PlatformOpenAI, Models: []string{alias}, BillingMode: BillingModeImage, PerRequestPrice: testPtrFloat64(model.priceCNY / fx)}}
					plaza := &ModelPlazaService{resolver: resolver, billingService: billing}
					groupPolicy := GroupBillingCurrency{Enabled: true, PlatformBillingCurrency: PlatformBillingCurrency{Platform: PlatformOpenAI, Currency: "CNY", USDToCNY: fx}}
					raw, err := json.Marshal(groupPolicy)
					require.NoError(t, err)
					require.NoError(t, settings.settingRepo.Set(ctx, groupBillingCurrencyKey(group.ID), string(raw)))

					body := []byte(fmt.Sprintf(`{"model":%q,"prompt":"draw a cup","n":3,"resolution":"1K","ratio":"16:9","reference_image_urls":["https://images.example/input.png"]}`, alias))
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, openAIImagesGenerationsEndpoint, bytes.NewReader(body))
					c.Request.Header.Set("Content-Type", "application/json")
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(tc.response))}}
					svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, billingService: billing, resolver: resolver}
					parsed, err := svc.ParseOpenAIImagesRequest(c, body)
					require.NoError(t, err)
					require.Equal(t, OpenAIImagesCapabilityAPIKey, parsed.RequiredCapability)
					require.False(t, isOpenAIImageGenerationModel(alias))
					account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
						"api_key": "test-key", "base_url": "https://compatible.example/v1", "model_mapping": map[string]any{alias: model.upstream},
					}}
					result, err := svc.ForwardImages(ctx, c, account, body, parsed, "")
					require.Equal(t, "https://compatible.example/v1/images/generations", upstream.lastReq.URL.String())
					require.Equal(t, HTTPUpstreamProfileSeedream, HTTPUpstreamProfileFromContext(upstream.lastReq.Context()))
					require.Equal(t, model.upstream, gjson.GetBytes(upstream.lastBody, "model").String())
					for _, field := range []string{"prompt", "n", "resolution", "ratio"} {
						require.Equal(t, gjson.GetBytes(body, field).Raw, gjson.GetBytes(upstream.lastBody, field).Raw)
					}
					require.Equal(t, gjson.GetBytes(body, "reference_image_urls").Raw, gjson.GetBytes(upstream.lastBody, "image").Raw)
					require.False(t, gjson.GetBytes(upstream.lastBody, "reference_image_urls").Exists())
					if tc.count == 0 {
						var upstreamErr *OpenAIImagesUpstreamError
						require.ErrorAs(t, err, &upstreamErr)
						require.Equal(t, http.StatusBadGateway, upstreamErr.StatusCode)
						require.Nil(t, result)
						require.Equal(t, http.StatusBadGateway, rec.Code)
						return
					}
					require.NoError(t, err)
					require.Equal(t, tc.count, result.ImageCount)
					require.Equal(t, alias, result.BillingModel)
					key := &APIKey{Group: group, GroupID: &group.ID}
					cost := svc.calculateOpenAIImageCost(ctx, result.BillingModel, key, result, group.ImageRateMultiplier)
					require.Equal(t, string(BillingModeImage), cost.BillingMode)
					display := &PlazaModel{Name: alias, Platform: PlatformOpenAI}
					plaza.fillDisplayPricing(ctx, display, group)
					require.InDelta(t, model.priceCNY, *display.Pricing.PerRequestPrice, 1e-9)
					require.InDelta(t, *display.Pricing.PerRequestPrice*float64(tc.count), cost.ActualCost, 1e-9)
					usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
					user := &User{ID: 17}
					key.ID, key.User = 18, user
					recording := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
					recording.billingService, recording.resolver = billing, resolver
					result.RequestID = "seedream-currency-test"
					require.NoError(t, recording.RecordUsage(ctx, &OpenAIRecordUsageInput{Result: result, APIKey: key, User: user, Account: account}))
					require.NotNil(t, usageRepo.lastLog.BillingCurrency)
					require.Equal(t, "CNY", *usageRepo.lastLog.BillingCurrency)
					require.NotNil(t, usageRepo.lastLog.BillingUSDToCNY)
					require.Equal(t, fx, *usageRepo.lastLog.BillingUSDToCNY)
					require.InDelta(t, cost.ActualCost, usageRepo.lastLog.ActualCost, 1e-9)
				})
			}
		})
	}
}

func TestSeedreamRejectsUnsupportedRequestModes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		endpoint string
		fields   string
	}{
		{"edits", openAIImagesEditsEndpoint, `,"images":[{"image_url":"https://images.example/input.png"}]`},
		{"stream", openAIImagesGenerationsEndpoint, `,"stream":true`},
		{"too_many", openAIImagesGenerationsEndpoint, `,"n":5`},
		{"fractional", openAIImagesGenerationsEndpoint, `,"n":1.5`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"doubao-seedream-5-0-flash","prompt":"draw"` + tc.fields + `}`)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.endpoint, bytes.NewReader(body))
			_, err := (&OpenAIGatewayService{}).ParseOpenAIImagesRequest(c, body)
			require.ErrorContains(t, err, "Seedream")
		})
	}
}
