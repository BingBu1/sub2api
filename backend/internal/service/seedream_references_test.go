package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSeedreamReferencesReachUpstreamAsOriginalImages(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	cfg := &config.Config{}
	cfg.Server.FrontendURL = "https://images.example"
	svc := &OpenAIGatewayService{cfg: cfg}
	t.Cleanup(func() { require.NoError(t, svc.CloseExcelBPSImages()) })
	var expected [][]byte
	var refs []string
	for _, col := range []color.RGBA{{R: 255, A: 255}, {B: 255, A: 255}} {
		img := image.NewRGBA(image.Rect(0, 0, 2, 2))
		img.Set(0, 0, col)
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, img))
		expected = append(expected, buf.Bytes())
		refs = append(refs, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(buf.Bytes()))
	}
	refs = append(refs, "https://provider.example/previous.png")
	raw, err := json.Marshal(map[string]any{"reference_image_urls": refs, "prompt": "combine"})
	require.NoError(t, err)
	body, err := svc.prepareSeedreamReferences(context.Background(), raw)
	require.NoError(t, err)
	urls := gjson.GetBytes(body, "reference_image_urls").Array()
	require.Len(t, urls, 3)
	router := gin.New()
	router.GET("/api/bps-images/:token", svc.ServeExcelBPSImage)
	for i, want := range expected {
		u, err := url.Parse(urls[i].String())
		require.NoError(t, err)
		require.Equal(t, "https://images.example", u.Scheme+"://"+u.Host)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, u.RequestURI(), nil))
		require.Equal(t, 200, w.Code)
		require.Equal(t, want, w.Body.Bytes())
		require.Equal(t, "image/png", w.Header().Get("Content-Type"))
	}
	require.Equal(t, refs[2], urls[2].String())
	require.False(t, strings.Contains(string(body), "base64"))
	_, err = svc.prepareSeedreamReferences(context.Background(), []byte(`{"reference_image_urls":["data:image/png;base64,AAAA"]}`))
	require.Error(t, err)
}
