package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/channels" method:"get" tags:"通知中心" summary:"查询租户通知渠道；不返回密钥"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
