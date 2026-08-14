package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type NodeItem struct {
	Id                     int64             `json:"id,string"`
	EnvironmentId          int64             `json:"environmentId,string"`
	EnvironmentCode        string            `json:"environmentCode"`
	EnvironmentName        string            `json:"environmentName"`
	AgentType              string            `json:"agentType"`
	AgentId                string            `json:"agentId"`
	Name                   string            `json:"name"`
	Hostname               string            `json:"hostname"`
	Ip                     string            `json:"ip"`
	Version                string            `json:"version"`
	Os                     string            `json:"os"`
	Arch                   string            `json:"arch"`
	Labels                 map[string]string `json:"labels"`
	Capabilities           []string          `json:"capabilities"`
	TotalSlots             int               `json:"totalSlots"`
	AvailableSlots         int               `json:"availableSlots"`
	ConfigRevision         int64             `json:"configRevision,string"`
	Status                 string            `json:"status"`
	RegisteredAt           string            `json:"registeredAt"`
	LastSeenAt             string            `json:"lastSeenAt"`
	CredentialExpiresAt    string            `json:"credentialExpiresAt"`
	CertificateFingerprint string            `json:"certificateFingerprint"`
	UpdatedAt              string            `json:"updatedAt"`
}

type NodeListReq struct {
	g.Meta `path:"/nodes" method:"get" tags:"Agent 管理" summary:"Agent 节点列表"`
	PageReq
	Keyword       string `json:"keyword"`
	EnvironmentId int64  `json:"environmentId,string"`
	AgentType     string `json:"agentType" v:"in:task"`
	Status        string `json:"status" v:"in:pending,online,offline,draining,disabled,revoked"`
}
type NodeListRes struct {
	Items []NodeItem `json:"items"`
	Total int        `json:"total"`
}

type NodeCredentialReq struct {
	g.Meta        `path:"/nodes/credential" method:"post" tags:"Agent 管理" summary:"创建或轮换 Agent 凭证"`
	Id            int64  `json:"id,string"`
	EnvironmentId int64  `json:"environmentId,string"`
	AgentType     string `json:"agentType" v:"in:task"`
	AgentId       string `json:"agentId"`
	Name          string `json:"name"`
	ExpiresAt     string `json:"expiresAt"`
}
type NodeCredentialRes struct {
	Id        int64  `json:"id,string"`
	TokenId   string `json:"tokenId"`
	Token     string `json:"token"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}

type NodeStatusReq struct {
	g.Meta  `path:"/nodes/status" method:"post" tags:"Agent 管理" summary:"启停 Agent 节点"`
	Id      int64 `json:"id,string" v:"required#Agent 节点 ID 不能为空"`
	Enabled bool  `json:"enabled"`
}
type NodeStatusRes struct{}
type NodeDrainReq struct {
	g.Meta   `path:"/nodes/drain" method:"post" tags:"Agent 管理" summary:"排空或恢复 Agent 节点"`
	Id       int64 `json:"id,string" v:"required#Agent 节点 ID 不能为空"`
	Draining bool  `json:"draining"`
}
type NodeDrainRes struct{}
type NodeDeleteReq struct {
	g.Meta `path:"/nodes/delete" method:"post" tags:"Agent 管理" summary:"删除 Agent 节点"`
	Id     int64 `json:"id,string" v:"required#Agent 节点 ID 不能为空"`
}
type NodeDeleteRes struct{}

type NodeCertificateIssueReq struct {
	g.Meta                 `path:"/nodes/certificates/issue" method:"post" tags:"Agent 管理" summary:"签发 Agent mTLS 证书"`
	NodeId                 int64 `json:"nodeId,string" v:"required#Agent 节点 ID 不能为空"`
	CertificateAuthorityId int64 `json:"certificateAuthorityId,string" v:"required#CA ID 不能为空"`
	ValidityDays           int   `json:"validityDays" d:"90" v:"min:1|max:825"`
}
type NodeCertificateIssueRes struct {
	CertificateId  int64  `json:"certificateId,string"`
	CertificatePem string `json:"certificatePem"`
	PrivateKeyPem  string `json:"privateKeyPem"`
	Fingerprint    string `json:"fingerprint"`
	SerialNumber   string `json:"serialNumber"`
	NotAfter       string `json:"notAfter"`
}

type NodeCertificateRevokeReq struct {
	g.Meta        `path:"/nodes/certificates/revoke" method:"post" tags:"Agent 管理" summary:"吊销 Agent mTLS 证书"`
	CertificateId int64 `json:"certificateId,string" v:"required#Agent 证书 ID 不能为空"`
}
type NodeCertificateRevokeRes struct{}
