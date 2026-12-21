package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UsageReq struct {
	g.Meta `path:"/usage" method:"get" tags:"API 管理" summary:"按天（UTC）查询开放接口用量统计"`
	AppId  int64  `json:"appId" v:"min:0#openapi.app_id_required"`
	From   string `json:"from" v:"required|date-format:Y-m-d#openapi.usage_range_invalid|openapi.usage_range_invalid"`
	To     string `json:"to" v:"required|date-format:Y-m-d#openapi.usage_range_invalid|openapi.usage_range_invalid"`
}

type UsageRes struct {
	Items []UsageItem `json:"items"`
}
