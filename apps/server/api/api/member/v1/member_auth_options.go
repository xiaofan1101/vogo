package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthOptionsReq struct {
	g.Meta `path:"/member/auth/options" method:"get" tags:"会员认证" summary:"查询当前网站可用登录方式"`
}

type AuthOptionsRes struct {
	Providers       []AuthProvider `json:"providers"`
	SMS             bool           `json:"sms"`
	SMSRegistration bool           `json:"smsRegistration"`
	AllowedPrefixes []string       `json:"allowedPrefixes"`
}
