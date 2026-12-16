package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	SeedanceVideosEndpointCreate           GrokMediaEndpoint        = "seedance_videos_create"
	SeedanceVideosEndpointStatus           GrokMediaEndpoint        = "seedance_videos_status"
	SeedanceVideosEndpointContent          GrokMediaEndpoint        = "seedance_videos_content"
	OpenAIEndpointCapabilitySeedanceVideos OpenAIEndpointCapability = "seedance_videos"
)

func (e GrokMediaEndpoint) IsSeedanceVideos() bool {
	return e == SeedanceVideosEndpointCreate || e == SeedanceVideosEndpointStatus || e == SeedanceVideosEndpointContent
}

// Values are CNY per million actual billable tokens, before the group/user
// multiplier. Freeze the table at submission, never price from log.quota
// (a settlement log can contain only the adjustment to an earlier precharge).
type SeedanceVideosTariff struct {
	Model          string                `json:"model"`
	Rates          map[string][2]float64 `json:"rates"` // no reference video, reference video
	EstimatedUsage *SeedanceVideosUsage  `json:"estimated_usage,omitempty"`
}

type SeedanceVideosUsage struct {
	Model      string
	Tokens     int
	Resolution string
	VideoInput string
}

type seedanceVideosTariffContextKey struct{}

func WithSeedanceVideosTariff(ctx context.Context, tariff *SeedanceVideosTariff) context.Context {
	return context.WithValue(ctx, seedanceVideosTariffContextKey{}, tariff)
}

// The 91Token catalog labels may appear as account whitelist entries. Use the
// same native IDs for quotes, forwarding, and final settlement.
func seedanceNativeModel(model string) string {
	switch model {
	case "Seedance2.0-官转":
		return "doubao-seedance-2-0-260128"
	case "Seedance2.0-Fast-官转":
		return "doubao-seedance-2-0-fast-260128"
	case "Seedance2.0-Mini-官转":
		return "doubao-seedance-2-0-mini-260615"
	case "Seedance2.5-官转":
		return "doubao-seedance-2-5-260628"
	case "Seedance2.5-Flash-官转":
		return "doubao-seedance-2-5-flash-261115"
	default:
		return model
	}
}

func seedanceVideosTariff(model string) (*SeedanceVideosTariff, error) {
	model = seedanceNativeModel(model)
	t := &SeedanceVideosTariff{Model: model, Rates: map[string][2]float64{}}
	switch model {
	case "Seedance2.0-Discount":
		t.Rates = map[string][2]float64{"720p": {46, 28}, "1080p": {51, 31}}
	case "Seedance2.5-Discount":
		t.Rates = map[string][2]float64{"720p": {70, 42}, "1080p": {77, 46}}
	case "doubao-seedance-2-0-260128":
		t.Rates = map[string][2]float64{"480p": {46, 28}, "720p": {46, 28}, "1080p": {51, 31}, "4k": {26, 16}}
	case "doubao-seedance-2-5-260628":
		t.Rates = map[string][2]float64{"480p": {70, 42}, "720p": {70, 42}, "1080p": {77, 46}, "4k": {31, 19}}
	case "doubao-seedance-2-5-flash-261115":
		t.Rates = map[string][2]float64{"480p": {46, 28}, "720p": {46, 28}}
	case "doubao-seedance-2-0-fast-260128":
		t.Rates = map[string][2]float64{"480p": {37, 22}, "720p": {37, 22}}
	case "doubao-seedance-2-0-mini-260615":
		t.Rates = map[string][2]float64{"480p": {23, 14}, "720p": {23, 14}}
	default:
		return nil, fmt.Errorf("Seedance Videos requires a supported native doubao model")
	}
	return t, nil
}

func (t *SeedanceVideosTariff) maxDurationSeconds() int {
	switch t.Model {
	case "doubao-seedance-2-5-260628", "doubao-seedance-2-5-flash-261115", "Seedance2.5-Discount":
		return 30
	default:
		return 15
	}
}

