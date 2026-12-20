package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RestoreRenameHandledReq 把恢复备份时的自动改名标记为已处理：清掉账号上的标记，账号名不变。
type RestoreRenameHandledReq struct {
	g.Meta `path:"/restore-rename-handled" method:"post" tags:"用户管理" summary:"恢复时自动改名标记为已处理"`
	Id     int64 `json:"id" v:"required#user.id_required"`
}

// RestoreRenameHandledRes 恢复时自动改名标记为已处理的响应
type RestoreRenameHandledRes struct{}
