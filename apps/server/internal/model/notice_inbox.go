package model

type NoticeInboxListInput struct {
	Page       int
	PageSize   int
	UnreadOnly bool
}

type NoticeInboxItem struct {
	Id        int64
	NoticeId  int64
	Title     string
	Content   string
	Type      int
	IsRead    bool
	CreatedAt string
}

type NoticeInboxListOutput struct {
	Items       []NoticeInboxItem
	Total       int
	UnreadCount int
}