func (t *SeedanceVideosTariff) CostCNY(u *SeedanceVideosUsage) (float64, error) {
	if t == nil || u == nil || t.Model != u.Model || u.Tokens <= 0 {
		return 0, fmt.Errorf("missing or mismatched Seedance settlement")
	}
	rates, ok := t.Rates[u.Resolution]
	if !ok || (u.VideoInput != "none" && u.VideoInput != "video") {
		return 0, fmt.Errorf("unknown Seedance settlement tier")
	}
	i := 0
	if u.VideoInput == "video" {
		i = 1
	}
	price := rates[i]
	if price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
		return 0, fmt.Errorf("invalid Seedance tariff")
	}
	return float64(u.Tokens) * price / 1e6, nil
}

// Public Videos accepts JSON only. Ark bodies are explicitly translated so
// unsupported callback/tools fields cannot silently disappear at the relay.
func seedanceVideosBody(body []byte, ark bool) ([]byte, GrokMediaRequestInfo, error) {
	var info GrokMediaRequestInfo
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return nil, info, fmt.Errorf("request body must be a JSON object")
	}
	if ark {
		var err error
		info, err = ParseSeedanceRequest(body)
		if err != nil {
			return nil, info, err
		}
		payload := map[string]any{"model": info.Model, "prompt": info.Prompt}
		metadata := map[string]any{}
		var content []any
		for _, item := range gjson.GetBytes(body, "content").Array() {
			if item.Get("type").String() != "text" {
				content = append(content, item.Value())
			}
		}
		if len(content) > 0 {
			metadata["content"] = content
		}
		var unsupported string
		gjson.ParseBytes(body).ForEach(func(k, v gjson.Result) bool {
			switch k.String() {
			case "model", "content":
			case "duration":
				payload["seconds"] = v.Value()
			case "resolution", "ratio", "watermark", "seed", "generate_audio", "camera_fixed", "return_last_frame", "draft", "service_tier", "reference_video_seconds":
				metadata[k.String()] = v.Value()
			default:
				unsupported = k.String()
			}
			return unsupported == ""
		})
		if unsupported != "" {
			return nil, info, fmt.Errorf("Seedance Videos does not support field %s", unsupported)
		}
		payload["metadata"] = metadata
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, info, err
		}
	}
	var normalizeErr error
	body, normalizeErr = normalizeSeedanceVideosOptions(body)
	if normalizeErr != nil {
		return nil, info, normalizeErr
	}
	model := gjson.GetBytes(body, "model")
	if model.Type != gjson.String || strings.TrimSpace(model.String()) == "" {
		return nil, info, fmt.Errorf("model is required")
	}
	info.Model = strings.TrimSpace(model.String())
	prompt := gjson.GetBytes(body, "prompt")
	if prompt.Exists() && prompt.Type != gjson.String {
		return nil, info, fmt.Errorf("prompt must be a string")
	}
	info.Prompt = prompt.String()
	metadata := gjson.GetBytes(body, "metadata")
	if metadata.Exists() && !metadata.IsObject() {
		return nil, info, fmt.Errorf("metadata must be an object")
	}
	for _, field := range []string{"callback_url", "tools", "web_search"} {
		if gjson.GetBytes(body, field).Exists() || metadata.Get(field).Exists() {
			return nil, info, fmt.Errorf("Seedance Videos does not support %s", field)
		}
	}
	seconds := gjson.GetBytes(body, "seconds")
	if !seconds.Exists() {
		body, _ = sjson.SetBytes(body, "seconds", 5)
		info.DurationSeconds = 5
	} else {
		n := seconds.Float()
		if seconds.Type != gjson.Number || math.Trunc(n) != n || (n != -1 && (n < 4 || n > 30)) {
			return nil, info, fmt.Errorf("seconds must be -1 or an integer between 4 and 30")
		}
		info.DurationSeconds = int(n)
	}
	info.Resolution = metadata.Get("resolution").String()
	if info.Resolution == "" {
		info.Resolution = "720p"
		body, _ = sjson.SetBytes(body, "metadata.resolution", info.Resolution)
	}
	content := metadata.Get("content")
	if content.Exists() && !content.IsArray() {
		return nil, info, fmt.Errorf("metadata.content must be an array")
	}
	for _, item := range content.Array() {
		switch item.Get("type").String() {
		case "image_url":
			info.InputImageURLs = append(info.InputImageURLs, item.Get("image_url.url").String())
		case "video_url", "audio_url":
		default:
			return nil, info, fmt.Errorf("metadata.content supports image_url, video_url and audio_url; put text in prompt")
		}
	}
	images := gjson.GetBytes(body, "images")
	if images.Exists() && !images.IsArray() {
		return nil, info, fmt.Errorf("images must be an array")
	}
	for _, item := range images.Array() {
		if item.Type != gjson.String {
			return nil, info, fmt.Errorf("images must contain URL strings")
		}
		info.InputImageURLs = append(info.InputImageURLs, item.String())
	}
	if strings.TrimSpace(info.Prompt) == "" && len(content.Array()) == 0 && len(images.Array()) == 0 {
		return nil, info, fmt.Errorf("prompt or input media is required")
	}
	return body, info, nil
}

