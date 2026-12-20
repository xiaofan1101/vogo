package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/contract/update" method:"post" tags:"商业化" summary:"修改合同信息"`
	Fields
	Id string `json:"id" v:"required|max-length:32#common.id_required|commerce.contract_id_too_long"`
}

// UpdateRes 合同保存响应
type UpdateRes struct {
	Id string `json:"id"`
}
