package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service/basispoints"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const seedreamTokenPrefix = "sr_"

// The provider's reference_image_urls accepts public image URLs. Reuse the
// validated, size-limited raster relay only for uploaded inline images.
func (s *OpenAIGatewayService) prepareSeedreamReferences(ctx context.Context, body []byte) ([]byte, error) {
	refs := gjson.GetBytes(body, "reference_image_urls")
	if !refs.Exists() {
		return body, nil
	}
	if !refs.IsArray() || len(refs.Array()) > 14 {
		return nil, fmt.Errorf("reference_image_urls must be an array of up to 14 images")
	}
	var parts []map[string]string
	var indices []int
	urls := make([]string, 0, len(refs.Array()))
	for i, ref := range refs.Array() {
		if ref.Type != gjson.String || ref.Str == "" {
			return nil, fmt.Errorf("invalid reference image %d", i+1)
		}
		urls = append(urls, ref.Str)
		if strings.HasPrefix(strings.ToLower(ref.Str), "data:") {
			parts = append(parts, map[string]string{"type": "input_image", "image_url": ref.Str})
			indices = append(indices, i)
		}
	}
	if len(indices) == 0 {
		return body, nil
	}
	relay, err := s.seedreamReferenceRelay(ctx)
	if err != nil {
		return nil, err
	}
	input, err := json.Marshal(map[string]any{"input": []any{map[string]any{"content": parts}}})
	if err != nil {
		return nil, err
	}
	output, err := relay.RewriteWithImageLimit(input, uuid.NewString(), 14)
	if err != nil {
		return nil, err
	}
	converted := gjson.GetBytes(output, "input.0.content").Array()
	if len(converted) != len(indices) {
		return nil, basispoints.ErrImageRelayStorage
	}
	for i, index := range indices {
		u := converted[i].Get("image_url").String()
		if !strings.HasPrefix(u, "https://") {
			return nil, basispoints.ErrImageRelayStorage
		}
		urls[index] = u
	}
	return sjson.SetBytes(body, "reference_image_urls", urls)
}

func (s *OpenAIGatewayService) seedreamReferenceRelay(ctx context.Context) (*basispoints.ImageRelay, error) {
	s.excelBPSImagesMu.Lock()
	defer s.excelBPSImagesMu.Unlock()
	if s.seedreamReferences != nil {
		return s.seedreamReferences, nil
	}
	var origin string
	if s.cfg != nil {
		origin = s.cfg.Server.FrontendURL
	}
	if s.settingService != nil && s.settingService.settingRepo != nil && s.settingService.cfg != nil {
		origin = s.settingService.GetFrontendURL(ctx)
	}
	if origin == "" {
		return nil, fmt.Errorf("configure the public frontend HTTPS URL for reference images: %w", basispoints.ErrImageRelayStorage)
	}
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "./data"
	}
	relay, err := basispoints.NewImageRelay(origin, filepath.Join(dir, "seedream-references"))
	if err != nil {
		return nil, fmt.Errorf("Seedream reference storage unavailable: %w", basispoints.ErrImageRelayStorage)
	}
	relay.SetURLDecorator(func(raw string) string {
		raw = strings.Replace(raw, basispoints.ImageRelayPath, basispoints.ImageRelayPath+seedreamTokenPrefix, 1)
		if s.settingService != nil && s.settingService.Serverless != nil {
			return s.settingService.Serverless.ImageOwnerURL(raw)
		}
		return raw
	})
	s.seedreamReferences = relay
	return relay, nil
}
