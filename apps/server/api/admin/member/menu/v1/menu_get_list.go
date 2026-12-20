package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/menu/list" method:"get" tags:"会员菜单" summary:"获取会员菜单"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
