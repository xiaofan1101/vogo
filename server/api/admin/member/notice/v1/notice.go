package v1

import (
	memberapi "vogo/api/admin/member"
)

type Item struct {
	memberapi.AuditInfo
	Id             int64    `json:"id,string"`
	Title          string   `json:"title"`
	Content        string   `json:"content"`
	TargetType     string   `json:"targetType"`
	TargetIds      []string `json:"targetIds"`
	Status         int      `json:"status"`
	PublishedAt    string   `json:"publishedAt"`
	Remark         string   `json:"remark"`
	RecipientCount int      `json:"recipientCount"`
	ReadCount      int      `json:"readCount"`
}

type RecipientItem struct {
	Id        int64  `json:"id,string"`
	MemberId  int64  `json:"memberId,string"`
	Username  string `json:"username"`
	IsRead    bool   `json:"isRead"`
	ReadAt    string `json:"readAt"`
	CreatedAt string `json:"createdAt"`
}

type Fields struct {
	Title      string  `json:"title" v:"required|max-length:200#member.notice_title_required|member.notice_title_too_long"`
	Content    string  `json:"content" v:"required|max-length:20000#member.notice_content_required|member.notice_content_too_long"`
	TargetType string  `json:"targetType" v:"required|in:all,groups,members#member.notice_target_type_required|member.notice_target_type_invalid"`
	TargetIds  []int64 `json:"targetIds" v:"max-length:1000#member.notice_targets_too_many"`
	Status     int     `json:"status" d:"2" v:"in:1,2#common.status_invalid"`
	Remark     string  `json:"remark" v:"max-length:500#common.remark_too_long"`
}
