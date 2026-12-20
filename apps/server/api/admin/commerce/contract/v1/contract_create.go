package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/contract/create" method:"post" tags:"商业化" summary:"新增合同信息"`
	Fields
}

// CreateRes 合同保存响应
type CreateRes struct {
	Id string `json:"id"`
}
