package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UsageReq struct {
	g.Meta `path:"/developer/apps/usage" method:"get" tags:"开发者中心" summary:"自己一个应用按天（UTC）的用量统计" auth:"memberSession"`
	AppId  int64  `json:"appId" v:"required|min:1#openapi.app_id_required|openapi.app_id_required"`
	From   string `json:"from" v:"required|date-format:Y-m-d#openapi.usage_range_invalid|openapi.usage_range_invalid"`
	To     string `json:"to" v:"required|date-format:Y-m-d#openapi.usage_range_invalid|openapi.usage_range_invalid"`
}

type UsageRes struct {
	Items []UsageItem `json:"items"`
}
