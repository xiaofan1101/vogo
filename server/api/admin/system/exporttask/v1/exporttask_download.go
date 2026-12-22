package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"导出任务" summary:"下载异步导出文件" transaction:"service"`
	Id     int64 `json:"id" v:"required#export.task_id_required"`
}

type DownloadRes struct{}
