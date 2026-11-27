package system

import "github.com/gogf/gf/v2/frame/g"

// NoticeListReq 通知公告列表请求
type NoticeListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	TargetType  string `json:"targetType" v:"in:all,users"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	g.Meta      `path:"/list" method:"get" tags:"通知中心-发布通知" summary:"获取通知公告列表"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Title       string `json:"title" v:"max-length:128#标题不能超过 128 个字符"`
	Type        int    `json:"type"`
	Status      int    `json:"status"`
}

// NoticeListRes 通知公告列表响应
type NoticeListRes struct {
	Items []NoticeItem `json:"items"`
	Total int          `json:"total"`
}

// NoticeItem 通知公告项
type NoticeItem struct {
	SourceKind       string                 `json:"sourceKind"`
	DeliverySettings NoticeDeliverySettings `json:"deliverySettings"`
	AuditInfo
	Id         int64    `json:"id,string"`
	Title      string   `json:"title"`
	Content    string   `json:"content"`
	Type       int      `json:"type"`
	TargetType string   `json:"targetType"`
	TargetIds  []string `json:"targetIds"`
	Status     int      `json:"status"`
	Sort       int      `json:"sort"`
	Remark     string   `json:"remark"`
}

// NoticeEditReq 通知公告编辑请求（创建/更新）
type NoticeEditReq struct {
	DeliverySettings *NoticeDeliverySettingsInput `json:"deliverySettings"`
	g.Meta           `path:"/edit" method:"post" tags:"通知中心-发布通知" summary:"创建或更新通知公告"`
	Id               int64   `json:"id"`
	Title            string  `json:"title" v:"required|max-length:128#标题不能为空|标题不能超过 128 个字符"`
	Content          string  `json:"content" v:"required|max-length:20000#内容不能为空|内容不能超过 20000 个字符"`
	Type             int     `json:"type" d:"1" v:"in:1,2#类型值无效"`
	TargetType       string  `json:"targetType" d:"all" v:"in:all,users#接收范围无效"`
	TargetIds        []int64 `json:"targetIds" v:"max-length:500#指定接收用户最多 500 人，人数更多时请选择全部用户" dc:"接收范围为 users 时的接收用户ID，服务层限制最多500项；接收范围为 all 时忽略"`
	Status           int     `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort             int     `json:"sort" d:"0"`
	Remark           string  `json:"remark" v:"max-length:500#备注不能超过 500 个字符"`
}

// NoticeEditRes 通知公告编辑响应
type NoticeEditRes struct{}

// NoticeDeleteReq 通知公告删除请求
type NoticeDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"通知中心-发布通知" summary:"删除通知公告"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的通知公告|单次批量操作最多支持 100 项"`
}

// NoticeDeleteRes 通知公告删除响应
type NoticeDeleteRes struct{}

// NoticeStatusReq 通知公告状态修改请求
type NoticeStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"通知中心-发布通知" summary:"修改通知公告状态"`
	Id     int64 `json:"id" v:"required#通知公告ID不能为空"`
	Status int   `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// NoticeStatusRes 通知公告状态修改响应
type NoticeStatusRes struct{}

type NoticeInboxListReq struct {
	Keyword     string `json:"keyword" v:"max-length:128"`
	SourceKind  string `json:"sourceKind" v:"in:announcement,system,task"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	g.Meta      `path:"/inbox" method:"get" tags:"消息中心" summary:"获取当前用户收件箱"`
	Page        int  `json:"page" d:"1" v:"min:1"`
	PageSize    int  `json:"pageSize" d:"20" v:"min:1|max:100"`
	UnreadOnly  bool `json:"unreadOnly"`
}

type NoticeInboxListRes struct {
	Items       []NoticeInboxItem `json:"items"`
	Total       int               `json:"total"`
	UnreadCount int               `json:"unreadCount"`
}

type NoticeInboxItem struct {
	SourceKind string `json:"sourceKind"`
	Id         int64  `json:"id,string"`
	NoticeId   int64  `json:"noticeId,string"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	Type       int    `json:"type"`
	IsRead     bool   `json:"isRead"`
	CreatedAt  string `json:"createdAt"`
}

type NoticeInboxReadReq struct {
	g.Meta `path:"/inbox/read" method:"post" tags:"消息中心" summary:"标记消息已读"`
	Id     int64 `json:"id" v:"required#消息ID不能为空"`
}

type NoticeInboxReadRes struct{}

type NoticeInboxReadAllReq struct {
	g.Meta `path:"/inbox/read-all" method:"post" tags:"消息中心" summary:"全部标记已读"`
}

type NoticeInboxReadAllRes struct{}

type NoticeInboxDismissReq struct {
	g.Meta `path:"/inbox/dismiss" method:"post" tags:"消息中心" summary:"移除收件箱消息"`
	Id     int64 `json:"id" v:"required#消息ID不能为空"`
}

type NoticeInboxDismissRes struct{}

type NoticeInboxClearReq struct {
	g.Meta `path:"/inbox/clear" method:"post" tags:"消息中心" summary:"清空收件箱"`
}

type NoticeInboxClearRes struct{}

type NoticeInboxStreamReq struct {
	g.Meta `path:"/inbox/stream" method:"get" tags:"消息中心" summary:"订阅收件箱消息" transaction:"service"`
}

type NoticeInboxStreamRes struct{}

// The inbox is always retained; external channels are optional additions.
type NoticeDeliverySettings struct {
	Channels      []string          `json:"channels"`
	SMSTemplateId int64             `json:"smsTemplateId,string"`
	SMSVariables  map[string]string `json:"smsVariables"`
}
type NoticeDeliverySettingsInput struct {
	Channels      []string          `json:"channels" v:"max-length:8|foreach|max-length:16#通知渠道最多8项，渠道编码不能超过16个字符" dc:"可选 inbox、email、sms、telegram、lark、wecom、dingtalk、webhook，服务层拒绝无效或重复渠道，最多8项"`
	SMSTemplateId int64             `json:"smsTemplateId" v:"min:0" dc:"仅选择 sms 渠道时保存"`
	SMSVariables  map[string]string `json:"smsVariables" v:"max-length:20#短信变量最多 20 个" dc:"仅选择 sms 渠道时保存；服务层限制最多20个变量，变量名最长64个字符，变量值最长512个字符"`
}

type NoticeInboxDetailReq struct {
	g.Meta `path:"/inbox/detail" method:"get" tags:"消息中心" summary:"查询当前用户通知详情"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type NoticeInboxDetailRes struct {
	Item NoticeInboxItem `json:"item"`
}
type NoticeInboxReadBatchReq struct {
	g.Meta `path:"/inbox/read-batch" method:"post" tags:"消息中心" summary:"批量标记本人通知已读"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择通知|单次批量操作最多支持 100 项" dc:"通知收件记录ID，服务层限制最多100项"`
}
type NoticeInboxReadBatchRes struct{}
