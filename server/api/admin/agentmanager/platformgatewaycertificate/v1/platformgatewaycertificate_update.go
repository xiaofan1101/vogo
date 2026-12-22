package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta         `path:"/gateway-certificate/update" method:"post" tags:"Agent 管理" summary:"修改 Agent Gateway 服务端证书" transaction:"service"`
	CertificatePem string `json:"certificatePem" v:"required|max-length:65536#agent.gateway_certificate_required|agent.gateway_certificate_too_large"`
	PrivateKeyPem  string `json:"privateKeyPem" v:"required|max-length:65536#agent.gateway_private_key_required|agent.gateway_private_key_too_large"`
}

type UpdateRes struct {
	GatewayCertificateStatus
}
