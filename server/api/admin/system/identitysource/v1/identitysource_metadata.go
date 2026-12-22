package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type MetadataReq struct {
	g.Meta `path:"/identity-source/metadata" method:"get" tags:"身份源" summary:"下载 SAML SP 元数据（不包含私钥）"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type MetadataRes struct {
	XML string `json:"xml"`
}
