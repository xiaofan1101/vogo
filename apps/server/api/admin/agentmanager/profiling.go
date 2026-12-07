package agentmanager

import "github.com/gogf/gf/v2/frame/g"

// Profiling*Req 是 Agent 中心 → 性能诊断的采集接口，只采本租户的 Agent；返回结构见 vogo/api/admin/common 的 Profiling*。

// ProfilingTargetsReq 获取可以采集的对象。
type ProfilingTargetsReq struct {
	g.Meta `path:"/profiling/targets" method:"get" tags:"Agent 管理" summary:"获取可以采集性能剖析的对象"`
}

// ProfilingListReq 获取采集列表：数据目录下本租户有几个就列几个，按创建时间倒序。
type ProfilingListReq struct {
	g.Meta `path:"/profiling/list" method:"get" tags:"Agent 管理" summary:"获取性能剖析采集列表"`
}

// ProfilingCollectReq 发起一次采集：可选多种剖析，打成一个 zip。
type ProfilingCollectReq struct {
	g.Meta       `path:"/profiling/collect" method:"post" tags:"Agent 管理" summary:"采集性能剖析"`
	TargetId     string   `json:"targetId" v:"required|max-length:20|regex:^[0-9]{1,20}$#diagnostics.target_not_found|diagnostics.target_not_found|diagnostics.target_not_found"`
	ProfileTypes []string `json:"profileTypes" v:"required|max-length:5|foreach|max-length:16#diagnostics.profile_type_invalid|diagnostics.profile_type_invalid||diagnostics.profile_type_invalid" dc:"cpu、heap、goroutine、mutex、block，可多选；取值由服务层校验（foreach 只作用于紧跟的一条规则）"`
	Seconds      int      `json:"seconds" dc:"CPU、锁竞争、阻塞共用的采集时长（秒），只选堆内存、协程时忽略"`
}

// ProfilingAnalysisReq 解析一次采集里的一种剖析。
type ProfilingAnalysisReq struct {
	g.Meta      `path:"/profiling/analysis" method:"get" tags:"Agent 管理" summary:"解析性能剖析"`
	Id          string `json:"id" v:"required|max-length:20|regex:^[0-9]{1,20}$#diagnostics.not_found|diagnostics.not_found|diagnostics.not_found"`
	ProfileType string `json:"profileType" v:"required|max-length:16|in:cpu,heap,goroutine,mutex,block#diagnostics.profile_type_invalid|diagnostics.profile_type_invalid|diagnostics.profile_type_invalid"`
	SampleIndex int    `json:"sampleIndex" d:"-1" dc:"取值类型序号，-1 表示剖析的默认取值"`
}

// ProfilingDownloadReq 下载一次采集的 zip（每种剖析一个 <类型>.pb.gz，go tool pprof 可直接打开）。
type ProfilingDownloadReq struct {
	g.Meta `path:"/profiling/download" method:"get" tags:"Agent 管理" summary:"下载性能剖析"`
	Id     string `json:"id" v:"required|max-length:20|regex:^[0-9]{1,20}$#diagnostics.not_found|diagnostics.not_found|diagnostics.not_found"`
}

// ProfilingDeleteReq 删除采集；等待中的采集一并撤回。
type ProfilingDeleteReq struct {
	g.Meta `path:"/profiling/delete" method:"post" tags:"Agent 管理" summary:"删除性能剖析"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|max-length:20#diagnostics.ids_required|diagnostics.ids_required||diagnostics.not_found" dc:"编号格式由服务层校验"`
}
