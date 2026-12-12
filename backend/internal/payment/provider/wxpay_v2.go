package provider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const wxV2HMAC = "HMAC-SHA256"

var wxChinaTime = time.FixedZone("UTC+8", 8*3600)

// wxpayV2 is restricted to direct desktop Native orders. It does not use v3 certificates.
type wxpayV2 struct {
	appID, mchID, key, notifyURL string
	client                       *http.Client
}

func newWxpayV2(cfg map[string]string) (*wxpayV2, error) {
	for _, k := range []string{"appId", "mchId", "apiV2Key", "notifyUrl"} {
		if strings.TrimSpace(cfg[k]) == "" {
			return nil, infraerrors.BadRequest("WXPAY_CONFIG_MISSING_KEY", "missing_required_key").WithMetadata(map[string]string{"key": k})
		}
	}
	if len(cfg["apiV2Key"]) != 32 {
		return nil, infraerrors.BadRequest("WXPAY_CONFIG_INVALID_KEY_LENGTH", "invalid_key_length").WithMetadata(map[string]string{"key": "apiV2Key", "expected": "32", "actual": strconv.Itoa(len(cfg["apiV2Key"]))})
	}
	u, err := url.Parse(cfg["notifyUrl"])
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil, infraerrors.BadRequest("VALIDATION_ERROR", "wxpay v2 requires an HTTPS notification URL without parameters")
	}
	return &wxpayV2{appID: cfg["appId"], mchID: cfg["mchId"], key: cfg["apiV2Key"], notifyURL: cfg["notifyUrl"], client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (*wxpayV2) Name() string        { return "Wxpay Native v2" }
func (*wxpayV2) ProviderKey() string { return payment.TypeWxpay }
func (*wxpayV2) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{payment.TypeWxpayOfficial}
}
func (*wxpayV2) Refund(context.Context, payment.RefundRequest) (*payment.RefundResponse, error) {
	return nil, errors.New("wxpay v2 refunds are not configured")
}

type wxFields map[string]string

// Include all nonempty fields, including future extensions and coupon fields.
func (w *wxpayV2) sign(f wxFields, algorithm string) string {
	keys := make([]string, 0, len(f))
	for k, v := range f {
		if k != "sign" && v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k + "=" + f[k] + "&")
	}
	b.WriteString("key=" + w.key)
	data := []byte(b.String())
	if algorithm == "MD5" { // Compatibility with v2 notifications without sign_type.
		digest := md5.Sum(data)
		return strings.ToUpper(hex.EncodeToString(digest[:]))
	}
	mac := hmac.New(sha256.New, []byte(w.key))
	mac.Write(data)
	return strings.ToUpper(hex.EncodeToString(mac.Sum(nil)))
}

func encodeWxXML(f wxFields) []byte {
	var buf bytes.Buffer
	buf.WriteString("<xml>")
	for k, v := range f {
		buf.WriteString("<" + k + ">")
		xml.EscapeText(&buf, []byte(v))
		buf.WriteString("</" + k + ">")
	}
	buf.WriteString("</xml>")
	return buf.Bytes()
}

// V2 uses a single flat XML object. Reject ambiguous signed fields.
func parseWxXML(data string) (wxFields, error) {
	dec := xml.NewDecoder(strings.NewReader(data))
	f := wxFields{}
	depth := 0
	root := false
	var field string
	var value strings.Builder
	invalid := errors.New("invalid wxpay v2 XML")
	for {
		token, err := dec.Token()
		if err == io.EOF && root && depth == 0 {
			return f, nil
		}
		if err != nil {
			return nil, invalid
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Space != "" || len(t.Attr) != 0 {
				return nil, invalid
			}
			switch depth {
			case 0:
				if root || t.Name.Local != "xml" {
					return nil, invalid
				}
				root = true
			case 1:
				field = t.Name.Local
				if _, duplicate := f[field]; duplicate {
					return nil, invalid
				}
				value.Reset()
			default:
				return nil, invalid
			}
			depth++
		case xml.EndElement:
			if depth == 2 {
				f[field] = value.String()
			}
			depth--
		case xml.CharData:
			if depth == 2 {
				value.Write(t)
			} else if len(bytes.TrimSpace(t)) != 0 {
				return nil, invalid
			}
		case xml.ProcInst:
			if root || t.Target != "xml" {
				return nil, invalid
			}
		default:
			return nil, invalid
		}
	}
}

func (w *wxpayV2) verify(f wxFields, notification bool) error {
	algorithm := f["sign_type"]
	if algorithm == "" {
		algorithm = wxV2HMAC
		if notification && len(f["sign"]) == 32 {
			algorithm = "MD5"
		}
	}
	if (algorithm != wxV2HMAC && !(notification && algorithm == "MD5")) || !hmac.Equal([]byte(w.sign(f, algorithm)), []byte(f["sign"])) {
		return errors.New("wxpay v2 signature mismatch")
	}
	if f["appid"] != w.appID || f["mch_id"] != w.mchID || f["nonce_str"] == "" {
		return errors.New("invalid wxpay v2 merchant or nonce")
	}
	if f["return_code"] != "SUCCESS" || f["result_code"] != "SUCCESS" {
		return errors.New("wxpay v2 payment unsuccessful")
	}
	return nil
}
func (w *wxpayV2) call(ctx context.Context, action string, f wxFields) (wxFields, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	f["appid"], f["mch_id"] = w.appID, w.mchID
	f["nonce_str"], f["sign_type"] = hex.EncodeToString(nonce[:]), wxV2HMAC
	f["sign"] = w.sign(f, wxV2HMAC)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.mch.weixin.qq.com/pay/"+action, bytes.NewReader(encodeWxXML(f)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	resp, err := w.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("wxpay v2 %s: %w", action, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wxpay v2 %s HTTP %d", action, resp.StatusCode)
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return nil, errors.New("invalid wxpay v2 response")
	}
	result, err := parseWxXML(string(raw))
	if err != nil {
		return nil, err
	}
	if result["return_code"] != "SUCCESS" || result["result_code"] != "SUCCESS" {
		// A failure can be unsigned. Never use its data to change order state.
		return nil, fmt.Errorf("wxpay v2 %s rejected: %.48q %.100q %.100q", action, result["err_code"], result["return_msg"], result["err_code_des"])
	}
	if err := w.verify(result, false); err != nil {
		return nil, err
	}
	return result, nil
}

