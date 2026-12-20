package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SortReq 同级菜单排序请求
type SortReq struct {
	OriginalIds []int64 `json:"originalIds" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
	g.Meta      `path:"/sort" method:"post" tags:"菜单管理" summary:"调整同级菜单顺序"`
	Pid         int64   `json:"pid" v:"min:0#menu.parent_invalid"`
	Ids         []int64 `json:"ids" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
}

// SortRes 同级菜单排序响应
type SortRes struct{}
