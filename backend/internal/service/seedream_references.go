package service

import (
	"fmt"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Studio accepts reference_image_urls. Seedream uses the ordered image field
// for local data URLs as well as hosted references. Do not submit both fields.
func seedreamUpstreamReferences(body []byte) ([]byte, error) {
	refs := gjson.GetBytes(body, "reference_image_urls")
	if !refs.Exists() {
		return body, nil
	}
	if !refs.IsArray() || len(refs.Array()) > 14 {
		return nil, fmt.Errorf("reference_image_urls must be an array of up to 14 images")
	}
	if gjson.GetBytes(body, "image").Exists() {
		return nil, fmt.Errorf("provide image or reference_image_urls, not both")
	}
	for i, ref := range refs.Array() {
		if ref.Type != gjson.String || ref.Str == "" {
			return nil, fmt.Errorf("invalid reference image %d", i+1)
		}
	}
	out, err := sjson.DeleteBytes(body, "reference_image_urls")
	if err != nil || len(refs.Array()) == 0 {
		return out, err
	}
	return sjson.SetRawBytes(out, "image", []byte(refs.Raw))
}
