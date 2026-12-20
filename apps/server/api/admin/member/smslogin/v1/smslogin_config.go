package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ConfigReq struct {
	g.Meta `path:"/sms-login/config" method:"get" tags:"会员登录配置"`
}

type ConfigRes = Config
