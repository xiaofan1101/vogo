package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RestoreReq 恢复租户备份请求：备份只能恢复回它所属的租户，没有目标租户参数。接口只登记恢复任务、让租户进入维护状态
// （只能看、不能改），由后台任务写回数据，进度在恢复任务列表里看。
type RestoreReq struct {
	g.Meta `path:"/restore" method:"post" tags:"租户备份" summary:"恢复租户备份" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
}

// RestoreRes 恢复租户备份响应：登记的恢复任务，状态是 queued。
type RestoreRes struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	Status   string `json:"status"`
}
