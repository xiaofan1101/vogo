package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta     `path:"/call-logs" method:"get" tags:"API 管理" summary:"分页查询开放接口调用日志；总数按大表列表规则封顶"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"between:1,100#openapi.page_size_invalid"`
	From       string `json:"from" v:"max-length:40#openapi.log_range_invalid"`
	To         string `json:"to" v:"max-length:40#openapi.log_range_invalid"`
	AppId      int64  `json:"appId" v:"min:0#openapi.app_id_required"`
	ApiCode    string `json:"apiCode" v:"max-length:128#openapi.code_too_long"`
	Result     string `json:"result" v:"in:ok,denied,limited,error#openapi.log_result_invalid"`
	Reason     string `json:"reason" v:"max-length:64#openapi.log_reason_invalid"`
	ClientIp   string `json:"clientIp" v:"max-length:64#openapi.log_client_ip_too_long"`
	TraceId    string `json:"traceId" v:"max-length:128#openapi.log_trace_id_too_long"`
	ExactTotal bool   `json:"exactTotal"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped"`
}
