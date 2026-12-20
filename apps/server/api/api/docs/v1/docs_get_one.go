package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta   `path:"/docs/detail" method:"get" tags:"文档中心" summary:"获取公开文档详情"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Slug     string `json:"slug" v:"required|max-length:200#docs.slug_required|docs.slug_too_long"`
}

// GetOneRes 是文档详情；CategoryPath 是从顶层到文档所在分类的分类链（含文档所在分类），门户按它逐层展开目录。
// 所在分类自己或上级停用的文档按文档不存在返回；只有分类层数超过上限（32 层）时链为空。
type GetOneRes struct {
	Item         DocumentItem           `json:"item"`
	CategoryPath []DocumentCategoryItem `json:"categoryPath"`
}
