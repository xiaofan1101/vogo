package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PreviewReq struct {
	g.Meta `path:"/identity-source/preview" method:"post" tags:"身份源" summary:"生成组织同步预览"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type PreviewRes struct {
	Id int64 `json:"id,string"`
}
