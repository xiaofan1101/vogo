// Package kms 对接各家云 KMS：平台用它加密、解开信封里的数据密钥，Agent 用它替租户解开租户自己提供的密文。
package kms

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// Config 是平台主密钥所在的 KMS 密钥位置。访问凭据一律用 Server 所在云服务器的实例角色（各家实例元数据服务），
// 不填访问密钥，也不读环境变量和本机凭据文件。
type Config struct {
	Provider   string
	KeyID      string
	Region     string
	Endpoint   string
	VaultURL   string
	KeyVersion string
	Algorithm  string
}

// ValidatePlatformConfig 校验平台主密钥的 KMS 配置；允许平台管理员填专属或内网 KMS 地址（必须是 https）。
func ValidatePlatformConfig(config Config) error {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	if strings.TrimSpace(config.KeyID) == "" {
		return gerror.New("KMS keyId is required")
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
			return gerror.New("Google Cloud KMS keyId must be the CryptoKey resource name")
		}
		return nil
	case "azure":
		if strings.TrimSpace(config.KeyVersion) == "" {
			return gerror.New("Azure Key Vault key version is required")
		}
		return validateAzureVaultURL(config.VaultURL)
	case "alibaba":
		return validateKMSRegion("Alibaba Cloud KMS", config.Region)
	case "tencent":
		return validateKMSRegion("Tencent Cloud KMS", config.Region)
	case "huawei":
		return validateKMSRegion("Huawei Cloud KMS", config.Region)
	default:
		return gerror.Newf("unsupported KMS provider %q", config.Provider)
	}
}

// kmsRegionPattern 是云厂商 region 标识的格式：小写字母开头的 2 到 5 段、以连字符分隔，例如 cn-north-4、
// us-gov-west-1、cn-north-2-gov-1。部分 SDK 把 region 拼进请求域名，不能让它带上点号、斜杠或其他字符改写请求地址。
var kmsRegionPattern = regexp.MustCompile(`^[a-z]{2,}(-[a-z0-9]+){1,4}$`)

func validateKMSRegion(label, region string) error {
	if region == "" {
		return gerror.Newf("%s region is required", label)
	}
	if !kmsRegionPattern.MatchString(region) {
		return gerror.Newf("%s region must be a region identifier such as cn-north-4", label)
	}
	return nil
}

func validateHTTPSURL(value, name string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return gerror.Newf("%s must be an absolute HTTPS URL", name)
	}
	return nil
}
