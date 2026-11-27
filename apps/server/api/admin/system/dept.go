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
	Name   string `json:"name" v:"required|max-length:64#部门名称不能为空|部门名称不能超过64个字符"`
	// LeaderUserId 为 0 表示不指定负责人，否则必须是本租户的用户。
	LeaderUserId int64  `json:"leaderUserId" d:"0"`
	Status       int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort         int    `json:"sort" d:"0"`
	Remark       string `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

// DeptEditRes 部门编辑响应
type DeptEditRes struct{}

// DeptDeleteReq 部门删除请求
type DeptDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"部门管理" summary:"删除部门"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的部门|单次批量操作最多支持 100 项"`
}

// DeptDeleteRes 部门删除响应
type DeptDeleteRes struct{}

// DeptStatusReq 部门状态修改请求
type DeptStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"部门管理" summary:"修改部门状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择部门|单次批量操作最多支持 100 项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// DeptStatusRes 部门状态修改响应
type DeptStatusRes struct{}
