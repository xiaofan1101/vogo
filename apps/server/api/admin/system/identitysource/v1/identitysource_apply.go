package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ApplyReq struct {
	g.Meta `path:"/identity-source/apply" method:"post" tags:"身份源" summary:"应用组织同步预览"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type ApplyRes struct{}
