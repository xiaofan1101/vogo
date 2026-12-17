package system

import "github.com/gogf/gf/v2/frame/g"

// NoticeListReq 通知公告列表请求
type NoticeListReq struct {
	Filters     string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	TargetType  string `json:"targetType" v:"in:all,users#notice.target_type_invalid"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta      `path:"/list" method:"get" tags:"通知中心-发布通知" summary:"获取通知公告列表"`
	Page        int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Title       string `json:"title" v:"max-length:128#notice.title_too_long"`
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
	Title            string  `json:"title" v:"required|max-length:128#notice.title_required|notice.title_too_long"`
	Content          string  `json:"content" v:"required|max-length:20000#notice.content_required|notice.content_too_long"`
	Type             int     `json:"type" d:"1" v:"in:1,2#notice.type_invalid"`
	TargetType       string  `json:"targetType" d:"all" v:"in:all,users#notice.target_type_invalid"`
	TargetIds        []int64 `json:"targetIds" v:"max-length:500#notice.target_users_too_many" dc:"接收范围为 users 时的接收用户ID，服务层限制最多500项；接收范围为 all 时忽略"`
	Status           int     `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort             int     `json:"sort" d:"0"`
	Remark           string  `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// NoticeEditRes 通知公告编辑响应
type NoticeEditRes struct{}

// NoticeDeleteReq 通知公告删除请求
type NoticeDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"通知中心-发布通知" summary:"删除通知公告"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#notice.delete_required|common.batch_limit"`
}

// NoticeDeleteRes 通知公告删除响应
type NoticeDeleteRes struct{}

// NoticeStatusReq 通知公告状态修改请求
type NoticeStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"通知中心-发布通知" summary:"修改通知公告状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit" dc:"启用仅限单条，停用可批量操作"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// NoticeStatusRes 通知公告状态修改响应
type NoticeStatusRes struct{}

type NoticeInboxListReq struct {
	Keyword     string `json:"keyword" v:"max-length:128#notice.keyword_too_long"`
	SourceKind  string `json:"sourceKind" v:"in:announcement,system,task#notice.source_kind_invalid"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta      `path:"/inbox" method:"get" tags:"消息中心" summary:"获取当前用户收件箱"`
	Page        int  `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize    int  `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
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
	Id     int64 `json:"id" v:"required#notice.message_id_required"`
}

type NoticeInboxReadRes struct{}

type NoticeInboxReadAllReq struct {
	g.Meta `path:"/inbox/read-all" method:"post" tags:"消息中心" summary:"全部标记已读"`
}

type NoticeInboxReadAllRes struct{}

type NoticeInboxDismissReq struct {
	g.Meta `path:"/inbox/dismiss" method:"post" tags:"消息中心" summary:"移除收件箱消息"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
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
	Channels      []string          `json:"channels" v:"max-length:8|foreach|max-length:16#notice.channels_invalid||notice.channels_invalid" dc:"可选 inbox、email、sms、telegram、lark、wecom、dingtalk、webhook，服务层拒绝无效或重复渠道，最多8项"`
	SMSTemplateId int64             `json:"smsTemplateId" v:"min:0#notice.sms_template_invalid" dc:"仅选择 sms 渠道时保存"`
	SMSVariables  map[string]string `json:"smsVariables" v:"max-length:20#notice.sms_variables_too_many" dc:"仅选择 sms 渠道时保存；服务层限制最多20个变量，变量名最长64个字符，变量值最长512个字符"`
}

type NoticeInboxDetailReq struct {
	g.Meta `path:"/inbox/detail" method:"get" tags:"消息中心" summary:"查询当前用户通知详情"`
	Id     int64 `json:"id" v:"required|min:1#notice.message_id_required|notice.message_id_required"`
}
type NoticeInboxDetailRes struct {
	Item NoticeInboxItem `json:"item"`
}
type NoticeInboxReadBatchReq struct {
	g.Meta `path:"/inbox/read-batch" method:"post" tags:"消息中心" summary:"批量标记本人通知已读"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#notice.items_required|common.batch_limit" dc:"通知收件记录ID，服务层限制最多100项"`
}
type NoticeInboxReadBatchRes struct{}
