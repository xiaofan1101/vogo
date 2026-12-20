package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/releases/detail" method:"get" tags:"配置中心" summary:"发布详情与差异"`
	Id     int64 `json:"id" v:"required#config_center.release_id_required"`
}

type GetOneRes struct {
	Release Item       `json:"release"`
	Diff    []DiffItem `json:"diff"`
}
