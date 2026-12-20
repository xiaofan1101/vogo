package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CreateReq 创建本租户全量数据导出请求
type CreateReq struct {
	g.Meta `path:"/create" method:"post" tags:"数据导出" summary:"导出本租户全部数据" transaction:"service"`
}

// CreateRes 创建本租户全量数据导出响应
type CreateRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}
