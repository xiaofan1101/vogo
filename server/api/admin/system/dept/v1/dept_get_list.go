package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 部门按上级分批查询：默认取 pid 的直接下级；带 keyword、status 或 filters 时在可见部门里平铺搜索；
// 带 ids 时按编号回显。within 限定只查这个部门和它的下级。
type GetListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"部门管理" summary:"按上级分批查询部门"`
	Pid      int64   `json:"pid" v:"min:0#menu.parent_invalid" dc:"上级部门 ID，0 表示顶层"`
	Ids      []int64 `json:"ids" v:"max-length:100|foreach|min:1#common.batch_limit|recycle.record_id_invalid" dc:"按 ID 回显，最多 100 个"`
	Keyword  string  `json:"keyword" v:"max-length:64#recycle.query_invalid" dc:"按部门名称或负责人搜索"`
	Status   int     `json:"status" v:"in:0,1,2#common.status_invalid" dc:"0 表示不限"`
	Filters  string  `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Within   int64   `json:"within" v:"min:0#recycle.record_id_invalid" dc:"只查这个部门和它的下级"`
	Page     int     `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int     `json:"pageSize" d:"100" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// GetListRes 一批部门；Total 是同一条件下的部门总数。
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
