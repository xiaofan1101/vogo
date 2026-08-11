package monitor

import "github.com/gogf/gf/v2/frame/g"

// CronListReq 定时任务列表请求
type CronListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"定时任务管理" summary:"获取定时任务列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Name      string `json:"name"`
	GroupName string `json:"groupName"`
	Status    int    `json:"status"`
}

// CronListRes 定时任务列表响应
type CronListRes struct {
	Items []CronItem `json:"items"`
	Total int        `json:"total"`
}

// CronItem 定时任务项
type CronItem struct {
	Id             int64  `json:"id,string"`
	Name           string `json:"name"`
	GroupName      string `json:"groupName"`
	InvokeTarget   string `json:"invokeTarget"`
	CronExpression string `json:"cronExpression"`
	MisfirePolicy  int    `json:"misfirePolicy"`
	Concurrent     bool   `json:"concurrent"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	Remark         string `json:"remark"`
	CreatedAt      string `json:"createdAt"`
}

// CronEditReq 定时任务编辑请求（创建/更新）
type CronEditReq struct {
	g.Meta         `path:"/edit" method:"post" tags:"定时任务管理" summary:"创建或更新定时任务"`
	Id             int64  `json:"id"`
	Name           string `json:"name" v:"required#任务名称不能为空"`
	GroupName      string `json:"groupName" d:"default"`
	InvokeTarget   string `json:"invokeTarget" v:"required#调用目标不能为空"`
	CronExpression string `json:"cronExpression" v:"required#Cron表达式不能为空"`
	MisfirePolicy  int    `json:"misfirePolicy" d:"1"`
	Concurrent     bool   `json:"concurrent"`
	Status         int    `json:"status" d:"1"`
	Sort           int    `json:"sort" d:"0"`
	Remark         string `json:"remark"`
}

// CronEditRes 定时任务编辑响应
type CronEditRes struct{}

// CronDeleteReq 定时任务删除请求
type CronDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"定时任务管理" summary:"删除定时任务"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的定时任务"`
}

// CronDeleteRes 定时任务删除响应
type CronDeleteRes struct{}

// CronStatusReq 定时任务状态修改请求
type CronStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"定时任务管理" summary:"修改定时任务状态"`
	Id     int64 `json:"id" v:"required#任务ID不能为空"`
	Status int   `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// CronStatusRes 定时任务状态修改响应
type CronStatusRes struct{}

type CronRunReq struct {
	g.Meta `path:"/run" method:"post" tags:"定时任务管理" summary:"立即执行定时任务"`
	Id     int64 `json:"id" v:"required#任务ID不能为空"`
}

type CronRunRes struct{}
