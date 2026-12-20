package kms

import (
	"context"
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

type kmsDecryptor func(context.Context, Config, []byte) ([]byte, error)

const callTimeout = 30 * time.Second

var kmsDecryptors = map[string]kmsDecryptor{
	"aws":     decryptAWS,
	"gcp":     decryptGCP,
	"azure":   decryptAzure,
	"alibaba": decryptAlibaba,
	"tencent": decryptTencent,
	"huawei":  decryptHuawei,
}

func decryptKMSKey(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	decryptor, ok := kmsDecryptors[provider]
	if !ok {
		return nil, gerror.Newf("unsupported KMS provider %q", config.Provider)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	decryptCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	plaintext, err := decryptor(decryptCtx, config, ciphertext)
	if err != nil {
		return nil, gerror.Wrapf(err, "%s KMS decrypt failed", provider)
	}
	return plaintext, nil
}

// DecryptPlatform 只接受平台受信配置，使用运行身份，租户提交的密文仍走 Decrypt 的显式凭据校验。
func DecryptPlatform(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if err := ValidatePlatformConfig(config); err != nil {
		return nil, err
	}
	if len(ciphertext) == 0 {
		return nil, gerror.New("KMS ciphertext is required")
	}
	return decryptKMSKey(ctx, config, ciphertext)
}

// Decrypt 只接受租户自行提供的凭据，禁止使用平台运行身份。
func Decrypt(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if err := ValidateTenantConfig(config); err != nil {
		return nil, err
	}
	if len(ciphertext) == 0 {
		return nil, gerror.New("KMS ciphertext is required")
	}
	return decryptKMSKey(ctx, config, ciphertext)
}

func decodeProviderPlaintext(value string) ([]byte, error) {
	plaintext, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, gerror.New("KMS plaintext is not valid base64")
	}
	return plaintext, nil
}

func encodeProviderCiphertext(value []byte) string {
	return base64.StdEncoding.EncodeToString(value)
}

func stringPointer(value string) *string {
	return &value
}

func normalizedAuthMethod(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "default"
	}
	return value
}

func parsePositiveInt(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0
	}
	return parsed
}

func endpointHost(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" {
		return strings.TrimSpace(value)
	}
	return parsed.Host
}

type kmsEncryptor func(context.Context, Config, []byte) ([]byte, error)

var kmsEncryptors = map[string]kmsEncryptor{
	"aws":     encryptAWS,
	"gcp":     encryptGCP,
	"azure":   encryptAzure,
	"alibaba": encryptAlibaba,
	"tencent": encryptTencent,
	"huawei":  encryptHuawei,
}

// Encrypt 用 KMS 密钥加密一小段数据（如数据密钥），平台和租户分别用 DecryptPlatform 和 Decrypt 解封。
// 阿里云、腾讯云、华为云的接口收发文本：密文按 base64 解码后返回，Decrypt 时再编码回去；
// 华为云要求明文本身是文本，调用方应传 base64 等文本。
func Encrypt(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	encryptor, ok := kmsEncryptors[provider]
	if !ok {
		return nil, gerror.Newf("unsupported KMS provider %q", config.Provider)
	}
	if len(plaintext) == 0 {
		return nil, gerror.New("KMS plaintext is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ciphertext, err := encryptor(callCtx, config, plaintext)
	if err != nil {
		return nil, gerror.Wrapf(err, "%s KMS encrypt failed", provider)
	}
	if len(ciphertext) == 0 {
		return nil, gerror.Newf("%s KMS returned no ciphertext", provider)
	}
	return ciphertext, nil
}

// decodeProviderCiphertext 把文本接口返回的 base64 密文解成字节；编码回去必须和原文一致，否则 Decrypt 会解不开。
func decodeProviderCiphertext(value string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || encodeProviderCiphertext(raw) != value {
		return nil, gerror.New("KMS ciphertext is not canonical base64")
	}
	return raw, nil
}
