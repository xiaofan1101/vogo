package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	commonapi "vogo/api/admin/common"
)

// GetListReq 获取采集列表：数据目录下本租户有几个就列几个，按创建时间倒序。
type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"性能诊断" summary:"获取性能剖析采集列表"`
}

type GetListRes = commonapi.ProfilingListRes
