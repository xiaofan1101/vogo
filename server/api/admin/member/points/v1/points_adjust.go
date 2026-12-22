package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AdjustReq struct {
	g.Meta    `path:"/points/adjust" method:"post" tags:"会员积分" summary:"调整会员积分"`
	RequestID string `json:"requestId" v:"required|max-length:64|regex:^[A-Za-z0-9_-]{16,64}$#member.points_request_id_required|member.points_request_id_too_long|member.points_request_id_invalid" dc:"本次调整的幂等标识；重试必须保留，不能用于另一笔调整"`
	MemberId  int64  `json:"memberId" v:"required#member.id_required"`
	Points    int64  `json:"points" v:"required#member.points_required"`
	Reason    string `json:"reason" v:"required|max-length:255#member.adjust_reason_required|member.adjust_reason_too_long"`
}

type AdjustRes struct {
	LogID   int64 `json:"logId,string"`
	Balance int64 `json:"balance"`
}
