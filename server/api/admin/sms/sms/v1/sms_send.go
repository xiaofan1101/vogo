package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SendReq struct {
	g.Meta     `path:"/send" method:"post" tags:"通知中心-短信" summary:"发送短信" transaction:"service"`
	TemplateId int64             `json:"templateId" v:"required#sms.template_required"`
	RequestId  string            `json:"requestId" v:"required|max-length:64|regex:^[A-Za-z0-9_-]{16,64}$#sms.request_id_required|sms.request_id_invalid|sms.request_id_invalid"`
	Phone      string            `json:"phone" v:"required|max-length:32#sms.phone_required|sms.phone_too_long"`
	Variables  map[string]string `json:"variables" v:"max-length:20#sms.variables_too_many"`
}

// SendRes 是发送结果：已经交给服务商的，失败（failed）和结果待确认（unknown、sending）也在 Status 里返回，不作为报错。
type SendRes struct {
	LogId  int64  `json:"logId,string"`
	Status string `json:"status"`
}
