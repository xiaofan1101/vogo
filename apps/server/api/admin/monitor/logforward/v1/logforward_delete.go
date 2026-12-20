package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 删除外发目标。
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"日志外发" summary:"删除日志外发目标"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type DeleteRes struct{}