func ParseSeedanceVideosRequest(body []byte) (GrokMediaRequestInfo, error) {
	_, info, err := seedanceVideosBody(body, false)
	return info, err
}

func seedanceVideosBase(base string) string {
	return strings.TrimSuffix(strings.TrimRight(base, "/"), "/v1")
}

var errSeedanceSettlementIDMissing = errors.New("Seedance task ID is missing from usage logs")

// Only a final settlement record is authoritative. Precharges have usage_facts
// too, sometimes fractional/estimated tokens, but no actual_quota field.
func parseSeedanceVideosSettlement(body []byte, taskID, model string) (*SeedanceVideosUsage, error) {
	if !gjson.ValidBytes(body) || !gjson.GetBytes(body, "success").Bool() || !gjson.GetBytes(body, "data").IsArray() {
		return nil, fmt.Errorf("invalid Seedance usage log response")
	}
	var found *SeedanceVideosUsage
	matchedID := false
	for _, log := range gjson.GetBytes(body, "data").Array() {
		other := gjson.Parse(log.Get("other").String())
		if other.Get("task_id").String() != taskID {
			continue
		}
		matchedID = true
		logType := log.Get("type").Int()
		final := other.Get("actual_quota").Type == gjson.Number && other.Get("pre_consumed_quota").Type == gjson.Number
		// A type=6 row may be a partial refund after an overestimated hold.
		// Only a successful task's final, positive settlement is chargeable.
		if logType == 6 && (!final || other.Get("actual_quota").Float() <= 0) {
			return nil, fmt.Errorf("Seedance task was refunded")
		}
		if (logType != 2 && logType != 6) || !final || other.Get("actual_quota").Float() <= 0 || other.Get("billing_mode").String() != "tiered_expr" || !other.Get("is_task").Bool() {
			continue
		}
		tokens := other.Get("usage_facts.tokens")
		n := tokens.Float()
		if seedanceNativeModel(log.Get("model_name").String()) != model || tokens.Type != gjson.Number || n <= 0 || n > 1e9 || math.Trunc(n) != n {
			return nil, fmt.Errorf("invalid Seedance final token usage")
		}
		u := &SeedanceVideosUsage{Model: model, Tokens: int(n), Resolution: other.Get("usage_facts.resolution").String(), VideoInput: other.Get("usage_facts.video_input").String()}
		tariff, err := seedanceVideosTariff(model)
		if err != nil {
			return nil, err
		}
		if _, err = tariff.CostCNY(u); err != nil {
			return nil, err
		}
		if found != nil && *found != *u {
			return nil, fmt.Errorf("conflicting Seedance final usage")
		}
		found = u
	}
	if !matchedID {
		return nil, errSeedanceSettlementIDMissing
	}
	if found == nil {
		return nil, fmt.Errorf("Seedance final usage is not available yet")
	}
	return found, nil
}

