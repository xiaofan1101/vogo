package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// TestConnectionReq 写入并删除探测文件，检查存储是否可用
type TestConnectionReq struct {
	g.Meta `path:"/test" method:"post" tags:"存储配置" summary:"测试存储连通性" transaction:"service"`
	Id     int64 `json:"id" v:"required#storage.config_required"`
}

// TestConnectionRes 测试存储连通性响应
type TestConnectionRes struct{}
