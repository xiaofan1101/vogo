package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 删除从未被附件使用的存储配置
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"存储配置" summary:"删除存储配置"`
	Id     int64 `json:"id" v:"required#storage.config_required"`
}

// DeleteRes 删除存储配置响应
type DeleteRes struct{}
