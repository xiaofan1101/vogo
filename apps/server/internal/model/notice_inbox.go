package model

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
	Type       int
	IsRead     bool
	CreatedAt  string
}

type NoticeInboxListOutput struct {
	Items       []NoticeInboxItem
	Total       int
	UnreadCount int
}
