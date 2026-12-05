package system

import "github.com/gogf/gf/v2/frame/g"

type DeletedDataListReq struct {
	g.Meta         `path:"/list" method:"get" tags:"已删除数据" summary:"查询指定业务的已删除数据" transaction:"service"`
	Resource       string `json:"resource" v:"required|max-length:64#recycle.resource_required|recycle.resource_invalid"`
	TargetTenantId string `json:"targetTenantId" v:"max-length:32#common.tenant_id_too_long" dc:"仅平台运行环境页可指定目标租户"`
	Keyword        string `json:"keyword" v:"max-length:200#recycle.keyword_too_long"`
	Page           int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize       int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

type DeletedDataItem struct {
	Id                   string            `json:"id"`
	Values               map[string]string `json:"values"`
	DeletedAt            string            `json:"deletedAt"`
	DeletedBy            string            `json:"deletedBy"`
	RestoreBlockedReason string            `json:"restoreBlockedReason" dc:"missingDeletionBatch 表示记录缺少关联删除批次"`
	PurgeBlockedReason   string            `json:"purgeBlockedReason" dc:"不能永久删除的业务原因码"`
}

type DeletedDataListRes struct {
	Items []DeletedDataItem `json:"items"`
	Total int               `json:"total"`
}

type DeletedDataPreviewReq struct {
	g.Meta         `path:"/preview" method:"post" tags:"已删除数据" summary:"校验恢复或永久删除及关联影响" transaction:"service"`
	Resource       string   `json:"resource" v:"required|max-length:64#recycle.resource_required|recycle.resource_invalid"`
	TargetTenantId string   `json:"targetTenantId" v:"max-length:32#common.tenant_id_too_long" dc:"仅平台运行环境页可指定目标租户"`
	Ids            []string `json:"ids" v:"required|max-length:100|foreach|length:0,64#recycle.records_required|common.batch_limit||recycle.record_id_too_long"`
	Action         string   `json:"action" v:"required|in:restore,purge#recycle.action_required|recycle.action_unsupported"`
}

type DeletedDataPreviewRes struct {
	Deferred     bool `json:"deferred" dc:"附件对象由持久化队列清理，成功后移除记录"`
	Records      int  `json:"records"`
	RelatedCount int  `json:"relatedCount"`
}

type DeletedDataRestoreReq struct {
	g.Meta         `path:"/restore" method:"post" tags:"已删除数据" summary:"恢复已删除数据及同批次关联" transaction:"service"`
	Resource       string   `json:"resource" v:"required|max-length:64#recycle.resource_required|recycle.resource_invalid"`
	TargetTenantId string   `json:"targetTenantId" v:"max-length:32#common.tenant_id_too_long" dc:"仅平台运行环境页可指定目标租户"`
	Ids            []string `json:"ids" v:"required|max-length:100|foreach|length:0,64#recycle.records_required|common.batch_limit||recycle.record_id_too_long"`
}

type DeletedDataRestoreRes struct{}

type DeletedDataPurgeReq struct {
	g.Meta         `path:"/purge" method:"post" tags:"已删除数据" summary:"永久删除已删除数据及允许清理的关联" transaction:"service"`
	Resource       string   `json:"resource" v:"required|max-length:64#recycle.resource_required|recycle.resource_invalid"`
	TargetTenantId string   `json:"targetTenantId" v:"max-length:32#common.tenant_id_too_long" dc:"仅平台运行环境页可指定目标租户"`
	Ids            []string `json:"ids" v:"required|max-length:100|foreach|length:0,64#recycle.records_required|common.batch_limit||recycle.record_id_too_long"`
}

type DeletedDataPurgeRes struct{}
