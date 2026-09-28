package commerce

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/testutil/sourcecheck"
)

func TestPaymentConfigAesEncryptDecrypt(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		key := "12345678901234567890123456789012"

		encrypted, err := encryptPaymentConfigValue("secret-value", key)
		gt.AssertNil(err)
		gt.AssertNE(encrypted, "secret-value")
		gt.Assert(strings.HasPrefix(encrypted, paymentConfigEncryptedPrefix), true)

		plain, err := decryptPaymentConfigValue(encrypted, key)
		gt.AssertNil(err)
		gt.Assert(plain, "secret-value")
	})
}

func TestPaymentConfigAesEncryptRequiresKey(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		_, err := encryptPaymentConfigValue("secret-value", "")
		gt.AssertNE(err, nil)

		_, err = encryptPaymentConfigValue("secret-value", "short")
		gt.AssertNE(err, nil)
	})
}

func TestPaymentProviderConfigItemMasksSecrets(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		item := buildPaymentProviderConfigItem(paymentProviderConfig{
			Code:               "wechat_pay",
			Name:               "微信支付",
			Enabled:            true,
			ManualConfirm:      false,
			MchId:              "1900000001",
			MerchantSerialNo:   "SERIAL_NO",
			MerchantPrivateKey: "private-key",
			ApiV3Key:           "api-v3-key",
			PlatformPublicKey:  "platform-public-key",
		})

		gt.Assert(item.Code, "wechat_pay")
		gt.Assert(item.Enabled, true)
		gt.Assert(item.MchId, "1900000001")
		gt.Assert(item.MerchantPrivateKeyConfigured, true)
		gt.Assert(item.ApiV3KeyConfigured, true)
		gt.Assert(item.PlatformPublicKeyConfigured, true)
	})
}

func TestPaymentConfigSaveWritesOnlyMetadataPlatformAudit(t *testing.T) {
	source, err := os.ReadFile("commerce_payment_config.go")
	if err != nil {
		t.Fatal(err)
	}
	save := sourcecheck.MethodBody(t, string(source), "PaymentConfigSave")
	for _, expected := range []string{"Audit().RecordPlatform", "paymentConfigAuditSummary(req.Enabled, req.ManualConfirm)"} {
		if !strings.Contains(save, expected) {
			t.Fatalf("payment config save must write a metadata-only platform audit, missing %s", expected)
		}
	}

	summary := sourcecheck.FunctionBody(t, string(source), "paymentConfigAuditSummary")
	for _, expected := range []string{"enabled", "manualConfirm"} {
		if !strings.Contains(summary, expected) {
			t.Fatalf("payment config audit summary is missing %s", expected)
		}
	}
	for _, forbidden := range []string{"PrivateKey", "ApiV3Key", "CallbackSecret", "AppAuthToken", "MerchantPrivateKey", "req."} {
		if strings.Contains(summary, forbidden) {
			t.Fatalf("payment config audit summary must never contain %s", forbidden)
		}
	}
}
