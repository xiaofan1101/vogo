package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RecipientListReq struct {
	g.Meta     `path:"/notice/recipients" method:"get" tags:"会员通知" summary:"获取会员通知收件记录"`
	ExactTotal bool   `json:"exactTotal"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	NoticeId   int64  `json:"noticeId" v:"required#member.notice_id_required"`
	IsRead     string `json:"isRead" v:"max-length:8#member.read_filter_invalid"`
}

type RecipientListRes struct {
	TotalCapped bool            `json:"totalCapped"`
	Items       []RecipientItem `json:"items"`
	Total       int             `json:"total"`
}
