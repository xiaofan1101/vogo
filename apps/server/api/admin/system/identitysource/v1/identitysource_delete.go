package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 删除停用且从未同步或绑定过数据的身份源。
type DeleteReq struct {
	g.Meta `path:"/identity-source/delete" method:"post" tags:"身份源" summary:"删除未使用的身份源"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type DeleteRes struct{}
