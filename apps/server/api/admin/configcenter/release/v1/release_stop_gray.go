package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type StopGrayReq struct {
	g.Meta    `path:"/releases/gray/stop" method:"post" tags:"配置中心" summary:"停止灰度发布"`
	ReleaseId int64 `json:"releaseId" v:"required#config_center.release_id_required"`
}

type StopGrayRes = configcenterapi.EmptyRes
