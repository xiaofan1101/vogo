package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// 生成表最多 128 列，除去主键、租户和审计列后，区间各占两个键，另有创建时间、更多筛选、选中 ID。
// 预览和创建使用同一上限，服务层继续按导出类型校验允许的字段及取值。
type PreviewReq struct {
	g.Meta     `path:"/preview" method:"post" tags:"导出任务" summary:"预检导出权限和数据量"`
	ExportType string         `json:"exportType" v:"required|max-length:64#export.type_required|export.type_too_long"`
	Query      map[string]any `json:"query" v:"max-length:256#export.query_too_many"`
}

type PreviewRes struct {
	Total           int  `json:"total"`
	ConfirmRequired bool `json:"confirmRequired"`
}
