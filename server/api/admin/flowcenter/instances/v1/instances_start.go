package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StartReq struct {
	g.Meta `path:"/instances/start" method:"post" tags:"流程中心" summary:"按发起授权及发布版本幂等启动流程"`
	StartInput
}

type StartRes struct {
	ID int64 `json:"id,string"`
}
