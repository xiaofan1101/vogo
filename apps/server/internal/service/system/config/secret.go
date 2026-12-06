package config

import (
	"context"

	"vogo/internal/security/envelope"
)

// 密文配置（KindSecret）用信封加密后存进 sys_config.value；
// 密文绑定租户和配置键，拷到其他租户或其他配置项无法解密。

// secretPurposePrefix 是密文配置的用途前缀，后接配置键。
const secretPurposePrefix = "sys_config:"

func init() {
	// 密文配置整列就是信封；同一列里支付渠道配置也是整列信封，Agent 网关证书则是 JSON、信封在其中某个值里，
	// 所以三处都按 JSON 登记（重新加密时整列是信封就按字符串处理），登记相同只算一次。
	envelope.RegisterField(envelope.Field{Table: "shared.sys_config", Column: "value", JSON: true})
}

func SecretPurpose(key string) string {
	return secretPurposePrefix + key
}

func encryptConfigSecret(ctx context.Context, tenant, key, value string) (string, error) {
	return envelope.EncryptText(ctx, tenant, 0, SecretPurpose(key), value)
}

func decryptConfigSecret(ctx context.Context, tenant, key, cipher string) (string, error) {
	return envelope.DecryptText(ctx, tenant, 0, SecretPurpose(key), cipher)
}
