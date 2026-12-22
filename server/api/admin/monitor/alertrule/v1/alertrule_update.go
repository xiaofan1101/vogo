package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/alert-rules/update" method:"post" tags:"系统告警" summary:"修改告警规则"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
	// KeepReceivers 为 true 时沿用规则现有的接收人（列表里只返回打码后的接收人，编辑时不用重填），这时 receivers 不填。
	KeepReceivers bool `json:"keepReceivers"`
}

type UpdateRes struct {
	Id int64 `json:"id,string"`
}
