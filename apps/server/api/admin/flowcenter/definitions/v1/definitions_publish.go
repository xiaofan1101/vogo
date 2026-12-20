package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PublishReq struct {
	g.Meta   `path:"/definitions/publish" method:"post" tags:"流程中心" summary:"校验并发布新的不可变流程版本"`
	ID       int64 `json:"id" v:"required|min:1#flow.id_required|flow.id_invalid"`
	Revision int   `json:"revision" v:"required|min:1#flow.revision_required|flow.revision_invalid"`
}

type PublishRes struct{}
