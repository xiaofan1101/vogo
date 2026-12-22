package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ExportReq 创建租户备份请求
type ExportReq struct {
	g.Meta   `path:"/export" method:"post" tags:"租户备份" summary:"创建租户备份" transaction:"service"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// ExportRes 创建租户备份响应
type ExportRes struct {
	Id     string `json:"id"`
	Size   int64  `json:"size"`
	Status string `json:"status"`
}
