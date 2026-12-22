// vogo:generated

package v1

import (
"github.com/gogf/gf/v2/frame/g"

)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"{{.Comment}}" summary:"修改{{.Comment}}"`
	Id int64 `json:"id" v:"required|min:1#{{.Keys.IdRequired}}|{{.Keys.IdRequired}}"`
Fields
}

type UpdateRes struct{}
