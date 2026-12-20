package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RetryReq struct {
	g.Meta `path:"/retry" method:"post" tags:"导出任务" summary:"重试异步导出任务"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type RetryRes struct{}
