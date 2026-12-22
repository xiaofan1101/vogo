package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type NoticesReq struct {
	g.Meta `path:"/member/notices" method:"get" tags:"会员中心" summary:"获取会员通知" auth:"memberSession"`
	PageParams
}

type NoticesRes struct {
	Items []NoticeItem `json:"items"`
	Total int          `json:"total"`
}
