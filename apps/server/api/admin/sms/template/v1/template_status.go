package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/template/status" method:"post" tags:"通知中心-短信" summary:"修改短信模板状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#sms.template_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type StatusRes struct{}
