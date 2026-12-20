package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PurgeReq struct {
	g.Meta         `path:"/purge" method:"post" tags:"已删除数据" summary:"永久删除已删除数据及允许清理的关联" transaction:"service"`
	Resource       string   `json:"resource" v:"required|max-length:64#recycle.resource_required|recycle.resource_invalid"`
	TargetTenantId string   `json:"targetTenantId" v:"max-length:32#common.tenant_id_too_long" dc:"仅平台运行环境页可指定目标租户"`
	Ids            []string `json:"ids" v:"required|max-length:100|foreach|length:0,64#recycle.records_required|common.batch_limit||recycle.record_id_too_long"`
}

type PurgeRes struct{}
