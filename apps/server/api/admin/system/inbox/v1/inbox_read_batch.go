package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ReadBatchReq struct {
	g.Meta `path:"/inbox/read-batch" method:"post" tags:"消息中心" summary:"批量标记本人通知已读"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#notice.items_required|common.batch_limit" dc:"通知收件记录ID，服务层限制最多100项"`
}

type ReadBatchRes struct{}