func (s *OpenAIGatewayService) seedanceVideosRequest(ctx context.Context, account *Account, method, target string, body []byte) (*http.Response, error) {
	key := strings.TrimSpace(account.GetCredential("api_key"))
	if key == "" {
		return nil, fmt.Errorf("Seedance account missing api_key")
	}
	req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	account.ApplyHeaderOverrides(req.Header)
	if id, ok := ctx.Value(studioRequestKey{}).(string); ok {
		req.Header.Set("X-Request-ID", id)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	proxy := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	return s.httpUpstream.Do(req, proxy, account.ID, account.Concurrency)
}

// Retain verified usage for subsequent polls/downloads after it leaves the
// upstream's bounded recent-log window. Ownership is checked by the handler;
// the cache is also isolated by upstream account and task ID.
func (s *OpenAIGatewayService) seedanceVideosFinalUsage(ctx context.Context, account *Account, base, id, model string, arkStatus []byte) (*SeedanceVideosUsage, error) {
	cacheKey := fmt.Sprintf("seedance-videos-usage:%d:%s", account.ID, id)
	if s.cache != nil {
		if raw, err := s.cache.GetGrokVideoPendingBilling(ctx, cacheKey); err == nil && len(raw) > 0 {
			var usage SeedanceVideosUsage
			if json.Unmarshal(raw, &usage) == nil && usage.Model == model {
				if tariff, err := seedanceVideosTariff(model); err == nil {
					if _, err = tariff.CostCNY(&usage); err == nil {
						return &usage, nil
					}
				}
			}
		}
	}
	resp, err := s.seedanceVideosRequest(ctx, account, http.MethodGet, base+"/api/log/token", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Seedance usage log unavailable")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (16<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 16<<20 {
		return nil, fmt.Errorf("Seedance usage log too large")
	}
	usage, err := parseSeedanceVideosSettlement(raw, id, model)
	if errors.Is(err, errSeedanceSettlementIDMissing) && len(arkStatus) > 0 && strings.HasPrefix(id, "cgt-") {
		usage, err = s.seedanceArkAliasSettlement(ctx, account, base, model, arkStatus, raw)
	}
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		encoded, _ := json.Marshal(usage)
		if err = s.cache.SetGrokVideoPendingBilling(ctx, cacheKey, encoded, 24*time.Hour); err != nil {
			return nil, fmt.Errorf("could not retain Seedance final usage")
		}
	}
	return usage, nil
}

