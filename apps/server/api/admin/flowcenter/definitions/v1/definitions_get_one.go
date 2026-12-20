package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	flowcenterapi "vogo/api/admin/flowcenter"
)

type GetOneReq struct {
	g.Meta `path:"/definitions/detail" method:"get" tags:"流程中心" summary:"查看草稿或不可变发布版本"`
	ID     int64 `json:"id" v:"required|min:1#flow.id_required|flow.id_invalid"`
	Launch bool  `json:"launch"`
}

type GetOneRes struct {
	Definition Definition              `json:"definition"`
	Versions   []flowcenterapi.Version `json:"versions"`
}
