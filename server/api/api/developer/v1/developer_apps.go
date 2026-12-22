package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AppsReq struct {
	g.Meta `path:"/developer/apps" method:"get" tags:"开发者中心" summary:"开发者自己的应用" auth:"memberSession"`
}

type AppsRes struct {
	Items []AppItem `json:"items"`
}
