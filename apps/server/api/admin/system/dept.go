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
	Id        int64      `json:"id,string"`
	Pid       int64      `json:"pid,string"`
	Name      string     `json:"name"`
	Leader    string     `json:"leader"`
	Phone     string     `json:"phone"`
	Email     string     `json:"email"`
	Status    int        `json:"status"`
	Sort      int        `json:"sort"`
	Remark    string     `json:"remark"`
	CreatedAt string     `json:"createdAt"`
	Children  []DeptItem `json:"children,omitempty"`
}

// DeptEditReq 部门编辑请求（创建/更新）
type DeptEditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"部门管理" summary:"创建或更新部门"`
	Id     int64  `json:"id"`
	Pid    int64  `json:"pid" d:"0"`
	Name   string `json:"name" v:"required#部门名称不能为空"`
	Leader string `json:"leader"`
	Phone  string `json:"phone"`
	Email  string `json:"email"`
	Status int    `json:"status" d:"1"`
	Sort   int    `json:"sort" d:"0"`
	Remark string `json:"remark"`
}

// DeptEditRes 部门编辑响应
type DeptEditRes struct{}

// DeptDeleteReq 部门删除请求
type DeptDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"部门管理" summary:"删除部门"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的部门"`
}

// DeptDeleteRes 部门删除响应
type DeptDeleteRes struct{}
