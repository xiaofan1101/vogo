package system

import "github.com/gogf/gf/v2/frame/g"

type NotificationChannelItem struct {
	Channel   string `json:"channel"`
	Status    int    `json:"status"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
	From      string `json:"from"`
	TLSMode   string `json:"tlsMode"`
	Endpoint  string `json:"endpoint"`
	HasSecret bool   `json:"hasSecret"`
}
type NotificationChannelsReq struct {
	g.Meta `path:"/channels" method:"get" tags:"通知中心" summary:"查询租户通知渠道；不返回密钥"`
}
type NotificationChannelsRes struct {
	Items []NotificationChannelItem `json:"items"`
}
type NotificationChannelSaveReq struct {
	g.Meta   `path:"/channels/save" method:"post" tags:"通知中心" summary:"加密保存通知渠道配置"`
	Channel  string `json:"channel" v:"required|in:email,sms"`
	Status   int    `json:"status" v:"required|in:1,2"`
	Host     string `json:"host" v:"max-length:255"`
	Port     int    `json:"port" v:"between:0,65535"`
	Username string `json:"username" v:"max-length:200"`
	Password string `json:"password" v:"max-length:2000" dc:"留空保留现有密码，不回显"`
	From     string `json:"from" v:"max-length:200"`
	TLSMode  string `json:"tlsMode" v:"max-length:20"`
	Endpoint string `json:"endpoint" v:"max-length:2000"`
	Token    string `json:"token" v:"max-length:4000" dc:"留空保留现有网关密钥，不回显"`
}
type NotificationChannelSaveRes struct{}
type NotificationDeliveriesReq struct {
	g.Meta      `path:"/deliveries" method:"get" tags:"通知中心" summary:"分页查询本租户通知投递记录"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"20" v:"between:1,100"`
	Keyword     string `json:"keyword" v:"max-length:128"`
	Channel     string `json:"channel" v:"in:email,sms"`
	Status      string `json:"status" v:"in:queued,sending,sent,failed,unknown,cancelled"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	NoticeId    int64  `json:"noticeId" v:"min:0"`
}
type NotificationDeliveryItem struct {
	Id             int64  `json:"id,string"`
	NoticeId       int64  `json:"noticeId,string"`
	Title          string `json:"title"`
	UserName       string `json:"userName"`
	ReceiverMasked string `json:"receiverMasked"`
	Channel        string `json:"channel"`
	Status         string `json:"status"`
	Attempts       int    `json:"attempts"`
	Error          string `json:"error"`
	CreatedAt      string `json:"createdAt"`
	SentAt         string `json:"sentAt"`
}
type NotificationDeliveriesRes struct {
	Items []NotificationDeliveryItem `json:"items"`
	Total int                        `json:"total"`
}
type NotificationRetryReq struct {
	g.Meta `path:"/deliveries/retry" method:"post" tags:"通知中心" summary:"重试明确失败的通知投递"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type NotificationRetryRes struct{}
type NotificationTemplatesReq struct {
	g.Meta  `path:"/sms-templates" method:"get" tags:"通知中心" summary:"选择可用短信模板"`
	Keyword string `json:"keyword" v:"max-length:128"`
}
type NotificationTemplateItem struct {
	Id        int64    `json:"id,string"`
	Name      string   `json:"name"`
	Content   string   `json:"content"`
	Variables []string `json:"variables"`
}
type NotificationTemplatesRes struct {
	Items []NotificationTemplateItem `json:"items"`
}
