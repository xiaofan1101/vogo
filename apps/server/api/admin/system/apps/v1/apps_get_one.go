package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/apps/detail" method:"get" tags:"API 管理" summary:"应用详情；开发者应用带开发者资料"`
	Id     int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type GetOneRes struct {
	Item
	Developer *DeveloperInfo `json:"developer"`
}
