package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PreviewReq struct {
	g.Meta         `path:"/preview" method:"post" tags:"已删除数据" summary:"校验恢复或永久删除及关联影响" transaction:"service"`
	Resource       string   `json:"resource" v:"required|max-length:64#recycle.resource_required|recycle.resource_invalid"`
	TargetTenantId string   `json:"targetTenantId" v:"max-length:32#common.tenant_id_too_long" dc:"仅平台运行环境页可指定目标租户"`
	Ids            []string `json:"ids" v:"required|max-length:100|foreach|length:0,64#recycle.records_required|common.batch_limit||recycle.record_id_too_long"`
	Action         string   `json:"action" v:"required|in:restore,purge#recycle.action_required|recycle.action_unsupported"`
}

type PreviewRes struct {
	Deferred     bool `json:"deferred" dc:"附件对象由持久化队列清理，成功后移除记录"`
	Records      int  `json:"records"`
	RelatedCount int  `json:"relatedCount"`
}
