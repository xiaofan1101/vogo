package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SortReq struct {
	g.Meta      `path:"/menu/sort" method:"post" tags:"会员菜单" summary:"调整同级会员菜单顺序"`
	Pid         int64   `json:"pid" v:"min:0#menu.parent_invalid"`
	Ids         []int64 `json:"ids" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
	OriginalIds []int64 `json:"originalIds" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
}

type SortRes struct{}
