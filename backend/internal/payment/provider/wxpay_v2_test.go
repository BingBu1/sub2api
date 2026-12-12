//go:build unit

package provider

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type wxV2Transport func(*http.Request) (*http.Response, error)

func (t wxV2Transport) RoundTrip(req *http.Request) (*http.Response, error) { return t(req) }

func TestWxpayV2Native(t *testing.T) {
	ctx := context.Background()
	cfg := map[string]string{"apiVersion": "v2", "appId": "ww-test", "mchId": "merchant", "notifyUrl": "https://example.org/notify", "apiV2Key": strings.Repeat("x", 32)}
	p, err := CreateProvider(payment.TypeWxpay, "1", cfg)
	require.NoError(t, err)
	w := p.(*wxpayV2)
	cfg["apiV2Key"] = "short"
	_, err = CreateProvider(payment.TypeWxpay, "1", cfg)
	require.Error(t, err)
	var path string
	signed := func(f wxFields) string {
		f["appid"], f["mch_id"], f["nonce_str"] = "ww-test", "merchant", "random"
		f["return_code"], f["result_code"] = "SUCCESS", "SUCCESS"
		f["sign"] = w.sign(f, wxV2HMAC)
		return string(encodeWxXML(f))
	}
	paid := func() wxFields {
		return wxFields{"transaction_id": "wx-123", "trade_type": "NATIVE", "out_trade_no": "order1", "total_fee": "201", "fee_type": "CNY"}
	}
	query := paid()
	query["trade_state"] = "SUCCESS"
	w.client.Transport = wxV2Transport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "api.mch.weixin.qq.com", r.URL.Host)
		buf, e := io.ReadAll(r.Body)
		require.NoError(t, e)
		req, e := parseWxXML(string(buf))
		require.NoError(t, e)
		require.Equal(t, w.sign(req, wxV2HMAC), req["sign"])
		require.Equal(t, "order1", req["out_trade_no"])
		path = r.URL.Path
		resp := wxFields{}
		switch path {
		case "/pay/unifiedorder":
			require.Equal(t, "201", req["total_fee"])
			require.Equal(t, "order1", req["product_id"])
			require.Equal(t, "NATIVE", req["trade_type"])
			require.Equal(t, "20261213090000", req["time_expire"])
			require.Equal(t, "A & B", req["body"])
			require.Equal(t, cfg["notifyUrl"], req["notify_url"])
			resp["code_url"], resp["trade_type"] = "weixin://wxpay/bizpayurl?pr=sample", "NATIVE"
		case "/pay/orderquery":
			resp = query
		case "/pay/closeorder":
		default:
			t.Fatal(path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(signed(resp)))}, nil
	})
	req := payment.CreatePaymentRequest{PaymentType: payment.TypeWxpayOfficial, OrderID: "order1", Amount: "2.01", ClientIP: "192.0.2.1", Subject: "A & B", ExpiresAt: time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)}
	res, err := w.CreatePayment(ctx, req)
	require.NoError(t, err)
	require.Contains(t, res.QRCode, "weixin://wxpay/")
	req.IsMobile = true
	_, err = w.CreatePayment(ctx, req)
	require.Error(t, err)
	raw := signed(paid())
	n, err := w.VerifyNotification(ctx, raw, nil)
	require.NoError(t, err)
	require.Equal(t, 2.01, n.Amount)
	require.Equal(t, "merchant", n.Metadata["mchid"])
	require.NoError(t, w.ConfirmNotification(ctx, n))
	for k, v := range map[string]string{"out_trade_no": "another", "trade_state": "NOTPAY", "total_fee": "200", "transaction_id": "wrong"} {
		old := query[k]
		query[k] = v
		require.Error(t, w.ConfirmNotification(ctx, n))
		query[k] = old
	}
	for _, bad := range []string{strings.Replace(raw, "201", "200", 1), raw + raw, strings.Replace(raw, "</xml>", "<total_fee>201</total_fee></xml>", 1), "<!DOCTYPE xml>" + raw, strings.Replace(raw, "order1", "<x>order1</x>", 1)} {
		_, err = w.VerifyNotification(ctx, bad, nil)
		require.Error(t, err)
	}
	for k, v := range map[string]string{"appid": "another", "mch_id": "another", "trade_type": "JSAPI", "fee_type": "USD", "total_fee": "0", "result_code": "FAIL", "transaction_id": ""} {
		f := paid()
		signed(f)
		f[k] = v
		f["sign"] = w.sign(f, wxV2HMAC)
		_, err = w.VerifyNotification(ctx, string(encodeWxXML(f)), nil)
		require.Error(t, err, k)
	}
	require.NoError(t, w.CancelPayment(ctx, "order1"))
	require.Equal(t, "/pay/closeorder", path)
}
