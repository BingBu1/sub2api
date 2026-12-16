package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

var seedanceAssetID = regexp.MustCompile(`^asset-[a-zA-Z0-9_-]{1,128}$`)
var errSeedanceAsset = errors.New("reference image upload or review failed")

// The 91Token Ark adapter accepts remote URLs or active asset IDs, not data URLs.
func seedanceAssetEndpoint(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "91token.299551.com") || u.User != nil {
		return ""
	}
	return "https://" + u.Host + "/v1/assets"
}
func (s *OpenAIGatewayService) seedanceAssetCall(ctx context.Context, a *Account, method, target string, data []byte, contentType string) ([]byte, error) {
	req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), method, target, bytes.NewReader(data))
	if err != nil {
		return nil, errSeedanceAsset
	}
	a.ApplyHeaderOverrides(req.Header)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(a.GetCredential("api_key")))
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	proxy := ""
	if a.ProxyID != nil && a.Proxy != nil {
		proxy = a.Proxy.URL()
	}
	resp, err := s.httpUpstream.Do(req, proxy, a.ID, a.Concurrency)
	if err != nil {
		return nil, errSeedanceAsset
	}
	defer resp.Body.Close()
	if method == http.MethodDelete && resp.StatusCode == 404 {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errSeedanceAsset
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, errSeedanceAsset
	}
	return raw, nil
}
func seedanceAssetForm(src string) ([]byte, string, error) {
	head, b64, ok := strings.Cut(src, ",")
	ext := map[string]string{"data:image/png;base64": "png", "data:image/jpeg;base64": "jpg", "data:image/webp;base64": "webp", "data:image/gif;base64": "gif"}[strings.ToLower(head)]
	if !ok || ext == "" || len(b64) > 16<<20 {
		return nil, "", errSeedanceAsset
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || !strings.EqualFold(head, "data:"+http.DetectContentType(raw)+";base64") {
		return nil, "", errSeedanceAsset
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if err = form.WriteField("name", "video-frame"); err != nil {
		return nil, "", err
	}
	part, err := form.CreateFormFile("file", "frame."+ext)
	if err != nil {
		return nil, "", err
	}
	if _, err = part.Write(raw); err != nil {
		return nil, "", err
	}
	if err = form.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), form.FormDataContentType(), nil
}
func (s *OpenAIGatewayService) prepareSeedanceImages(ctx context.Context, a *Account, target string, body []byte) ([]byte, []string, error) {
	endpoint := seedanceAssetEndpoint(target)
	if endpoint == "" || !bytes.Contains(body, []byte("image_url")) {
		return body, nil, nil
	}
	var ids []string
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	for i, item := range gjson.GetBytes(body, "content").Array() {
		if item.Get("type").String() != "image_url" {
			continue
		}
		src := item.Get("image_url.url").String()
		if !strings.HasPrefix(strings.ToLower(src), "data:") {
			continue
		}
		if len(ids) >= 30 {
			return nil, ids, errSeedanceAsset
		}
		data, ct, err := seedanceAssetForm(src)
		if err != nil {
			return nil, ids, errSeedanceAsset
		}
		raw, err := s.seedanceAssetCall(ctx, a, http.MethodPost, endpoint, data, ct)
		if err != nil {
			return nil, ids, err
		}
		id := gjson.GetBytes(raw, "asset_id").String()
		if !seedanceAssetID.MatchString(id) {
			return nil, ids, errSeedanceAsset
		}
		ids = append(ids, id)
		for {
			if gjson.GetBytes(raw, "asset_id").String() != id {
				return nil, ids, errSeedanceAsset
			}
			status := strings.ToLower(gjson.GetBytes(raw, "status").String())
			if status == "active" {
				break
			}
			switch status {
			case "pending", "processing", "uploading", "reviewing", "queued":
			default:
				return nil, ids, errSeedanceAsset
			}
			select {
			case <-ctx.Done():
				return nil, ids, errSeedanceAsset
			case <-time.After(2 * time.Second):
			}
			raw, err = s.seedanceAssetCall(ctx, a, http.MethodGet, endpoint+"/"+id, nil, "")
			if err != nil {
				return nil, ids, err
			}
		}
		body, err = sjson.SetBytes(body, fmt.Sprintf("content.%d.image_url.url", i), "asset://"+id)
		if err != nil {
			return nil, ids, errSeedanceAsset
		}
	}
	return body, ids, nil
}
func (s *OpenAIGatewayService) removeSeedanceImages(a *Account, target string, ids []string) {
	endpoint := seedanceAssetEndpoint(target)
	if endpoint == "" || len(ids) == 0 {
		return
	}
	op, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	for _, id := range ids {
		if !seedanceAssetID.MatchString(id) {
			continue
		}
		if _, err := s.seedanceAssetCall(op, a, http.MethodDelete, endpoint+"/"+id, nil, ""); err != nil {
			slog.Warn("temporary Seedance frame cleanup failed", "account_id", a.ID)
		}
	}
}

type frameTracker interface {
	TrackSeedanceFrames(context.Context, string, []string) error
}

func (s *OpenAIGatewayService) stageSeedanceFrames(ctx context.Context, a *Account, target string, body []byte, h *SeedanceHold) ([]byte, []string, error) {
	if !strings.HasSuffix(target, "/contents/generations/tasks") {
		return body, nil, nil
	}
	rewritten, ids, err := s.prepareSeedanceImages(ctx, a, target, body)
	if err == nil && len(ids) > 0 && h != nil {
		tracker, ok := s.usageBillingRepo.(frameTracker)
		if !ok {
			err = errSeedanceAsset
		} else {
			err = tracker.TrackSeedanceFrames(ctx, h.ID, ids)
		}
	}
	if err != nil {
		s.removeSeedanceImages(a, target, ids)
		return nil, nil, errSeedanceAsset
	}
	return rewritten, ids, nil
}
