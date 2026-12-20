package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta         `path:"/list" method:"get" tags:"已删除数据" summary:"查询指定业务的已删除数据" transaction:"service"`
	Resource       string `json:"resource" v:"required|max-length:64#recycle.resource_required|recycle.resource_invalid"`
	TargetTenantId string `json:"targetTenantId" v:"max-length:32#common.tenant_id_too_long" dc:"仅平台运行环境页可指定目标租户"`
	Keyword        string `json:"keyword" v:"max-length:200#recycle.keyword_too_long"`
	Page           int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize       int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

type GetListRes struct {
	Items    []Item `json:"items"`
	Total    int    `json:"total"`
	ViewMode string `json:"viewMode" dc:"平台统一的打开方式：inline 原位切换、right 右侧抽屉、bottom 底部抽屉"`
}
