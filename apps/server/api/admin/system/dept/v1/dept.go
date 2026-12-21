package v1

import (
	systemapi "vogo/api/admin/system"
)

// Item 部门项
type Item struct {
	CanReorder       bool  `json:"canReorder"`
	IdentitySourceId int64 `json:"identitySourceId,string"`
	systemapi.AuditInfo
	Id   int64  `json:"id,string"`
	Pid  int64  `json:"pid,string"`
	Name string `json:"name"`
	// LeaderUserId 为 0 表示未指定负责人；LeaderUserName 优先显示姓名，没有姓名时显示用户名。
	LeaderUserId   int64  `json:"leaderUserId,string"`
	LeaderUserName string `json:"leaderUserName"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	Remark         string `json:"remark"`
	HasChildren    bool   `json:"hasChildren" dc:"操作人能看到它的下级"`
	// TreePath 只在搜索和按编号查询时返回，列出操作人能看到的各级上级，从顶层到直接上级。
	TreePath []PathNode `json:"treePath,omitempty" dc:"可见的各级上级"`
}

type PathNode struct {
	Id   int64  `json:"id,string"`
	Name string `json:"name"`
}

type Fields struct {
	Pid  int64  `json:"pid" d:"0"`
	Name string `json:"name" v:"required|max-length:64#dept.name_required|dept.name_too_long"`
	// LeaderUserId 为 0 表示不指定负责人，否则必须是本租户的用户。
	LeaderUserId int64  `json:"leaderUserId" d:"0"`
	Status       int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark       string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
