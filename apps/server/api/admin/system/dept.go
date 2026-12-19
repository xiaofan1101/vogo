package system

import "github.com/gogf/gf/v2/frame/g"

// DeptListReq 部门列表请求
type DeptListReq struct {
	g.Meta `path:"/list" method:"get" tags:"部门管理" summary:"获取部门树"`
}

// DeptListRes 部门列表响应（树结构）
type DeptListRes []DeptItem

// DeptItem 部门项
type DeptItem struct {
	CanReorder       bool  `json:"canReorder"`
	IdentitySourceId int64 `json:"identitySourceId,string"`
	AuditInfo
	Id   int64  `json:"id,string"`
	Pid  int64  `json:"pid,string"`
	Name string `json:"name"`
	// LeaderUserId 为 0 表示未指定负责人；LeaderUserName 优先显示姓名，没有姓名时显示用户名。
	LeaderUserId   int64      `json:"leaderUserId,string"`
	LeaderUserName string     `json:"leaderUserName"`
	Status         int        `json:"status"`
	Sort           int        `json:"sort"`
	Remark         string     `json:"remark"`
	Children       []DeptItem `json:"children,omitempty"`
}

// DeptEditReq 部门编辑请求（创建/更新）
type DeptEditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"部门管理" summary:"创建或更新部门"`
	Id     int64  `json:"id"`
	Pid    int64  `json:"pid" d:"0"`
	Name   string `json:"name" v:"required|max-length:64#dept.name_required|dept.name_too_long"`
	// LeaderUserId 为 0 表示不指定负责人，否则必须是本租户的用户。
	LeaderUserId int64  `json:"leaderUserId" d:"0"`
	Status       int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark       string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// DeptEditRes 部门编辑响应
type DeptEditRes struct{}

// DeptDeleteReq 部门删除请求
type DeptDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"部门管理" summary:"删除部门"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dept.delete_ids_required|common.batch_limit"`
}

// DeptDeleteRes 部门删除响应
type DeptDeleteRes struct{}

// DeptStatusReq 部门状态修改请求
type DeptStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"部门管理" summary:"修改部门状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dept.ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// DeptStatusRes 部门状态修改响应
type DeptStatusRes struct{}

type DeptSortReq struct {
	g.Meta      `path:"/sort" method:"post" tags:"部门" summary:"调整同级部门顺序"`
	Pid         int64   `json:"pid" v:"min:0#menu.parent_invalid"`
	Ids         []int64 `json:"ids" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
	OriginalIds []int64 `json:"originalIds" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
}
type DeptSortRes struct{}
