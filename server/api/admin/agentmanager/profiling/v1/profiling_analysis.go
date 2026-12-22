package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	commonapi "vogo/api/admin/common"
)

// AnalysisReq 解析一次采集里的一种剖析。
type AnalysisReq struct {
	g.Meta      `path:"/profiling/analysis" method:"get" tags:"Agent 管理" summary:"解析性能剖析"`
	Id          string `json:"id" v:"required|max-length:20|regex:^[0-9]{1,20}$#diagnostics.not_found|diagnostics.not_found|diagnostics.not_found"`
	ProfileType string `json:"profileType" v:"required|max-length:16|in:cpu,heap,goroutine,mutex,block#diagnostics.profile_type_invalid|diagnostics.profile_type_invalid|diagnostics.profile_type_invalid"`
	SampleIndex int    `json:"sampleIndex" d:"-1" dc:"取值类型序号，-1 表示剖析的默认取值"`
}

type AnalysisRes = commonapi.ProfilingAnalysisRes
