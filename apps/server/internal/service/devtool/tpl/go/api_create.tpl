// vogo:generated

package v1

import (
"github.com/gogf/gf/v2/frame/g"

)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"{{.Comment}}" summary:"新增{{.Comment}}"`
	Fields
}

type CreateRes struct{}
