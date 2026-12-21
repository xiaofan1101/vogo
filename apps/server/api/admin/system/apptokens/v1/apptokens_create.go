package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta    `rejectId:"true" path:"/app-tokens/create" method:"post" tags:"API 管理" summary:"给自有应用签发 Token；明文仅返回一次"`
	AppId     int64  `json:"appId" v:"required|min:1#openapi.app_id_required|openapi.app_id_required"`
	Name      string `json:"name" v:"required|max-length:100#openapi.token_name_required|openapi.token_name_too_long"`
	ExpiresAt string `json:"expiresAt" v:"max-length:40#openapi.expires_at_format"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type CreateRes struct {
	Id    int64  `json:"id,string"`
	Token string `json:"token"`
}
