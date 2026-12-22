package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/identity-source/detail" method:"get" tags:"身份源" summary:"身份源配置（密钥不回传）"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type GetOneRes struct{ SourceItem }
