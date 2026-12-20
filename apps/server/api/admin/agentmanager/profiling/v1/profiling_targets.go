package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	commonapi "vogo/api/admin/common"
)

// TargetsReq 获取可以采集的对象。
type TargetsReq struct {
	g.Meta `path:"/profiling/targets" method:"get" tags:"Agent 管理" summary:"获取可以采集性能剖析的对象"`
}

type TargetsRes = commonapi.ProfilingTargetsRes
