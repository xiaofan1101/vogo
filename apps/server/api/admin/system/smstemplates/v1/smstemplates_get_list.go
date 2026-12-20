package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta  `path:"/sms-templates" method:"get" tags:"通知中心" summary:"选择可用短信模板"`
	Keyword string `json:"keyword" v:"max-length:128#notification.keyword_too_long"`
}

type GetListRes struct {
	Items []NotificationTemplateItem `json:"items"`
}
