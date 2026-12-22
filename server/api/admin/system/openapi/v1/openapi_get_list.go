package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/apis" method:"get" tags:"API 管理" summary:"本租户接口注册及可注册代码目录"`
}

type GetListRes struct {
	Items []RegistrationItem `json:"items"`
}
