package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AccountsReq struct {
	g.Meta `path:"/identity-source/accounts" method:"get" tags:"身份源" summary:"账号身份绑定列表"`
	Query
}

type AccountsRes struct {
	Items []Account `json:"items"`
	Total int       `json:"total"`
}
