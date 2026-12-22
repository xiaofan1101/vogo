package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta    `path:"/apps" method:"get" tags:"API 管理" summary:"分页查询本租户的应用"`
	Page      int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize  int    `json:"pageSize" d:"20" v:"between:1,100#openapi.page_size_invalid"`
	Keyword   string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status    string `json:"status" v:"in:pending,active,disabled,rejected,requested#openapi.app_status_invalid"`
	OwnerType string `json:"ownerType" v:"in:tenant,developer#openapi.app_owner_invalid"`
}

type GetListRes struct {
	Items        []Item `json:"items"`
	Total        int    `json:"total"`
	PendingCount int    `json:"pendingCount"`
}
