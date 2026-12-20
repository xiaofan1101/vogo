package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// BacklogReq 外发目标还没发出的日志条数。
type BacklogReq struct {
	g.Meta `path:"/backlog" method:"get" tags:"日志外发" summary:"获取日志外发积压"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type BacklogRes struct {
	Items []BacklogItem `json:"items"`
}
