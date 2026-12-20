package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// NoticesReq 平台目标给各租户管理员发过的通知（已通知的租户）。
type NoticesReq struct {
	g.Meta `path:"/notices" method:"get" tags:"日志外发" summary:"获取已通知的租户"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type NoticesRes struct {
	Items []NoticeItem `json:"items"`
}
