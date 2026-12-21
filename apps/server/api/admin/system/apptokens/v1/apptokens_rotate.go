package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RotateReq struct {
	g.Meta    `path:"/app-tokens/rotate" method:"post" tags:"API 管理" summary:"轮换自有应用的 Token；旧 Token 在过渡期后失效，新 Token 仅返回一次"`
	Id        int64  `json:"id" v:"required|min:1#openapi.id_required|openapi.id_invalid"`
	Grace     string `json:"grace" v:"required|in:none,1h,24h,7d,30d#openapi.token_grace_invalid|openapi.token_grace_invalid"`
	ExpiresAt string `json:"expiresAt" v:"max-length:40#openapi.expires_at_format"`
}

type RotateRes struct {
	Token string `json:"token"`
}
