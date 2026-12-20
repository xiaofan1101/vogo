// Package kms 对接各家云 KMS：平台用它加密、解开信封里的数据密钥，Agent 用它替租户解开租户自己提供的密文。
package kms

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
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
		return gerror.New("platform KMS must use the default credential chain")
	}
	if len(config.Auth) > 0 {
		return gerror.New("platform KMS must not carry explicit credentials")
	}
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

func ValidateTenantConfig(config Config) error {
	provider := strings.ToLower(strings.TrimSpace(config.Provider))
	method := strings.ToLower(strings.TrimSpace(config.AuthMethod))
	if method == "" {
		method = "default"
	}
	config.Provider = provider
	config.AuthMethod = method
	if config.Auth == nil {
		config.Auth = map[string]string{}
	}
	if strings.TrimSpace(config.Endpoint) != "" {
		return gerror.New("tenant KMS custom endpoint is not allowed")
	}
	switch provider {
	case "aws":
		if err := validateKMSRegion("AWS KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"static": {Required: []string{"accessKeyId", "secretAccessKey"}, Optional: []string{"sessionToken"}},
		})
	case "gcp":
		if strings.TrimSpace(config.KeyID) == "" {
			return gerror.New("Google Cloud KMS keyId is required")
		}
		if err := validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"credentials_json": {Required: []string{"credentialsJson"}},
		}); err != nil {
			return err
		}
		return validateGCPServiceAccountCredentials(config.Auth["credentialsJson"])
	case "azure":
		if err := validateAzureVaultURL(config.VaultURL); err != nil {
			return err
		}
		if strings.TrimSpace(config.KeyID) == "" {
			return gerror.New("Azure Key Vault keyId is required")
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"client_secret": {
				Required: []string{"tenantId", "clientId", "clientSecret"},
			},
			"client_certificate": {
				Required: []string{"tenantId", "clientId", "certificatePem"}, Optional: []string{"certificatePassword"},
			},
		})
	case "alibaba":
		if err := validateKMSRegion("Alibaba Cloud KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"access_key": {Required: []string{"accessKeyId", "accessKeySecret"}},
			"sts":        {Required: []string{"accessKeyId", "accessKeySecret", "securityToken"}},
			"ram_role_arn": {
				Required: []string{"accessKeyId", "accessKeySecret", "roleArn"},
				Optional: []string{"roleSessionName", "externalId", "durationSeconds"},
			},
		})
	case "tencent":
		if err := validateKMSRegion("Tencent Cloud KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"static": {Required: []string{"secretId", "secretKey"}, Optional: []string{"token"}},
			"role_arn": {
				Required: []string{"secretId", "secretKey", "roleArn"},
				Optional: []string{"roleSessionName", "durationSeconds"},
			},
		})
	case "huawei":
		if err := validateKMSRegion("Huawei Cloud KMS", config.Region); err != nil {
			return err
		}
		return validateExplicitAuthFields(provider, method, config.Auth, map[string]kmsAuthFieldPolicy{
			"static": {
				Required: []string{"accessKey", "secretKey"}, Optional: []string{"securityToken", "projectId"},
			},
		})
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

type kmsAuthFieldPolicy struct {
	Required []string
	Optional []string
}

func validateExplicitAuthFields(provider, method string, auth map[string]string, methods map[string]kmsAuthFieldPolicy) error {
	policy, ok := methods[method]
	if !ok {
		return gerror.Newf("tenant %s KMS authentication method %q is not allowed", provider, method)
	}
	allowed := make(map[string]struct{}, len(policy.Required)+len(policy.Optional))
	for _, field := range append(append([]string(nil), policy.Required...), policy.Optional...) {
		allowed[field] = struct{}{}
	}
	for field := range auth {
		if _, exists := allowed[field]; !exists {
			return gerror.Newf("tenant %s KMS authentication field %q is not allowed", provider, field)
		}
	}
	for _, field := range policy.Required {
		if strings.TrimSpace(auth[field]) == "" {
			return gerror.Newf("%s KMS authentication field %s is required", provider, field)
		}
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