func (w *wxpayV2) CreatePayment(ctx context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if req.PaymentType != payment.TypeWxpayOfficial || req.IsMobile || req.OpenID != "" {
		return nil, errors.New("wxpay v2 supports desktop Native only")
	}
	fen, err := payment.YuanToFen(req.Amount)
	if err != nil || fen <= 0 || req.OrderID == "" || len(req.OrderID) > 32 || net.ParseIP(req.ClientIP) == nil || strings.TrimSpace(req.Subject) == "" {
		return nil, errors.New("invalid wxpay v2 order details")
	}
	f := wxFields{"out_trade_no": req.OrderID, "product_id": req.OrderID, "body": req.Subject, "total_fee": strconv.FormatInt(fen, 10), "fee_type": wxpayCurrency, "notify_url": w.notifyURL, "trade_type": "NATIVE", "spbill_create_ip": req.ClientIP}
	if !req.ExpiresAt.IsZero() {
		f["time_expire"] = req.ExpiresAt.In(wxChinaTime).Format("20060102150405")
	}
	result, err := w.call(ctx, "unifiedorder", f)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(result["code_url"])
	if result["trade_type"] != "NATIVE" || !strings.HasPrefix(code, "weixin://wxpay/") {
		return nil, errors.New("wxpay v2 missing or invalid Native code_url")
	}
	return &payment.CreatePaymentResponse{TradeNo: req.OrderID, QRCode: code}, nil
}

func wxV2Transaction(f wxFields, state string) (*payment.QueryOrderResponse, error) {
	if f["out_trade_no"] == "" || state == "" || (f["fee_type"] != "" && f["fee_type"] != wxpayCurrency) {
		return nil, errors.New("invalid wxpay v2 transaction")
	}
	fen, err := strconv.ParseInt(f["total_fee"], 10, 32)
	if state == wxpayTradeStateSuccess && (err != nil || fen <= 0 || f["trade_type"] != "NATIVE" || strings.TrimSpace(f["transaction_id"]) == "") {
		return nil, errors.New("incomplete wxpay v2 paid transaction")
	}
	res := &payment.QueryOrderResponse{Status: mapWxState(state), TradeNo: f["transaction_id"], Amount: payment.FenToYuan(fen), Metadata: map[string]string{wxpayMetadataAppID: f["appid"], wxpayMetadataMerchantID: f["mch_id"], wxpayMetadataCurrency: wxpayCurrency, wxpayMetadataTradeState: state}}
	if t, err := time.ParseInLocation("20060102150405", f["time_end"], wxChinaTime); err == nil {
		res.PaidAt = t.Format(time.RFC3339)
	}
	return res, nil
}

func (w *wxpayV2) QueryOrder(ctx context.Context, orderID string) (*payment.QueryOrderResponse, error) {
	f, err := w.call(ctx, "orderquery", wxFields{"out_trade_no": orderID})
	if err != nil {
		return nil, err
	}
	if f["out_trade_no"] != orderID {
		return nil, errors.New("wxpay v2 order mismatch")
	}
	return wxV2Transaction(f, f["trade_state"])
}
func (w *wxpayV2) CancelPayment(ctx context.Context, orderID string) error {
	_, err := w.call(ctx, "closeorder", wxFields{"out_trade_no": orderID})
	return err
}
func (w *wxpayV2) VerifyNotification(_ context.Context, raw string, _ map[string]string) (*payment.PaymentNotification, error) {
	f, err := parseWxXML(raw)
	if err != nil {
		return nil, err
	}
	if err := w.verify(f, true); err != nil {
		return nil, err
	}
	if state := f["trade_state"]; state != "" && state != wxpayTradeStateSuccess {
		return nil, errors.New("unexpected wxpay v2 notification state")
	}
	tx, err := wxV2Transaction(f, wxpayTradeStateSuccess)
	if err != nil {
		return nil, err
	}
	return &payment.PaymentNotification{OrderID: f["out_trade_no"], TradeNo: tx.TradeNo, Amount: tx.Amount, Status: payment.NotificationStatusSuccess, Metadata: tx.Metadata}, nil
}
func (w *wxpayV2) ConfirmNotification(ctx context.Context, n *payment.PaymentNotification) error {
	tx, err := w.QueryOrder(ctx, n.OrderID)
	if err != nil {
		return err
	}
	if tx.Status != payment.ProviderStatusPaid || tx.TradeNo != n.TradeNo || tx.Amount != n.Amount {
		return errors.New("wxpay v2 notification does not match upstream order")
	}
	return nil
}

var _ payment.NotificationConfirmer = (*wxpayV2)(nil)
var _ payment.CancelableProvider = (*wxpayV2)(nil)
