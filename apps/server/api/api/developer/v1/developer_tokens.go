package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type TokensReq struct {
	g.Meta `path:"/developer/apps/tokens" method:"get" tags:"开发者中心" summary:"自己一个应用的 Token" auth:"memberSession"`
	AppId  int64 `json:"appId" v:"required|min:1#openapi.app_id_required|openapi.app_id_required"`
}

type TokensRes struct {
	Items []TokenItem `json:"items"`
}
