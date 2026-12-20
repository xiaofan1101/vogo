package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ResendReq 从指定时间重新发送；logTypes 为空表示全部种类。
type ResendReq struct {
	g.Meta   `path:"/resend" method:"post" tags:"日志外发" summary:"从指定时间重新发送日志"`
	Id       int64    `json:"id,string" v:"required#logforward.target_not_found"`
	From     string   `json:"from" v:"required|max-length:40#logforward.resend_time_invalid|logforward.resend_time_invalid" dc:"开始时间，RFC3339（带时区）"`
	LogTypes []string `json:"logTypes" v:"max-length:7|foreach|max-length:32#logforward.log_type_invalid||logforward.log_type_invalid"`
}

type ResendRes struct{}
