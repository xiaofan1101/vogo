package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// BatchCloseReq 每笔订单独立核实渠道结果，不在请求事务中访问外部渠道。
type BatchCloseReq struct {
	g.Meta `path:"/order/batch-close" method:"post" tags:"商业化" summary:"批量关闭待支付订单" transaction:"service"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:1,32#common.batch_ids_required|common.batch_limit||common.batch_id_invalid"`
}

type BatchCloseRes struct {
	Items []BatchCloseItem `json:"items"`
}
