package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 字典类型删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"字典类型管理" summary:"删除字典类型" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dict.delete_types_required|common.batch_limit"`
}

// DeleteRes 字典类型删除响应
type DeleteRes struct{}
