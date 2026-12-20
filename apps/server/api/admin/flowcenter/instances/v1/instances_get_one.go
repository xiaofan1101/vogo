package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	DetailPages
	g.Meta `path:"/instances/detail" method:"get" tags:"流程中心" summary:"查询实例表单快照和处理记录"`
	ID     int64 `json:"id" v:"required|min:1#flow.id_required|flow.id_invalid"`
}

type GetOneRes struct{ Detail }
