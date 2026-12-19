package system

import "github.com/gogf/gf/v2/frame/g"

type NotificationChannelItem struct {
	Channel          string `json:"channel"`
	Status           int    `json:"status"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	Username         string `json:"username"`
	From             string `json:"from"`
	TLSMode          string `json:"tlsMode"`
	Endpoint         string `json:"endpoint"`
	HasSecret        bool   `json:"hasSecret"`
	HasEndpoint      bool   `json:"hasEndpoint"`
	HasSigningSecret bool   `json:"hasSigningSecret"`
	ChatID           string `json:"chatId"`
	TargetName       string `json:"targetName"`
	Provider         string `json:"provider" dc:"短信服务商：http 通用 HTTP 网关、aliyun 阿里云、tencent 腾讯云；其他渠道为空"`
	AccessKeyId      string `json:"accessKeyId" dc:"阿里云 AccessKey ID 或腾讯云 SecretId；对应密钥只返回是否已配置（hasSecret）"`
	ApiHost          string `json:"apiHost" dc:"阿里云短信接入地址"`
	SdkAppId         string `json:"sdkAppId" dc:"腾讯云短信应用 SdkAppId"`
	Region           string `json:"region" dc:"腾讯云地域"`
}
type NotificationChannelsReq struct {
	g.Meta `path:"/channels" method:"get" tags:"通知中心" summary:"查询租户通知渠道；不返回密钥"`
}
type NotificationChannelsRes struct {
	Items []NotificationChannelItem `json:"items"`
}
type NotificationChannelSaveReq struct {
	Secret      string `json:"secret" v:"max-length:4000#notification.secret_too_long" dc:"加签密钥，留空保留"`
	ClearSecret bool   `json:"clearSecret" dc:"明确清除可选加签密钥"`
	ChatID      string `json:"chatId" v:"max-length:100#notification.chat_id_too_long"`
	TargetName  string `json:"targetName" v:"max-length:100#notification.target_name_too_long" dc:"共享目标的可读名称"`
	g.Meta      `path:"/channels/save" method:"post" tags:"通知中心" summary:"加密保存通知渠道配置"`
	Channel     string `json:"channel" v:"required|in:email,sms,telegram,lark,wecom,dingtalk,webhook#notification.channel_required|notification.channel_unsupported"`
	Status      int    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Host        string `json:"host" v:"max-length:255#notification.host_too_long"`
	Port        int    `json:"port" v:"between:0,65535#notification.port_invalid"`
	Username    string `json:"username" v:"max-length:200#notification.username_too_long"`
	Password    string `json:"password" v:"max-length:2000#notification.password_too_long" dc:"留空保留现有密码，不回显"`
	From        string `json:"from" v:"max-length:200#notification.from_too_long"`
	TLSMode     string `json:"tlsMode" v:"max-length:20#notification.tls_mode_invalid"`
	Endpoint    string `json:"endpoint" v:"max-length:2000#notification.endpoint_too_long"`
	Token       string `json:"token" v:"max-length:4000#notification.token_too_long" dc:"留空保留现有网关密钥，不回显"`
	// 以下仅短信渠道使用，按服务商填写；切换服务商后须重新填写全部凭据。
	Provider        string `json:"provider" v:"in:http,aliyun,tencent#notification.sms_provider_invalid" dc:"短信服务商：http 通用 HTTP 网关、aliyun 阿里云、tencent 腾讯云"`
	AccessKeyId     string `json:"accessKeyId" v:"max-length:128#notification.access_key_id_too_long" dc:"阿里云 AccessKey ID 或腾讯云 SecretId"`
	AccessKeySecret string `json:"accessKeySecret" v:"max-length:256#notification.access_key_secret_too_long" dc:"阿里云 AccessKey Secret 或腾讯云 SecretKey；留空保留现有密钥，不回显"`
	ApiHost         string `json:"apiHost" v:"max-length:255#notification.api_host_too_long" dc:"阿里云短信接入地址，留空使用 dysmsapi.aliyuncs.com"`
	SdkAppId        string `json:"sdkAppId" v:"max-length:32#notification.sdk_app_id_too_long" dc:"腾讯云短信应用 SdkAppId"`
	Region          string `json:"region" v:"max-length:32#notification.region_too_long" dc:"腾讯云地域，留空使用 ap-guangzhou"`
}
type NotificationChannelSaveRes struct{}
type NotificationDeliveriesReq struct {
	g.Meta        `path:"/deliveries" method:"get" tags:"通知中心" summary:"分页查询本租户通知投递记录"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword       string `json:"keyword" v:"max-length:128#notification.keyword_too_long"`
	Channel       string `json:"channel" v:"in:email,sms,telegram,lark,wecom,dingtalk,webhook#notification.channel_unsupported"`
	Status        string `json:"status" v:"in:queued,sending,sent,failed,unknown,cancelled#notification.delivery_status_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	NoticeId      int64  `json:"noticeId" v:"min:0#notification.notice_id_invalid"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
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
	Items       []NotificationDeliveryItem `json:"items"`
	Total       int                        `json:"total"`
	TotalCapped bool                       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
type NotificationRetryReq struct {
	g.Meta `path:"/deliveries/retry" method:"post" tags:"通知中心" summary:"重试明确失败的通知投递"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}
type NotificationRetryRes struct{}
type NotificationTemplatesReq struct {
	g.Meta  `path:"/sms-templates" method:"get" tags:"通知中心" summary:"选择可用短信模板"`
	Keyword string `json:"keyword" v:"max-length:128#notification.keyword_too_long"`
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

// Simulation never performs network I/O or writes a delivery record.
type NotificationSimulateReq struct {
	g.Meta  `path:"/channels/simulate" method:"post" tags:"通知中心" summary:"模拟通知协议和回执，不对外发送"`
	Channel string `json:"channel" v:"required|in:inbox,email,sms,telegram,lark,wecom,dingtalk,webhook#notification.channel_required|notification.channel_unsupported"`
	Title   string `json:"title" v:"required|max-length:128#notification.title_required|notification.title_too_long"`
	Content string `json:"content" v:"required|max-length:20000#notification.content_required|notification.content_max"`
	Outcome string `json:"outcome" v:"required|in:accepted,rejected,timeout#notification.outcome_required|notification.outcome_invalid"`
}
type NotificationSimulateRes struct {
	Mode    string `json:"mode"`
	Status  string `json:"status"`
	Request string `json:"request"`
}

type NotificationMessageTemplatesReq struct {
	g.Meta        `path:"/templates" method:"get" tags:"通知中心" summary:"分页查询消息模板"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Keyword       string `json:"keyword" v:"max-length:128#notification.keyword_too_long"`
	Status        int    `json:"status" v:"in:0,1,2#common.status_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}
type NotificationMessageTemplate struct {
	Id        int64    `json:"id,string"`
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Content   string   `json:"content"`
	Channels  []string `json:"channels"`
	Variables []string `json:"variables"`
	Status    int      `json:"status"`
	Remark    string   `json:"remark"`
	UpdatedAt string   `json:"updatedAt"`
}
type NotificationMessageTemplatesRes struct {
	Items []NotificationMessageTemplate `json:"items"`
	Total int                           `json:"total"`
}
type NotificationMessageTemplateSaveReq struct {
	g.Meta   `path:"/templates/save" method:"post" tags:"通知中心" summary:"创建或更新消息模板"`
	Id       int64    `json:"id" v:"min:0#notification.template_id_invalid"`
	Code     string   `json:"code" v:"required|max-length:80#notification.template_code_required|notification.template_code_too_long"`
	Name     string   `json:"name" v:"required|max-length:100#notification.template_name_required|notification.template_name_too_long"`
	Title    string   `json:"title" v:"required|max-length:128#notification.title_required|notification.title_too_long"`
	Content  string   `json:"content" v:"required|max-length:20000#notification.content_required|notification.content_max"`
	Channels []string `json:"channels" v:"max-length:8|foreach|max-length:16#notification.template_channels_too_many||notification.template_channel_code_too_long"`
	Status   int      `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Remark   string   `json:"remark" v:"max-length:500#common.remark_too_long"`
}
type NotificationMessageTemplateSaveRes struct{}
type NotificationTemplatePreviewReq struct {
	g.Meta    `path:"/templates/preview" method:"post" tags:"通知中心" summary:"预览文本变量替换，不发送通知"`
	Title     string            `json:"title" v:"required|max-length:128#notification.title_required|notification.title_too_long"`
	Content   string            `json:"content" v:"required|max-length:20000#notification.content_required|notification.content_max"`
	Variables map[string]string `json:"variables" v:"max-length:30#notification.template_variables_too_many"`
}
type NotificationTemplatePreviewRes struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type NotificationChannelOptionsReq struct {
	g.Meta `path:"/channel-options" method:"get" tags:"通知中心" summary:"查询发布可选渠道及接收目标，不返回配置"`
}
type NotificationChannelOption struct {
	Channel    string `json:"channel"`
	Status     int    `json:"status"`
	TargetName string `json:"targetName"`
}
type NotificationChannelOptionsRes struct {
	Items []NotificationChannelOption `json:"items"`
}

type NotificationTemplateStatusReq struct {
	g.Meta `path:"/templates/status" method:"post" tags:"通知中心" summary:"批量启停消息模板"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}
type NotificationTemplateStatusRes struct{}
