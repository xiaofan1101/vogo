package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CancelReq 取消创建租户请求：排队等待和创建失败的可以取消，正在创建的不能。
type CancelReq struct {
	g.Meta `path:"/provision/cancel" method:"post" tags:"租户管理" summary:"取消创建租户"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// CancelRes 取消创建租户响应
type CancelRes struct{}
