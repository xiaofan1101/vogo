package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type NoticeReadReq struct {
	g.Meta `path:"/member/notices/read" method:"post" tags:"会员中心" summary:"标记会员通知已读" auth:"memberSession"`
	Ids    []int64 `json:"ids" v:"max-length:100#member.notice_mark_limit" dc:"为空表示全部标记已读"`
}

type NoticeReadRes struct{}
