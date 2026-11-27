package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type ConfigurationItem struct {
	AuditInfo
	Id                      int64               `json:"id,string"`
	RuntimeEnvironmentId    int64               `json:"environmentId,string"`
	EnvironmentCode         string              `json:"environmentCode"`
	EnvironmentName         string              `json:"environmentName"`
	AgentType               string              `json:"agentType"`
	CertificateAuthorityId  int64               `json:"certificateAuthorityId,string"`
	CertificateValidityDays int                 `json:"certificateValidityDays"`
	SecretSettings          []SecretSettingItem `json:"secretSettings"`
	Revision                int64               `json:"revision,string"`
	Status                  string              `json:"status"`
}

type SecretSettingItem struct {
	Key            string `json:"key"`
	Provider       string `json:"provider"`
	Ciphertext     string `json:"ciphertext,omitempty"`
	KeyId          string `json:"keyId,omitempty"`
	Region         string `json:"region,omitempty"`
	Endpoint       string `json:"endpoint,omitempty"`
	VaultUrl       string `json:"vaultUrl,omitempty"`
	KeyVersion     string `json:"keyVersion,omitempty"`
	Algorithm      string `json:"algorithm,omitempty"`
	AuthMethod     string `json:"authMethod,omitempty"`
	Configured     bool   `json:"configured"`
	AuthConfigured bool   `json:"authConfigured"`
}

type SecretSettingSaveInput struct {
	Key        string            `json:"key" v:"max-length:128#敏感配置键不能超过128个字符"`
	Provider   string            `json:"provider" v:"max-length:32#敏感配置来源不受支持"`
	Value      string            `json:"value,omitempty" v:"max-length:65536#敏感配置明文不能超过 64 KiB"`
	Ciphertext string            `json:"ciphertext,omitempty" v:"max-length:131072#云 KMS 密文不能超过 128 KiB"`
	KeyId      string            `json:"keyId,omitempty" v:"max-length:2048#KMS 密钥 ID 不能超过2048个字符"`
	Region     string            `json:"region,omitempty" v:"max-length:64#KMS 区域不能超过64个字符"`
	Endpoint   string            `json:"endpoint,omitempty" v:"max-length:2048#KMS 地址不能超过2048个字符"`
	VaultUrl   string            `json:"vaultUrl,omitempty" v:"max-length:2048#Key Vault 地址不能超过2048个字符"`
	KeyVersion string            `json:"keyVersion,omitempty" v:"max-length:128#KMS 密钥版本不能超过128个字符"`
	Algorithm  string            `json:"algorithm,omitempty" v:"max-length:64#KMS 算法不能超过64个字符"`
	AuthMethod string            `json:"authMethod,omitempty" v:"max-length:64#云认证方式不能超过64个字符"`
	AuthConfig map[string]string `json:"authConfig,omitempty" v:"max-length:64#云认证配置不能超过 64 个字段"`
}

type ConfigurationListReq struct {
	g.Meta `path:"/configurations" method:"get" tags:"Agent 管理" summary:"Agent 配置列表"`
	PageReq
	EnvironmentId int64  `json:"environmentId,string"`
	AgentType     string `json:"agentType" v:"in:task"`
	Status        string `json:"status" v:"in:disabled,enabled"`
}
type ConfigurationListRes struct {
	Items []ConfigurationItem `json:"items"`
	Total int                 `json:"total"`
}

type ConfigurationSaveReq struct {
	g.Meta                  `path:"/configurations/save" method:"post" tags:"Agent 管理" summary:"保存 Agent 配置"`
	Id                      int64                    `json:"id,string"`
	EnvironmentId           int64                    `json:"environmentId,string" v:"required#运行环境 ID 不能为空"`
	AgentType               string                   `json:"agentType" v:"required|in:task#Agent 类型不能为空|Agent 类型不合法"`
	CertificateAuthorityId  int64                    `json:"certificateAuthorityId,string" v:"required#客户端证书 CA 不能为空"`
	CertificateValidityDays int                      `json:"certificateValidityDays" d:"90" v:"min:1|max:3650#证书有效期不能少于 1 天|证书有效期不能超过 3650 天"`
	SecretSettingsMode      string                   `json:"secretSettingsMode" d:"preserve" v:"in:preserve,replace,clear#敏感配置保存模式无效"`
	SecretSettings          []SecretSettingSaveInput `json:"secretSettings" v:"max-length:64#Agent 敏感配置不能超过 64 项"`
	Enabled                 bool                     `json:"enabled"`
}
type ConfigurationSaveRes struct {
	Id int64 `json:"id,string"`
}

type ConfigurationStatusReq struct {
	g.Meta  `path:"/configurations/status" method:"post" tags:"Agent 管理" summary:"启停 Agent 配置"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#请选择 Agent 配置|单次批量操作最多支持100项"`
	Enabled bool    `json:"enabled"`
}

type ConfigurationStatusRes struct{}

