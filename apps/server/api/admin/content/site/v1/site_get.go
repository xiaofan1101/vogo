package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetReq struct {
	g.Meta `path:"/site" method:"get" tags:"官网设置" summary:"获取官网设置"`
}

type GetRes struct {
	Template string    `json:"template" dc:"官网模板：clean / gradient / midnight"`
	Seo      Seo       `json:"seo"`
	Sections []Section `json:"sections"`
}
