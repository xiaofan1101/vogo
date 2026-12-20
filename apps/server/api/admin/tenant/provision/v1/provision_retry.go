package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RetryReq 重试创建失败的租户请求
type RetryReq struct {
	g.Meta `path:"/provision/retry" method:"post" tags:"租户管理" summary:"重试创建失败的租户"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// RetryRes 重试创建失败的租户响应
type RetryRes struct{}
