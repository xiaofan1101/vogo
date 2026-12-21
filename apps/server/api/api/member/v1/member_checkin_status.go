package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CheckinStatusReq struct {
	g.Meta `path:"/member/checkin/status" method:"get" tags:"会员中心" summary:"获取签到状态" auth:"memberSession"`
}

type CheckinStatusRes = CheckinRes
