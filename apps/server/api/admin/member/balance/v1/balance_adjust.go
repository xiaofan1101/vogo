package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AdjustReq struct {
	g.Meta   `path:"/balance/adjust" method:"post" tags:"会员资金" summary:"调整会员资金"`
	MemberId int64  `json:"memberId" v:"required#member.id_required"`
	Amount   int64  `json:"amount" v:"required#member.balance_amount_required"`
	BizNo    string `json:"bizNo" v:"required|max-length:128#member.biz_no_required|member.biz_no_too_long"`
	Reason   string `json:"reason" v:"required|max-length:500#member.reason_required|member.reason_too_long"`
}

type AdjustRes struct{}
