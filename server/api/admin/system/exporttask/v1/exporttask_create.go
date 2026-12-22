package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta     `path:"/create" method:"post" tags:"导出任务" summary:"创建异步导出任务"`
	ExportType string         `json:"exportType" v:"required|max-length:64#export.type_required|export.type_too_long"`
	Query      map[string]any `json:"query" v:"max-length:256#export.query_too_many"`
	Confirmed  bool           `json:"confirmed" dc:"超过一万条时已确认导出"`
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
