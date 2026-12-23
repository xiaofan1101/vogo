package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetAnalysisReq struct {
	g.Meta        `path:"/diagnostics/analysis" method:"get" tags:"Agent 管理" summary:"一个 Agent 节点的性能诊断汇总"`
	NodeId        int64  `json:"nodeId,string" v:"required|min:1#recycle.record_id_invalid|recycle.record_id_invalid"`
	CollectedFrom string `json:"collectedFrom" v:"max-length:40#agent.collected_from_invalid" dc:"不填时取最后一条采样往前 24 小时；最多分析最后一条采样往前 31 天"`
	CollectedTo   string `json:"collectedTo" v:"max-length:40#agent.collected_to_invalid" dc:"不填时到最后一条采样为止"`
}

type GetAnalysisRes struct {
	From                string       `json:"from" dc:"实际分析的开始时间；范围内没有采样时为空"`
	To                  string       `json:"to" dc:"实际分析的结束时间"`
	BucketSeconds       int          `json:"bucketSeconds" dc:"趋势线上一个点代表的秒数"`
	SampleCount         int          `json:"sampleCount" dc:"参与汇总的采样条数"`
	FirstReconnectCount int64        `json:"firstReconnectCount,string" dc:"范围内第一条采样的重连次数"`
	Recent              []Item       `json:"recent" dc:"最近 3 条采样，新的在前"`
	Points              []TrendPoint `json:"points" dc:"按时间段汇总的趋势，没有采样的时间段不返回"`
}

type TrendPoint struct {
	At                string   `json:"at" dc:"这一段的开始时间"`
	CpuPercent        *float64 `json:"cpuPercent" dc:"这一段里的最大值，采不到时为空"`
	MemoryBytes       *int64   `json:"memoryBytes,string" dc:"这一段里的最大值，采不到时为空"`
	QueueDepth        int      `json:"queueDepth" dc:"这一段里的最大值"`
	WebsocketRttMs    *int64   `json:"websocketRttMs,string" dc:"这一段里的最大值，采不到时为空"`
	HostCpuPercent    *float64 `json:"hostCpuPercent" dc:"所在机器的 CPU 使用率，这一段里的最大值，采不到时为空"`
	HostMemoryPercent *float64 `json:"hostMemoryPercent" dc:"所在机器的内存使用率，这一段里的最大值，采不到时为空"`
}
