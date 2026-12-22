package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	commonapi "vogo/api/admin/common"
)

// CollectReq 发起一次采集：可选多种剖析，打成一个 zip。
type CollectReq struct {
	g.Meta       `path:"/profiling/collect" method:"post" tags:"Agent 管理" summary:"采集性能剖析"`
	TargetId     string   `json:"targetId" v:"required|max-length:20|regex:^[0-9]{1,20}$#diagnostics.target_not_found|diagnostics.target_not_found|diagnostics.target_not_found"`
	ProfileTypes []string `json:"profileTypes" v:"required|max-length:5|foreach|max-length:16#diagnostics.profile_type_invalid|diagnostics.profile_type_invalid||diagnostics.profile_type_invalid" dc:"cpu、heap、goroutine、mutex、block，可多选；取值由服务层校验（foreach 只作用于紧跟的一条规则）"`
	Seconds      int      `json:"seconds" dc:"CPU、锁竞争、阻塞共用的采集时长（秒），只选堆内存、协程时忽略"`
}

type CollectRes = commonapi.ProfilingCollectRes
