package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ResendReq 补发请求
type ResendReq struct {
	g.Meta `path:"/resend" method:"post" tags:"通知中心-发布通知" summary:"补发通知公告的外部渠道投递"`
	Id     int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

// ResendRes 补发响应
type ResendRes struct {
	SendCount int `json:"sendCount" dc:"重新加入发送队列的条数"`
}
