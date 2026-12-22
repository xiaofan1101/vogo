package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RetryReq struct {
	g.Meta `path:"/deliveries/retry" method:"post" tags:"通知中心" summary:"重试明确失败的通知投递"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type RetryRes struct{}
