package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CheckinReq struct {
	g.Meta `path:"/member/checkin" method:"post" tags:"会员中心" summary:"会员签到" auth:"memberSession"`
}

type CheckinRes struct {
	CheckedIn    bool   `json:"checkedIn"`
	CheckinDate  string `json:"checkinDate"`
	RewardPoints int64  `json:"rewardPoints"`
	Points       int64  `json:"points"`
}
