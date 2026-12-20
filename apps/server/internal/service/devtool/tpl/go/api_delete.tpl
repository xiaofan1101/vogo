// vogo:generated

package v1

import (
"github.com/gogf/gf/v2/frame/g"

)

type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"{{.Comment}}" summary:"删除{{.Comment}}"`
	Ids []int64 `json:"ids" v:"required|max-length:100#{{.Keys.DeleteIdsRequired}}|{{.Keys.BatchLimit}}"`
}

type DeleteRes struct{}
