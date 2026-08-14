package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type ConfigurationItem struct {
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
	UpdatedAt               string              `json:"updatedAt"`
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
	Key        string            `json:"key"`
	Provider   string            `json:"provider"`
	Value      string            `json:"value,omitempty"`
	Ciphertext string            `json:"ciphertext,omitempty"`
	KeyId      string            `json:"keyId,omitempty"`
	Region     string            `json:"region,omitempty"`
	Endpoint   string            `json:"endpoint,omitempty"`
	VaultUrl   string            `json:"vaultUrl,omitempty"`
	KeyVersion string            `json:"keyVersion,omitempty"`
	Algorithm  string            `json:"algorithm,omitempty"`
	AuthMethod string            `json:"authMethod,omitempty"`
	AuthConfig map[string]string `json:"authConfig,omitempty"`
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
	SecretSettings          []SecretSettingSaveInput `json:"secretSettings"`
	Enabled                 bool                     `json:"enabled"`
}
type ConfigurationSaveRes struct {
	Id int64 `json:"id,string"`
}

type ConfigurationEnrollmentTicketReq struct {
	g.Meta          `path:"/configurations/enrollment-ticket" method:"post" tags:"Agent 管理" summary:"签发一次性 Agent 接入票据"`
	Id              int64 `json:"id,string" v:"required#Agent 配置 ID 不能为空"`
	ValidityMinutes int   `json:"validityMinutes" d:"30" v:"min:1|max:43200#票据有效期不能少于 1 分钟|票据有效期不能超过 43200 分钟"`
}

type ConfigurationEnrollmentTicketRes struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}

type CertificateAuthorityItem struct {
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
	UpdatedAt            string `json:"updatedAt"`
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
	CertificatePem string `json:"certificatePem" v:"required#CA 证书不能为空"`
	PrivateKeyPem  string `json:"privateKeyPem"`
	Enabled        bool   `json:"enabled"`
}
type CertificateAuthoritySaveRes struct {
	Id int64 `json:"id,string"`
}

type CertificateAuthorityStatusReq struct {
	g.Meta  `path:"/certificate-authorities/status" method:"post" tags:"Agent 管理" summary:"启停 mTLS CA"`
	Id      int64 `json:"id,string" v:"required#CA ID 不能为空"`
	Enabled bool  `json:"enabled"`
}
type CertificateAuthorityStatusRes struct{}

type CertificateAuthorityDeleteReq struct {
	g.Meta `path:"/certificate-authorities/delete" method:"post" tags:"Agent 管理" summary:"删除 mTLS CA"`
	Id     int64 `json:"id,string" v:"required#CA ID 不能为空"`
}
type CertificateAuthorityDeleteRes struct{}