type ConfigurationPackageReq struct {
	g.Meta          `path:"/configurations/package" method:"post" tags:"Agent 管理" summary:"下载租户 Agent 安装包" transaction:"service"`
	Id              int64  `json:"id,string" v:"required#Agent 配置 ID 不能为空"`
	OS              string `json:"os" v:"required|in:linux,windows,darwin#操作系统不能为空|操作系统不支持"`
	Arch            string `json:"arch" v:"required|in:amd64,arm64#CPU 架构不能为空|CPU 架构不支持"`
	Activation      string `json:"activation" d:"pending" v:"in:pending,ticket#激活方式无效"`
	ValidityMinutes int    `json:"validityMinutes" d:"30" v:"min:1|max:43200#票据有效期不能少于 1 分钟|票据有效期不能超过 43200 分钟"`
}

type ConfigurationPackageRes struct{}

type ConfigurationPackageReadinessReq struct {
	g.Meta `path:"/configurations/package-readiness" method:"get" tags:"Agent 管理" summary:"检查 Agent 安装包就绪状态" transaction:"service"`
	Id     int64 `json:"id,string" v:"required#Agent 配置 ID 不能为空"`
}

type PackageTarget struct {
	OS             string `json:"os"`
	Arch           string `json:"arch"`
	Available      bool   `json:"available"`
	Reason         string `json:"reason,omitempty"`
	FileName       string `json:"fileName,omitempty"`
	Version        string `json:"version,omitempty"`
	TemplateSHA256 string `json:"templateSha256,omitempty"`
}

type ConfigurationPackageReadinessRes struct {
	Ready   bool            `json:"ready"`
	Reasons []string        `json:"reasons"`
	Version string          `json:"version,omitempty"`
	Targets []PackageTarget `json:"targets"`
}

type ConfigurationSecretTestReq struct {
	g.Meta `path:"/configurations/secrets/test" method:"post" tags:"Agent 管理" summary:"测试已保存的 Agent 敏感配置" transaction:"service"`
	Id     int64  `json:"id,string" v:"required#Agent 配置 ID 不能为空"`
	Key    string `json:"key" v:"required|length:1,128#敏感配置键不能为空|敏感配置键不能超过 128 个字符"`
}

type ConfigurationSecretTestRes struct {
	Success  bool   `json:"success"`
	Provider string `json:"provider,omitempty"`
	TestedAt string `json:"testedAt"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
	TraceId  string `json:"traceId,omitempty"`
}

type CertificateAuthorityItem struct {
	AuditInfo
	Id                   int64  `json:"id,string"`
	EnvironmentId        int64  `json:"environmentId,string"`
	EnvironmentCode      string `json:"environmentCode"`
	EnvironmentName      string `json:"environmentName"`
	Name                 string `json:"name"`
	CertificatePem       string `json:"certificatePem"`
	Fingerprint          string `json:"fingerprint"`
	SerialNumber         string `json:"serialNumber"`
	NotBefore            string `json:"notBefore"`
	NotAfter             string `json:"notAfter"`
	Status               string `json:"status"`
	PrivateKeyConfigured bool   `json:"privateKeyConfigured"`
}

type CertificateAuthorityListReq struct {
	g.Meta `path:"/certificate-authorities" method:"get" tags:"Agent 管理" summary:"mTLS CA 列表"`
	PageReq
	EnvironmentId int64  `json:"environmentId,string"`
	Status        string `json:"status" v:"in:disabled,enabled,revoked"`
}
type CertificateAuthorityListRes struct {
	Items []CertificateAuthorityItem `json:"items"`
	Total int                        `json:"total"`
}

type CertificateAuthoritySaveReq struct {
	g.Meta         `path:"/certificate-authorities/save" method:"post" tags:"Agent 管理" summary:"保存 mTLS CA"`
	Id             int64  `json:"id,string"`
	EnvironmentId  int64  `json:"environmentId,string" v:"required#运行环境 ID 不能为空"`
	Name           string `json:"name" v:"required|length:1,128#CA 名称不能为空|CA 名称不能超过128个字符"`
	CertificatePem string `json:"certificatePem" v:"required|max-length:65536#CA 证书不能为空|CA 证书不能超过 64 KiB"`
	PrivateKeyPem  string `json:"privateKeyPem" v:"max-length:65536#CA 私钥不能超过 64 KiB"`
	Enabled        bool   `json:"enabled"`
}
type CertificateAuthoritySaveRes struct {
	Id int64 `json:"id,string"`
}

type CertificateAuthorityStatusReq struct {
	g.Meta  `path:"/certificate-authorities/status" method:"post" tags:"Agent 管理" summary:"启停 mTLS CA"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#请选择 CA|单次批量操作最多支持100项"`
	Enabled bool    `json:"enabled"`
}
type CertificateAuthorityStatusRes struct{}

type CertificateAuthorityDeleteReq struct {
	g.Meta `path:"/certificate-authorities/delete" method:"post" tags:"Agent 管理" summary:"删除 mTLS CA"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择 CA|单次批量操作最多支持100项"`
}
type CertificateAuthorityDeleteRes struct{}
