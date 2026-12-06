package commerce

import (
	"context"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/security/envelope"
)

func TestPaymentConfigEncryptDecrypt(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		ctx := context.Background()
		encrypted, err := encryptPaymentConfigValue(ctx, "payment.alipay.privateKey", "secret-value")
		gt.AssertNil(err)
		gt.Assert(envelope.IsEnvelope(encrypted), true)

		plain, err := decryptPaymentConfigValue(ctx, "payment.alipay.privateKey", encrypted)
		gt.AssertNil(err)
		gt.Assert(plain, "secret-value")
	})
}

// 密文绑定所属的配置项：拷贝到其他配置项的密文无法解密。
func TestPaymentConfigCiphertextIsBoundToItsConfigKey(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		ctx := context.Background()
		encrypted, err := encryptPaymentConfigValue(ctx, "payment.alipay.privateKey", "secret-value")
		gt.AssertNil(err)

		_, err = decryptPaymentConfigValue(ctx, "payment.wechat_pay.apiV3Key", encrypted)
		gt.AssertNE(err, nil)
	})
}

// 未配置主密钥时保存支付配置返回「未配置加密主密钥」。
func TestPaymentConfigEncryptRequiresMasterKey(t *testing.T) {
	envelope.SetLoader(func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil })
	t.Cleanup(func() { envelope.SetLoader(nil) })
	gtest.C(t, func(gt *gtest.T) {
		_, err := encryptPaymentConfigValue(context.Background(), "payment.alipay.privateKey", "secret-value")
		gt.Assert(errors.Is(err, envelope.ErrMasterKeyMissing), true)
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
