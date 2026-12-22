package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 一份备份的恢复回原租户任务列表请求
type GetListReq struct {
	g.Meta   `path:"/restore/list" method:"get" tags:"租户备份" summary:"获取恢复任务列表"`
	BackupId string `json:"backupId" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// GetListRes 恢复任务列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
