package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DefaultReq 指定新上传使用的存储配置
type DefaultReq struct {
	g.Meta `path:"/default" method:"post" tags:"存储配置" summary:"设为默认存储配置" transaction:"service"`
	Id     int64 `json:"id" v:"required#storage.config_required"`
}

// DefaultRes 设为默认存储配置响应
type DefaultRes struct{}
