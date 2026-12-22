package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 角色删除请求
type DeleteReq struct {
	g.Meta       `path:"/delete" method:"post" tags:"角色管理" summary:"删除角色"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:100#role.delete_ids_required|common.batch_limit"`
}

// DeleteRes 角色删除响应
type DeleteRes struct{}
