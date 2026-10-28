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

		encrypted, err := encryptPaymentConfigValue("secret-value", key, "payment.alipay.privateKey")
		gt.AssertNil(err)
		gt.AssertNE(encrypted, "secret-value")
		gt.Assert(strings.HasPrefix(encrypted, paymentConfigEncryptedPrefix), true)

		plain, err := decryptPaymentConfigValue(encrypted, key, "payment.alipay.privateKey")
		gt.AssertNil(err)
		gt.Assert(plain, "secret-value")
	})
}

// 密文绑定所属的配置项：拷贝到其他配置项的密文无法解密。
func TestPaymentConfigCiphertextIsBoundToItsConfigKey(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		key := "12345678901234567890123456789012"
		encrypted, err := encryptPaymentConfigValue("secret-value", key, "payment.alipay.privateKey")
		gt.AssertNil(err)

		_, err = decryptPaymentConfigValue(encrypted, key, "payment.wechat_pay.apiV3Key")
		gt.AssertNE(err, nil)
	})
}

func TestPaymentConfigAesEncryptRequiresKey(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		_, err := encryptPaymentConfigValue("secret-value", "", "payment.alipay.privateKey")
		gt.AssertNE(err, nil)

		_, err = encryptPaymentConfigValue("secret-value", "short", "payment.alipay.privateKey")
		gt.AssertNE(err, nil)
	})
}

// 生产环境不能使用仓库配置文件里的默认密钥，否则拿到数据库备份就能解出支付私钥。
func TestPaymentConfigKeyRejectsTheRepositoryDefaultInProduction(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		_, err := paymentConfigKeyForMode("product", "12345678901234567890123456789012")
		gt.AssertNE(err, nil)
		_, err = paymentConfigKeyForMode("product", "")
		gt.AssertNE(err, nil)
		key, err := paymentConfigKeyForMode("product", "abcdefghijklmnopqrstuvwxyz012345")
		gt.AssertNil(err)
		gt.Assert(key, "abcdefghijklmnopqrstuvwxyz012345")
		_, err = paymentConfigKeyForMode("develop", "12345678901234567890123456789012")
		gt.AssertNil(err)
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
