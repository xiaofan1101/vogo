package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type PlatformGatewayCertificateStatusReq struct {
	g.Meta `path:"/gateway-certificate" method:"get" tags:"Agent 管理" summary:"查询 Agent Gateway 服务端证书状态" transaction:"service"`
}

type GatewayCertificateStatus struct {
	Configured            bool   `json:"configured"`
	Ready                 bool   `json:"ready"`
	Running               bool   `json:"running"`
	Address               string `json:"address,omitempty"`
	Source                string `json:"source"`
	Reason                string `json:"reason,omitempty"`
	Fingerprint           string `json:"fingerprint,omitempty"`
	RootFingerprint       string `json:"rootFingerprint,omitempty"`
	ChainCertificateCount int    `json:"chainCertificateCount,omitempty"`
	ChainVerified         bool   `json:"chainVerified"`
	TrustStatus           string `json:"trustStatus,omitempty"`
	TrustRequirement      string `json:"trustRequirement,omitempty"`
	Subject               string `json:"subject,omitempty"`
	NotBefore             string `json:"notBefore,omitempty"`
	NotAfter              string `json:"notAfter,omitempty"`
	UpdatedAt             string `json:"updatedAt,omitempty"`
}

type PlatformGatewayCertificateStatusRes struct {
	GatewayCertificateStatus
}

type PlatformGatewayCertificateSaveReq struct {
	g.Meta         `path:"/gateway-certificate/save" method:"post" tags:"Agent 管理" summary:"保存 Agent Gateway 服务端证书" transaction:"service"`
	CertificatePem string `json:"certificatePem" v:"required|max-length:65536#agent.gateway_certificate_required|agent.gateway_certificate_too_large"`
	PrivateKeyPem  string `json:"privateKeyPem" v:"required|max-length:65536#agent.gateway_private_key_required|agent.gateway_private_key_too_large"`
}

type PlatformGatewayCertificateSaveRes struct {
	GatewayCertificateStatus
}
