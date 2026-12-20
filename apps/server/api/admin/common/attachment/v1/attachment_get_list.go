package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 附件列表请求
type GetListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"文件管理" summary:"获取附件列表" transaction:"service"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Name          string `json:"name" v:"max-length:255#attachment.name_too_long"`
	Ext           string `json:"ext" v:"max-length:32#attachment.ext_too_long"`
	Driver        string `json:"driver" v:"max-length:32#attachment.driver_too_long"`
	// Uploader 按上传人用户名或姓名筛选；CreatedFrom、CreatedTo 按上传时间筛选。
	Uploader    string `json:"uploader" v:"max-length:64#attachment.uploader_too_long"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	ExactTotal  bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

// GetListRes 附件列表响应
type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
