package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type ConfigurationItem struct {
	AuditInfo
	Id                      int64  `json:"id,string"`
	RuntimeEnvironmentId    int64  `json:"environmentId,string"`
	EnvironmentCode         string `json:"environmentCode"`
	EnvironmentName         string `json:"environmentName"`
	AgentType               string `json:"agentType"`
	CertificateAuthorityId  int64  `json:"certificateAuthorityId,string"`
	CertificateValidityDays int    `json:"certificateValidityDays"`
	Revision                int64  `json:"revision,string"`
	Status                  string `json:"status"`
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
	Id                      int64  `json:"id,string"`
	EnvironmentId           int64  `json:"environmentId,string" v:"required#agent.environment_id_required"`
	AgentType               string `json:"agentType" v:"required|in:task#agent.agent_type_required|agent.agent_type_invalid"`
	CertificateAuthorityId  int64  `json:"certificateAuthorityId,string" v:"required#agent.client_ca_required"`
	CertificateValidityDays int    `json:"certificateValidityDays" d:"90" v:"min:1|max:3650#agent.certificate_validity_too_short|agent.certificate_validity_too_long"`
	Enabled                 bool   `json:"enabled"`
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
	g.Meta        `path:"/certificate-authorities" method:"get" tags:"Agent 管理" summary:"mTLS CA 列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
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
