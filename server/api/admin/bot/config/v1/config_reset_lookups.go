package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ResetLookupsReq struct {
	g.Meta `path:"/reset-lookups" method:"post" transaction:"service" tags:"机器人" summary:"让没找到的账号下次重新查找"`
	Target
}

type ResetLookupsRes struct{}
