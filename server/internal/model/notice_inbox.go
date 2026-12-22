package model

import "github.com/gogf/gf/v2/os/gtime"

type NoticeInboxListInput struct {
	Keyword     string
	Category    string
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	UnreadOnly  bool
}

type NoticeInboxItem struct {
	SourceKind string
	Id         int64
	NoticeId   int64
	Title      string
	Content    string
	// TextParams 是系统站内信标题和正文参数列的原始 JSON，只用于渲染，不返回给接口。
	TextParams string
	// SourceKey 是系统站内信的来源标识，只用来取流程实例编号，不返回给接口。
	SourceKey string
	// FlowInstanceId 是流程站内信对应的流程实例编号，其他消息为空。
	FlowInstanceId string
	Type           int
	IsRead         bool
	CreatedAt      *gtime.Time
}

type NoticeInboxListOutput struct {
	Items       []NoticeInboxItem
	Total       int
	UnreadCount int
}
