// vogo:generated

package v1

import (
"github.com/gogf/gf/v2/frame/g"

)


type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"{{.Comment}}" summary:"修改{{.Comment}}状态"`
	Ids []int64 `json:"ids" v:"required|max-length:100#{{.Keys.StatusIdsRequired}}|{{.Keys.BatchLimit}}"`
	Status {{.Status.GoType}} `json:"status" v:"{{.Status.Rule}}"`
}

type StatusRes struct{}
