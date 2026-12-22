package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type LogsReq struct {
	g.Meta   `path:"/developer/apps/logs" method:"get" tags:"开发者中心" summary:"自己应用的调用日志；总数封顶" auth:"memberSession"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,50#openapi.page_size_invalid"`
	From     string `json:"from" v:"max-length:40#openapi.log_range_invalid"`
	To       string `json:"to" v:"max-length:40#openapi.log_range_invalid"`
	AppId    int64  `json:"appId" v:"min:0#openapi.app_id_required"`
	Result   string `json:"result" v:"in:ok,denied,limited,error#openapi.log_result_invalid"`
}

type LogsRes struct {
	Items       []LogItem `json:"items"`
	Total       int       `json:"total"`
	TotalCapped bool      `json:"totalCapped"`
}
