// Package kms 对接各家云 KMS：平台用它加密、解开信封里的数据密钥，Agent 用它替租户解开租户自己提供的密文。
package kms

import (
	"fmt"
	"strings"
)

// Config 是一把 KMS 密钥的位置和访问方式。Auth 是显式访问凭据（只用于租户自带 KMS）；
// 平台主密钥用云厂商角色等默认凭据链，AuthMethod 为空或 default。
type Config struct {
	Provider   string
	KeyID      string
	Region     string
	Endpoint   string
	VaultURL   string
	KeyVersion string
	Algorithm  string
	AuthMethod string
	Auth       map[string]string
}

// ValidatePlatformConfig 校验平台主密钥的 KMS 配置：只用云厂商角色等默认凭据链，不接受显式访问凭据；
// 允许平台管理员填专属或内网 KMS 地址（必须是 https）。
func ValidatePlatformConfig(config Config) error {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	if method := strings.ToLower(strings.TrimSpace(config.AuthMethod)); method != "" && method != "default" {
		return fmt.Errorf("platform KMS must use the default credential chain")
	}
	if len(config.Auth) > 0 {
		return fmt.Errorf("platform KMS must not carry explicit credentials")
	}
	if strings.TrimSpace(config.KeyID) == "" {
		return fmt.Errorf("KMS keyId is required")
	}
	if endpoint := strings.TrimSpace(config.Endpoint); endpoint != "" {
		if err := validateHTTPSURL(endpoint, "KMS endpoint"); err != nil {
			return err
		}
	}
	switch provider {
	case "aws":
		if strings.HasPrefix(config.KeyID, "arn:") {
			return nil
		}
		return validateKMSRegion("AWS KMS", config.Region)
	case "gcp":
		if !strings.HasPrefix(config.KeyID, "projects/") {
			return fmt.Errorf("Google Cloud KMS keyId must be the CryptoKey resource name")
		}
		return nil
	case "azure":
		if strings.TrimSpace(config.KeyVersion) == "" {
			return fmt.Errorf("Azure Key Vault key version is required")
		}
		return validateAzureVaultURL(config.VaultURL)
	case "alibaba":
		return validateKMSRegion("Alibaba Cloud KMS", config.Region)
	case "tencent":
		return validateKMSRegion("Tencent Cloud KMS", config.Region)
	case "huawei":
		return validateKMSRegion("Huawei Cloud KMS", config.Region)
	default:
		return fmt.Errorf("unsupported KMS provider %q", config.Provider)
	}
}

// AWSRegionFromARN 从 AWS KMS 密钥 ARN（arn:aws:kms:<region>:<account>:key/<id>）取出区域；不是 ARN 返回空。
func AWSRegionFromARN(keyID string) string {
	parts := strings.Split(keyID, ":")
	if len(parts) < 6 || parts[0] != "arn" || parts[2] != "kms" {
		return ""
	}
	return parts[3]
}
