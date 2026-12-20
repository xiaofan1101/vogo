package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/environments" method:"get" tags:"配置中心" summary:"应用环境列表"`
	AppId  int64 `json:"appId" v:"required#config_center.app_id_required"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
