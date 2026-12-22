package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PlatformMaintenanceReq 平台整体进入维护（Maintenance 为 true）或解除：平台租户以外的全部租户只能看、不能改。
type PlatformMaintenanceReq struct {
	g.Meta      `path:"/platform-maintenance" method:"post" tags:"租户管理" summary:"平台整体维护或解除" transaction:"service"`
	Maintenance bool `json:"maintenance"`
}

// PlatformMaintenanceRes 平台整体维护或解除响应
type PlatformMaintenanceRes struct{}
