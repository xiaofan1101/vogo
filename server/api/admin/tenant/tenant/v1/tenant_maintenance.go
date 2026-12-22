package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// MaintenanceReq 把租户设为维护（Maintenance 为 true）或解除手动维护（false）：维护期间租户只能看、不能改；只有维护中的租户能删除。
type MaintenanceReq struct {
	g.Meta      `path:"/maintenance" method:"post" tags:"租户管理" summary:"设为维护或解除维护" transaction:"service"`
	Id          string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Maintenance bool   `json:"maintenance"`
}

// MaintenanceRes 设为维护或解除维护响应
type MaintenanceRes struct{}
