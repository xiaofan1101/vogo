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
	Key        string            `json:"key" v:"max-length:128#agent.secret_key_too_long"`
	Provider   string            `json:"provider" v:"max-length:32#agent.secret_provider_unsupported"`
	Value      string            `json:"value,omitempty" v:"max-length:65536#agent.secret_value_too_large"`
	Ciphertext string            `json:"ciphertext,omitempty" v:"max-length:131072#agent.kms_ciphertext_too_large"`
	KeyId      string            `json:"keyId,omitempty" v:"max-length:2048#agent.kms_key_id_too_long"`
	Region     string            `json:"region,omitempty" v:"max-length:64#agent.kms_region_too_long"`
	Endpoint   string            `json:"endpoint,omitempty" v:"max-length:2048#agent.kms_endpoint_too_long"`
	VaultUrl   string            `json:"vaultUrl,omitempty" v:"max-length:2048#agent.key_vault_url_too_long"`
	KeyVersion string            `json:"keyVersion,omitempty" v:"max-length:128#agent.kms_key_version_too_long"`
	Algorithm  string            `json:"algorithm,omitempty" v:"max-length:64#agent.kms_algorithm_too_long"`
	AuthMethod string            `json:"authMethod,omitempty" v:"max-length:64#agent.cloud_auth_method_too_long"`
	AuthConfig map[string]string `json:"authConfig,omitempty" v:"max-length:64#agent.cloud_auth_too_many_fields"`
}

type ConfigurationListReq struct {
	g.Meta `path:"/configurations" method:"get" tags:"Agent 管理" summary:"Agent 配置列表"`
	PageReq
	EnvironmentId int64  `json:"environmentId,string"`
	AgentType     string `json:"agentType" v:"in:task#agent.agent_type_invalid"`
	Status        string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
}
type ConfigurationListRes struct {
	Items []ConfigurationItem `json:"items"`
	Total int                 `json:"total"`
}

type ConfigurationSaveReq struct {
	g.Meta                  `path:"/configurations/save" method:"post" tags:"Agent 管理" summary:"保存 Agent 配置"`
	Id                      int64                    `json:"id,string"`
	EnvironmentId           int64                    `json:"environmentId,string" v:"required#agent.environment_id_required"`
	AgentType               string                   `json:"agentType" v:"required|in:task#agent.agent_type_required|agent.agent_type_invalid"`
	CertificateAuthorityId  int64                    `json:"certificateAuthorityId,string" v:"required#agent.client_ca_required"`
	CertificateValidityDays int                      `json:"certificateValidityDays" d:"90" v:"min:1|max:3650#agent.certificate_validity_too_short|agent.certificate_validity_too_long"`
	SecretSettingsMode      string                   `json:"secretSettingsMode" d:"preserve" v:"in:preserve,replace,clear#agent.secret_mode_invalid"`
	SecretSettings          []SecretSettingSaveInput `json:"secretSettings" v:"max-length:64#agent.secret_too_many"`
	Enabled                 bool                     `json:"enabled"`
}
type ConfigurationSaveRes struct {
	Id int64 `json:"id,string"`
}

type ConfigurationStatusReq struct {
	g.Meta  `path:"/configurations/status" method:"post" tags:"Agent 管理" summary:"启停 Agent 配置"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#agent.configuration_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type ConfigurationStatusRes struct{}

type ConfigurationPackageReq struct {
	g.Meta          `path:"/configurations/package" method:"post" tags:"Agent 管理" summary:"下载租户 Agent 安装包" transaction:"service"`
	Id              int64  `json:"id,string" v:"required#agent.configuration_id_required"`
	OS              string `json:"os" v:"required|in:linux,windows,darwin#agent.os_required|agent.os_unsupported"`
	Arch            string `json:"arch" v:"required|in:amd64,arm64#agent.arch_required|agent.arch_unsupported"`
	Activation      string `json:"activation" d:"pending" v:"in:pending,ticket#agent.activation_invalid"`
	ValidityMinutes int    `json:"validityMinutes" d:"30" v:"min:1|max:43200#agent.ticket_validity_too_short|agent.ticket_validity_too_long"`
}

type ConfigurationPackageRes struct{}

type ConfigurationPackageReadinessReq struct {
	g.Meta `path:"/configurations/package-readiness" method:"get" tags:"Agent 管理" summary:"检查 Agent 安装包就绪状态" transaction:"service"`
	Id     int64 `json:"id,string" v:"required#agent.configuration_id_required"`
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
	Id     int64  `json:"id,string" v:"required#agent.configuration_id_required"`
	Key    string `json:"key" v:"required|length:1,128#agent.secret_key_required|agent.secret_key_too_long"`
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
	Status        string `json:"status" v:"in:disabled,enabled,revoked#common.status_invalid"`
}
type CertificateAuthorityListRes struct {
	Items []CertificateAuthorityItem `json:"items"`
	Total int                        `json:"total"`
}

type CertificateAuthoritySaveReq struct {
	g.Meta         `path:"/certificate-authorities/save" method:"post" tags:"Agent 管理" summary:"保存 mTLS CA"`
	Id             int64  `json:"id,string"`
	EnvironmentId  int64  `json:"environmentId,string" v:"required#agent.environment_id_required"`
	Name           string `json:"name" v:"required|length:1,128#agent.ca_name_required|agent.ca_name_too_long"`
	CertificatePem string `json:"certificatePem" v:"required|max-length:65536#agent.ca_certificate_required|agent.ca_certificate_too_large"`
	PrivateKeyPem  string `json:"privateKeyPem" v:"max-length:65536#agent.ca_private_key_too_large"`
	Enabled        bool   `json:"enabled"`
}
type CertificateAuthoritySaveRes struct {
	Id int64 `json:"id,string"`
}

type CertificateAuthorityStatusReq struct {
	g.Meta  `path:"/certificate-authorities/status" method:"post" tags:"Agent 管理" summary:"启停 mTLS CA"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#agent.ca_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}
type CertificateAuthorityStatusRes struct{}

type CertificateAuthorityDeleteReq struct {
	g.Meta `path:"/certificate-authorities/delete" method:"post" tags:"Agent 管理" summary:"删除 mTLS CA"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#agent.ca_required|common.batch_limit"`
}
type CertificateAuthorityDeleteRes struct{}
