package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 数据已清除的租户列表请求。这些租户只能下载已有备份，可以用原租户号重新开通。按删除时间（删除前归档完成的时间）倒序。
type GetListReq struct {
	g.Meta   `path:"/purged/list" method:"get" tags:"租户管理" summary:"获取数据已清除的租户"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

// GetListRes 数据已清除的租户列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
