package provider

import (
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/payment"
)

// CreateProvider creates a Provider from a provider key, instance ID and decrypted config.
func CreateProvider(providerKey string, instanceID string, config map[string]string) (payment.Provider, error) {
	switch providerKey {
	case payment.TypeBEpusdt:
		if config["mode"] == "embedded" {
			return NewEmbeddedBEpusdt(instanceID, config)
		}
		if config["mode"] != "" && config["mode"] != "external" {
			return nil, fmt.Errorf("invalid bepusdt mode")
		}
		return NewBEpusdt(instanceID, config)
	case payment.TypeEasyPay:
		return NewEasyPay(instanceID, config)
	case payment.TypeAlipay:
		return NewAlipay(instanceID, config)
	case payment.TypeWxpay:
		switch config["apiVersion"] {
		case "v2":
			return newWxpayV2(config)
		case "", "v3":
			return NewWxpay(instanceID, config)
		default:
			return nil, fmt.Errorf("unknown wxpay API version")
		}
	case payment.TypeStripe:
		return NewStripe(instanceID, config)
	case payment.TypeAirwallex:
		return NewAirwallex(instanceID, config)
	default:
		return nil, fmt.Errorf("unknown provider key: %s", providerKey)
	}
}
