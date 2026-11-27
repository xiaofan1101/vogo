package system

import "github.com/gogf/gf/v2/frame/g"

type ExportTaskCreateReq struct {
	g.Meta     `path:"/create" method:"post" tags:"导出任务" summary:"创建异步导出任务"`
	ExportType string         `json:"exportType" v:"required|in:user,member,oper_log,login_log"`
	Query      map[string]any `json:"query" v:"max-length:20#导出查询条件过多"`
}

type ExportTaskCreateRes struct {
	Id int64 `json:"id,string"`
}

type ExportTaskListReq struct {
	g.Meta     `path:"/list" method:"get" tags:"导出任务" summary:"获取异步导出任务列表"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	ExportType string `json:"exportType" v:"max-length:64#导出类型不能超过64个字符"`
	Status     string `json:"status" v:"max-length:16#任务状态不能超过16个字符"`
	// All 为 true 时列出全部用户的导出任务，需要 system:export:audit 权限。
	All bool `json:"all"`
}

type ExportTaskItem struct {
	Id         int64          `json:"id,string"`
	ExportType string         `json:"exportType"`
	Query      map[string]any `json:"query"`
	Status     string         `json:"status"`
	Progress   int            `json:"progress"`
	RowCount   int            `json:"rowCount"`
	FileName   string         `json:"fileName"`
	FileSize   int64          `json:"fileSize"`
	Error      string         `json:"error"`
	ExpiresAt  string         `json:"expiresAt"`
	StartedAt  string         `json:"startedAt"`
	FinishedAt string         `json:"finishedAt"`
	CreatedBy  int64          `json:"createdBy,string"`
	// CreatedByName 是提交人，审计视图下用于区分不同用户的任务。
	CreatedByName string `json:"createdByName"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

type ExportTaskListRes struct {
	Items []ExportTaskItem `json:"items"`
	Total int              `json:"total"`
}

type ExportTaskDetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"导出任务" summary:"获取异步导出任务详情"`
	Id     int64 `json:"id" v:"required"`
}

type ExportTaskDetailRes struct {
	Item ExportTaskItem `json:"item"`
}

type ExportTaskCancelReq struct {
	g.Meta `path:"/cancel" method:"post" tags:"导出任务" summary:"取消异步导出任务"`
	Id     int64 `json:"id" v:"required"`
}

type ExportTaskCancelRes struct{}

type ExportTaskRetryReq struct {
	g.Meta `path:"/retry" method:"post" tags:"导出任务" summary:"重试异步导出任务"`
	Id     int64 `json:"id" v:"required"`
}

type ExportTaskRetryRes struct{}

type ExportTaskDownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"导出任务" summary:"下载异步导出文件" transaction:"service"`
	Id     int64 `json:"id" v:"required"`
}

type ExportTaskDownloadRes struct{}
