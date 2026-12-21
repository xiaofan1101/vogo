package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type TokenRotateReq struct {
	g.Meta    `path:"/developer/apps/tokens/rotate" method:"post" tags:"开发者中心" summary:"轮换自己应用的 Token；新 Token 仅返回一次" auth:"memberSession"`
	Id        int64  `json:"id" v:"required|min:1#openapi.id_required|openapi.id_invalid"`
	Grace     string `json:"grace" v:"required|in:none,1h,24h,7d,30d#openapi.token_grace_invalid|openapi.token_grace_invalid"`
	ExpiresAt string `json:"expiresAt" v:"required|max-length:40#openapi.developer_token_expiry_required|openapi.expires_at_format"`
}

type TokenRotateRes struct {
	Token string `json:"token"`
}
