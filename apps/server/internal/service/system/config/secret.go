package config

import (
	"context"

	"vogo/internal/security/jobpayload"
)

// 密文配置（KindSecret）用任务中心的配置根密钥加密后存进 sys_config.value，与平台存储配置的凭据相同；
// 密文绑定租户和配置键，拷到其他租户或其他配置项无法解密。

func secretPurpose(key string) string {
	return "sys_config:" + key
}

func encryptConfigSecret(ctx context.Context, tenant, key, value string) (string, error) {
	aesKey, err := jobpayload.Key(ctx)
	if err != nil {
		return "", err
	}
	return jobpayload.EncryptText(aesKey, tenant, 0, secretPurpose(key), value)
}

func decryptConfigSecret(ctx context.Context, tenant, key, cipher string) (string, error) {
	aesKey, err := jobpayload.Key(ctx)
	if err != nil {
		return "", err
	}
	plain, _, err := jobpayload.DecryptText(aesKey, tenant, 0, secretPurpose(key), cipher)
	return plain, err
}
