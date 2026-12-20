package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/gateway-certificate" method:"get" tags:"Agent 管理" summary:"查询 Agent Gateway 服务端证书状态" transaction:"service"`
}

type StatusRes struct {
	GatewayCertificateStatus
}
