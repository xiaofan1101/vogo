package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 最近的存储迁移
type GetListReq struct {
	g.Meta `path:"/migrations" method:"get" tags:"存储配置" summary:"获取存储迁移进度"`
}

// GetListRes 存储迁移进度响应
type GetListRes struct {
	Items []Item `json:"items"`
}
