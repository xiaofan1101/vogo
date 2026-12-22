package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type BatchStatusReq struct {
	g.Meta `path:"/batch-status" method:"post" tags:"租户管理" summary:"批量启停未过期的普通租户"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:1,32#common.batch_ids_required|common.batch_limit||common.batch_id_invalid"`
	Status int      `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type BatchStatusRes struct{}
