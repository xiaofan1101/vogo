package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type HealthReq struct {
	g.Meta `path:"/oauth/health" method:"get" tags:"会员登录配置"`
}

type HealthRes struct {
	FailedRevocations []RevokeItem `json:"failedRevocations"`
}
