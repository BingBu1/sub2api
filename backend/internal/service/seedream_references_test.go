package service

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSeedreamReferenceOrderAndBytes(t *testing.T) {
	input := []byte(`{"prompt":"combine","reference_image_urls":["data:image/png;base64,AAE=","https://example.org/second.jpg"]}`)
	body, err := seedreamUpstreamReferences(input)
	require.NoError(t, err)
	require.JSONEq(t, `{"prompt":"combine","image":["data:image/png;base64,AAE=","https://example.org/second.jpg"]}`, string(body))
	direct, err := seedreamUpstreamReferences(body)
	require.NoError(t, err)
	require.Equal(t, body, direct)
	_, err = seedreamUpstreamReferences([]byte(`{"image":"first","reference_image_urls":["second"]}`))
	require.Error(t, err)
}