func (s *OpenAIGatewayService) forwardSeedanceVideos(ctx context.Context, c *gin.Context, account *Account, endpoint GrokMediaEndpoint, taskID string, body []byte) (*OpenAIForwardResult, error) {
	if endpoint == SeedanceEndpointDelete {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": gin.H{"type": "unsupported_operation", "message": "This Seedance upstream does not support task deletion"}})
		return nil, fmt.Errorf("Seedance Videos cannot delete tasks")
	}
	base, err := s.validateUpstreamBaseURL(account.GetCredential("base_url"))
	if err != nil {
		return nil, err
	}
	base = strings.TrimSuffix(strings.TrimSuffix(seedanceVideosBase(base), "/api/v3"), "/v3")
	videosViaArk := account.UsesSeedanceArkLogs() && endpoint == SeedanceVideosEndpointCreate
	nativeArk := account.UsesSeedanceArkLogs() && (endpoint == SeedanceEndpointCreate || endpoint == SeedanceEndpointStatus || videosViaArk)
	create := endpoint == SeedanceEndpointCreate || endpoint == SeedanceVideosEndpointCreate
	ark := endpoint == SeedanceEndpointCreate || endpoint == SeedanceEndpointStatus
	content := endpoint == SeedanceVideosEndpointContent
	id := strings.TrimPrefix(taskID, "seedance:")
	target, method := base+"/v1/videos", http.MethodGet
	result := &OpenAIForwardResult{ResponseID: taskID, UpstreamEndpoint: "/v1/videos"}
	var videosInfo GrokMediaRequestInfo
	if create {
		var info GrokMediaRequestInfo
		if videosViaArk {
			body, videosInfo, err = seedanceVideosToArk(body)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": err.Error()}})
				return nil, err
			}
		} else if endpoint == SeedanceVideosEndpointCreate && SeedanceVideosRequiresArk(body) {
			err = fmt.Errorf("Seedance options require an Ark + actual token logs account")
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": err.Error()}})
			return nil, err
		}
		if nativeArk {
			info, err = ParseSeedanceRequest(body)
			info.Resolution = strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "resolution").String()))
			if info.Resolution == "" {
				info.Resolution = "720p"
			}
			info.DurationSeconds = int(gjson.GetBytes(body, "duration").Int())
			// A draft ID can refer to another customer's task on a shared account.
			// Do not forward it until draft ownership is supported by the gateway.
			for _, item := range gjson.GetBytes(body, "content").Array() {
				if item.Get("type").String() == "draft_task" {
					return nil, fmt.Errorf("Seedance draft task references are not supported")
				}
			}
		} else {
			body, info, err = seedanceVideosBody(body, ark)
		}
		if err != nil {
			return nil, err
		}
		result.Model, result.BillingModel = info.Model, info.Model
		result.SeedanceVideosTariff, err = seedanceVideosTariff(account.GetMappedModel(info.Model))
		if err != nil {
			return nil, err
		}
		result.UpstreamModel = result.SeedanceVideosTariff.Model
		if isSeedanceDiscountModel(result.UpstreamModel) {
			body, err = configureSeedanceDiscountEstimate(body, nativeArk, result.SeedanceVideosTariff)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": err.Error()}})
				return nil, err
			}
		}
		if _, ok := result.SeedanceVideosTariff.Rates[info.Resolution]; !ok {
			return nil, fmt.Errorf("unsupported Seedance model resolution")
		}
		if maxDuration := result.SeedanceVideosTariff.maxDurationSeconds(); info.DurationSeconds > maxDuration {
			return nil, fmt.Errorf("this Seedance model supports at most %d seconds", maxDuration)
		}
		body, err = sjson.SetBytes(body, "model", result.UpstreamModel)
		if err != nil {
			return nil, err
		}
		method = http.MethodPost
	} else {
		if id == "" {
			return nil, fmt.Errorf("missing Seedance task ID")
		}
		if err = validateUpstreamPathSegment("Seedance task ID", id); err != nil {
			return nil, err
		}
		target += "/" + id
	}
	if nativeArk {
		upstreamEndpoint := endpoint
		if videosViaArk {
			upstreamEndpoint = SeedanceEndpointCreate
		}
		target, err = buildSeedanceURL(base, upstreamEndpoint, id)
		if err != nil {
			return nil, err
		}
		result.UpstreamEndpoint = "/api/v3/contents/generations/tasks"
	}
	var hold *SeedanceHold
	if create {
		hold, err = s.reserveSeedance(ctx, c, account, body, nativeArk, result)
		if err != nil {
			return nil, err
		}
	}
	if hold != nil && hold.Pending.Submission == "queued" {
		return s.launchStudioVideo(ctx, c, hold, account, target, body, result)
	}
	var frames []string
	if create && nativeArk {
		body, frames, err = s.stageSeedanceFrames(ctx, account, target, body, hold)
		if err != nil {
			admission, _ := ctx.Value(seedanceAdmissionKey{}).(seedanceAdmission)
			s.releaseSeedance(ctx, hold, admission.keys)
			c.JSON(422, gin.H{"error": gin.H{"type": "reference_image_error", "message": "首帧图片上传或审核未通过，请检查素材或使用已通过审核的素材编号。"}})
			return nil, err
		}
	}
	started := time.Now()
	resp, err := s.seedanceVideosRequest(ctx, account, method, target, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	responseBody, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		s.rejectSeedance(ctx, hold, resp.StatusCode)
		switch resp.StatusCode {
		case 400, 401, 403, 404, 413, 415, 422, 429:
			s.removeSeedanceImages(account, target, frames)
		}
		writeGrokMediaResponse(c, resp, responseBody, s.responseHeaderFilter)
		return nil, fmt.Errorf("Seedance Videos upstream status %d", resp.StatusCode)
	}
	if !gjson.ValidBytes(responseBody) {
		return nil, fmt.Errorf("invalid Seedance Videos response")
	}
	responseID := gjson.GetBytes(responseBody, "id").String()
	if responseID == "" || validateUpstreamPathSegment("Seedance task ID", responseID) != nil || (!create && responseID != id) {
		return nil, fmt.Errorf("invalid Seedance Videos response task ID")
	}
	result.ResponseHeaders = resp.Header.Clone()
	result.ResponseID = SeedanceTaskKey(responseID)
	status := gjson.GetBytes(responseBody, "status").String()
	result.SeedanceStatus = status
	if gjson.GetBytes(responseBody, "usage.total_tokens").Int() > 0 || gjson.GetBytes(responseBody, "usage.completion_tokens").Int() > 0 {
		switch status {
		case "failed", "expired", "canceled", "cancelled":
			result.SeedanceStatus = "usage_disputed"
		}
	}
	if hold != nil {
		if err = s.bindSeedance(ctx, hold, result.ResponseID); err != nil {
			return nil, err
		}
		result.SeedanceHoldID = hold.ID
	}
	if videosViaArk {
		// Ark creation returns an ID; keep the downstream Videos contract.
		responseBody, _ = json.Marshal(map[string]any{"id": responseID, "object": "video", "status": "queued", "model": videosInfo.Model, "seconds": videosInfo.DurationSeconds})
	}
	if create && result.SeedanceVideosTariff != nil && result.SeedanceVideosTariff.EstimatedUsage != nil {
		responseBody, _ = sjson.SetBytes(responseBody, "billing", seedanceDiscountBillingNotice(result.SeedanceVideosTariff.EstimatedUsage))
	}
	if !create && (status == "completed" || (nativeArk && status == "succeeded")) {
		result.UpstreamModel = seedanceNativeModel(gjson.GetBytes(responseBody, "model").String())
		if nativeArk {
			tariff, ok := ctx.Value(seedanceVideosTariffContextKey{}).(*SeedanceVideosTariff)
			if !ok || tariff == nil {
				return nil, fmt.Errorf("Seedance Ark billing snapshot unavailable")
			}
			// Ark may omit model or report a private upstream model ID. Use the
			// admitted native model frozen at creation, never the quota-like usage.
			result.UpstreamModel = tariff.Model
		}
		// This API is authenticated with the inference key; never depend on a
		// human login session or store the upstream dashboard password.
		var usageErr error
		if tariff, ok := ctx.Value(seedanceVideosTariffContextKey{}).(*SeedanceVideosTariff); ok && tariff != nil && tariff.EstimatedUsage != nil && isSeedanceDiscountModel(tariff.Model) {
			usage := *tariff.EstimatedUsage
			result.UpstreamModel = tariff.Model
			result.SeedanceVideosUsage = &usage
			responseBody, _ = sjson.SetBytes(responseBody, "usage.estimated", true)
			responseBody, _ = sjson.SetBytes(responseBody, "billing", seedanceDiscountBillingNotice(&usage))
		} else {
			var arkStatus []byte
			if nativeArk {
				arkStatus = responseBody
			}
			result.SeedanceVideosUsage, usageErr = s.seedanceVideosFinalUsage(ctx, account, base, id, result.UpstreamModel, arkStatus)
		}
		if usageErr != nil {
			c.Header("Retry-After", "5")
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"type": "usage_pending", "message": "Video completed; final token settlement is unavailable. Retry this task; do not resubmit generation."}})
			return nil, usageErr
		}
		result.Usage.OutputTokens = result.SeedanceVideosUsage.Tokens
		if tariff, ok := ctx.Value(seedanceVideosTariffContextKey{}).(*SeedanceVideosTariff); ok {
			if _, err = tariff.CostCNY(result.SeedanceVideosUsage); err != nil {
				return nil, err
			}
		}
		responseBody, _ = sjson.SetBytes(responseBody, "usage.completion_tokens", result.Usage.OutputTokens)
		responseBody, _ = sjson.SetBytes(responseBody, "usage.total_tokens", result.Usage.OutputTokens)
	}
	if content {
		if status != "completed" {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"type": "video_not_ready", "message": "Video is not completed"}})
			return nil, fmt.Errorf("Seedance video not completed")
		}
		mediaResp, err := s.seedanceVideosRequest(ctx, account, http.MethodGet, target+"/content", nil)
		if err != nil {
			return nil, err
		}
		defer mediaResp.Body.Close()
		if mediaResp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("Seedance video download status %d", mediaResp.StatusCode)
		}
		result.Duration = time.Since(started)
		c.Header("Cache-Control", "private, no-store")
		if err := writeGrokMediaContentResponse(c, mediaResp); err != nil {
			// Generation is already complete and billable even if the client
			// disconnects while downloading. Preserve the verified usage result.
			_ = c.Error(err)
		}
		return result, nil
	}
	if ark && !nativeArk {
		if create {
			responseBody, _ = json.Marshal(map[string]string{"id": responseID})
		} else {
			mapped := map[string]string{"queued": "queued", "in_progress": "running", "completed": "succeeded", "failed": "failed"}[status]
			if mapped == "" {
				return nil, fmt.Errorf("unknown Seedance Videos status")
			}
			responseBody, _ = sjson.SetBytes(responseBody, "status", mapped)
			if status == "completed" {
				responseBody, _ = sjson.SetBytes(responseBody, "content.video_url", "/api/v3/contents/generations/tasks/"+id+"/content")
			}
		}
	}
	result.Duration = time.Since(started)
	c.Header("Cache-Control", "private, no-store")
	writeGrokMediaResponse(c, resp, responseBody, s.responseHeaderFilter)
	return result, nil
}
