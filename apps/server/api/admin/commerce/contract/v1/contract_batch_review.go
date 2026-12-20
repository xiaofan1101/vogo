package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// BatchReviewReq 只允许提交审核，不能指定审批结果。
type BatchReviewReq struct {
	g.Meta `path:"/contract/batch-review" method:"post" tags:"商业化" summary:"批量提交合同审核"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:1,32#common.batch_ids_required|common.batch_limit||common.batch_id_invalid"`
}

type BatchReviewRes struct{}
