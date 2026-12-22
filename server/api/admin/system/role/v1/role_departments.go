package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DepartmentsReq 角色授权按上级分批选部门：默认取 pid 的直接下级；带 keyword 时按部门名称平铺搜索；带 ids 时按编号回显。
type DepartmentsReq struct {
	g.Meta   `path:"/departments" method:"get" tags:"角色管理" summary:"按上级分批查询可授权的部门"`
	Pid      int64   `json:"pid" v:"min:0#menu.parent_invalid" dc:"上级部门 ID，0 表示顶层"`
	Ids      []int64 `json:"ids" v:"max-length:100|foreach|min:1#common.batch_limit|recycle.record_id_invalid" dc:"按 ID 回显，最多 100 个"`
	Keyword  string  `json:"keyword" v:"max-length:64#recycle.query_invalid" dc:"按部门名称搜索"`
	Page     int     `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int     `json:"pageSize" d:"100" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

type DepartmentsRes struct {
	Items []PermissionDept `json:"items"`
	Total int              `json:"total"`
}
