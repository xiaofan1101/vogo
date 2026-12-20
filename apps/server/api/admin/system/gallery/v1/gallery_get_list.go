package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 图库图片列表；source 为 platform 时列出平台内置图片，租户只能查看
type GetListReq struct {
	g.Meta     `path:"/list" method:"get" tags:"图库管理" summary:"获取图库图片列表" transaction:"service"`
	Source     string `json:"source" v:"in:tenant,platform#gallery.source_invalid"`
	Name       string `json:"name" v:"max-length:64#gallery.name_too_long"`
	Status     int    `json:"status" v:"in:0,1,2#common.status_invalid"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

// GetListRes 图库图片列表响应
type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
