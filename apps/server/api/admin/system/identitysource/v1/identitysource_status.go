package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 在列表上启用或停用身份源；停用会使已签发的会话失效并收回目录授予的角色。
type StatusReq struct {
	g.Meta       `path:"/identity-source/status" method:"post" tags:"身份源" summary:"启用或停用身份源"`
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Id           int64  `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
	Version      int64  `json:"version" v:"required|min:1#identity.version_required|identity.version_invalid"`
	Status       int    `json:"status" v:"required|in:1,2#identity.source_status_invalid|identity.source_status_invalid"`
}

type StatusRes struct{}
