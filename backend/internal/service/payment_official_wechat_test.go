package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

func TestOfficialWechatSeparateCheckout(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	settings := &paymentConfigSettingRepoStub{values: map[string]string{}}
	cfg := &PaymentConfigService{entClient: client, settingRepo: settings}
	lb := newVisibleMethodLoadBalancer(payment.NewDefaultLoadBalancer(client, nil), cfg)
	add := func(provider, method, config, limits string) int64 {
		inst, err := client.PaymentProviderInstance.Create().SetProviderKey(provider).SetName(provider).SetConfig(config).SetSupportedTypes(method).SetLimits(limits).SetEnabled(true).Save(ctx)
		require.NoError(t, err)
		return inst.ID
	}
	add(payment.TypeEasyPay, payment.TypeWxpay, `{"cidWxpay":"28548"}`, `{"wxpay":{"singleMin":5}}`)
	official := payment.TypeWxpayOfficial
	_, err := lb.SelectInstance(ctx, "", official, payment.DefaultLoadBalanceStrategy, 10)
	require.Error(t, err)
	id := add(payment.TypeWxpay, official, `{"appId":"test-mp"}`, `{"wxpay_official":{"singleMin":2}}`)
	limits, err := cfg.GetAvailableMethodLimits(ctx)
	require.NoError(t, err)
	require.Equal(t, 5.0, limits.Methods[payment.TypeWxpay].SingleMin)
	require.Equal(t, 2.0, limits.Methods[official].SingleMin)
	for _, method := range []string{payment.TypeWxpay, NormalizeVisibleMethod(payment.TypeWxpayDirect)} {
		sel, err := lb.SelectInstance(ctx, "", method, payment.DefaultLoadBalanceStrategy, 10)
		require.NoError(t, err)
		require.Equal(t, payment.TypeEasyPay, sel.ProviderKey)
		require.Equal(t, "28548", sel.Config["cidWxpay"])
	}
	assertCheckout := func(mobile, wechat, visible bool, minimum float64) {
		t.Helper()
		result, err := cfg.GetCheckoutMethodLimits(ctx, mobile, wechat)
		require.NoError(t, err)
		_, ok := result.Methods[official]
		require.Equal(t, visible, ok)
		require.Contains(t, result.Methods, payment.TypeWxpay)
		require.Equal(t, minimum, result.GlobalMin)
	}
	assertCheckout(false, false, true, 2)
	assertCheckout(true, false, false, 5)
	assertCheckout(true, true, false, 5)
	assertCheckout(false, true, false, 5)
	svc := &PaymentService{configService: cfg, loadBalancer: lb}
	for _, req := range []CreateOrderRequest{
		{IsMobile: true}, {IsMobile: true, IsWeChatBrowser: true}, {IsWeChatBrowser: true}, {OpenID: "test-openid"},
	} {
		req.PaymentType = official
		_, err = svc.selectCreateOrderInstance(ctx, req, &PaymentConfig{}, 10)
		require.Error(t, err)
		req.PaymentType = payment.TypeWxpay
		gateway, err := svc.selectCreateOrderInstance(ctx, req, &PaymentConfig{}, 10)
		require.NoError(t, err)
		require.Equal(t, payment.TypeEasyPay, gateway.ProviderKey)
		require.Equal(t, "28548", gateway.Config["cidWxpay"])
	}
	selected, err := svc.selectCreateOrderInstance(ctx, CreateOrderRequest{PaymentType: official}, &PaymentConfig{}, 10)
	require.NoError(t, err)
	require.Equal(t, payment.TypeWxpay, selected.ProviderKey)
	require.Equal(t, official, selected.SupportedTypes)
	require.NoError(t, client.PaymentProviderInstance.UpdateOneID(id).SetEnabled(false).Exec(ctx))
	limits, err = cfg.GetAvailableMethodLimits(ctx)
	require.NoError(t, err)
	require.NotContains(t, limits.Methods, official)
	require.Contains(t, limits.Methods, payment.TypeWxpay)
	add(payment.TypeWxpay, "", `{}`, ``)
	_, err = lb.SelectInstance(ctx, "", official, payment.DefaultLoadBalanceStrategy, 10)
	require.Error(t, err)
	require.Error(t, validateProviderRequest(payment.TypeEasyPay, "other", official))
	require.Error(t, validateProviderRequest(payment.TypeWxpay, "mixed", "wxpay,"+official))
}

func TestOfficialWechatV2Config(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	svc := &PaymentConfigService{entClient: client, encryptionKey: []byte("0123456789abcdef0123456789abcdef")}
	req := CreateProviderInstanceRequest{ProviderKey: "wxpay", Name: "Native", SupportedTypes: []string{"wxpay"}, Enabled: true, Config: map[string]string{"apiVersion": "v2", "appId": "ww-test", "mchId": "merchant", "notifyUrl": "https://example.org/notify", "apiV2Key": "0123456789abcdef0123456789abcdef"}}
	_, err := svc.CreateProviderInstance(ctx, req)
	require.Error(t, err)
	req.SupportedTypes = []string{payment.TypeWxpayOfficial}
	inst, err := svc.CreateProviderInstance(ctx, req)
	require.NoError(t, err)
	list, err := svc.ListProviderInstancesWithConfig(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotContains(t, list[0].Config, "apiV2Key")
	require.Equal(t, "v2", list[0].Config["apiVersion"])
	yes := true
	_, err = svc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{RefundEnabled: &yes})
	require.Error(t, err)
	_, err = svc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{Config: map[string]string{"apiV2Key": ""}})
	require.NoError(t, err)
	_, err = svc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{Config: map[string]string{"apiVersion": "v3"}})
	require.ErrorContains(t, err, "new instance")
}

func TestOfficialWechatRejectsOneFenShortAndIgnoresDuplicate(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	order := createPaymentFulfillmentSubscriptionOrder(t, ctx, client, OrderStatusPending, time.Now())
	order, err := client.PaymentOrder.UpdateOneID(order.ID).SetPaymentType(payment.TypeWxpayOfficial).SetProviderKey(payment.TypeWxpay).SetPayAmount(1.01).Save(ctx)
	require.NoError(t, err)
	svc := &PaymentService{entClient: client}
	n := &payment.PaymentNotification{TradeNo: "wx-paid", OrderID: order.OutTradeNo, Amount: 1, Status: payment.NotificationStatusSuccess}
	require.ErrorContains(t, svc.HandlePaymentNotification(ctx, n, payment.TypeWxpay), "amount mismatch")
	require.Equal(t, OrderStatusPending, client.PaymentOrder.GetX(ctx, order.ID).Status)
	client.PaymentOrder.UpdateOneID(order.ID).SetStatus(OrderStatusCompleted).SetPaymentTradeNo(n.TradeNo).ExecX(ctx)
	n.Amount = order.PayAmount
	require.NoError(t, svc.HandlePaymentNotification(ctx, n, payment.TypeWxpay))
	require.NoError(t, svc.HandlePaymentNotification(ctx, n, payment.TypeWxpay))
	require.Equal(t, OrderStatusCompleted, client.PaymentOrder.GetX(ctx, order.ID).Status)
}
