package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta   `path:"/environments/status" method:"post" tags:"Agent 管理" summary:"平台启停运行环境"`
	TenantId string  `json:"tenantId" v:"required|max-length:32#agent.tenant_required|common.tenant_id_too_long"`
	Ids      []int64 `json:"ids" v:"required|max-length:100#agent.environment_required|common.batch_limit"`
	Enabled  bool    `json:"enabled"`
}

type StatusRes struct{}
