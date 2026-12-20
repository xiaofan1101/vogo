package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ArchiveReq 删除前归档请求：租户要单独设了维护。接口只排归档就返回，后台备份任务做完后才能删除。
type ArchiveReq struct {
	g.Meta `path:"/archive" method:"post" tags:"租户管理" summary:"删除前归档" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// ArchiveRes 删除前归档响应：归档记录的编号
type ArchiveRes struct {
	BackupId string `json:"backupId"`
}
