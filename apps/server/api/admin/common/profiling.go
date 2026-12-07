package common

// ProfilingTarget 是可以采集性能剖析的对象：Server 实例或本租户的 Agent。
type ProfilingTarget struct {
	Id      string `json:"id" dc:"Server 是雪花节点编号，Agent 是 Agent 记录编号"`
	Name    string `json:"name"`
	Detail  string `json:"detail" dc:"主机名、IP、版本等补充说明"`
	Online  bool   `json:"online" dc:"是否在线；不在线的不能采集"`
	Current bool   `json:"current" dc:"是否是处理本次请求的 Server 实例"`
}

// ProfilingTargetsRes 是可以采集的对象和采集参数范围。
type ProfilingTargetsRes struct {
	Items        []ProfilingTarget `json:"items"`
	ProfileTypes []string          `json:"profileTypes"`
	MinSeconds   int               `json:"minSeconds"`
	MaxSeconds   int               `json:"maxSeconds"`
	Seconds      int               `json:"seconds" dc:"默认采集时长"`
}

// ProfilingItem 是一次采集：选中的几种剖析打成一个 zip。
type ProfilingItem struct {
	Id            string   `json:"id"`
	TargetId      string   `json:"targetId"`
	TargetName    string   `json:"targetName"`
	ProfileTypes  []string `json:"profileTypes"`
	Seconds       int      `json:"seconds" dc:"CPU、锁竞争、阻塞共用的采集时长；只选堆内存、协程时为 0"`
	Status        string   `json:"status" dc:"pending、collecting、done、failed、expired"`
	Error         string   `json:"error"`
	Size          int64    `json:"size"`
	CreatedByName string   `json:"createdByName"`
	CreatedAt     string   `json:"createdAt"`
	StartedAt     string   `json:"startedAt"`
	FinishedAt    string   `json:"finishedAt"`
	Deadline      string   `json:"deadline"`
	ExpiresAt     string   `json:"expiresAt" dc:"文件清理时间"`
}

// ProfilingListRes 是采集列表。
type ProfilingListRes struct {
	Items []ProfilingItem `json:"items"`
}

// ProfilingCollectRes 是新采集的编号。
type ProfilingCollectRes struct {
	Id string `json:"id"`
}

// ProfilingSampleType 是剖析里的一种取值。
type ProfilingSampleType struct {
	Type string `json:"type"`
	Unit string `json:"unit"`
}

// ProfilingTopItem 是函数排行的一行。
type ProfilingTopItem struct {
	Name string `json:"name"`
	Flat int64  `json:"flat"`
	Cum  int64  `json:"cum"`
}

// ProfilingFlameNode 是火焰图的一个节点。
type ProfilingFlameNode struct {
	Name     string                `json:"name"`
	Value    int64                 `json:"value"`
	Children []*ProfilingFlameNode `json:"children,omitempty"`
}

// ProfilingStack 是协程剖析里一种调用栈和其上的协程数。
type ProfilingStack struct {
	Count  int64    `json:"count"`
	Frames []string `json:"frames"`
}

// ProfilingAnalysisRes 是一次采集里一种剖析的解析结果。
type ProfilingAnalysisRes struct {
	Item          ProfilingItem         `json:"item"`
	ProfileType   string                `json:"profileType"`
	SampleTypes   []ProfilingSampleType `json:"sampleTypes"`
	SampleIndex   int                   `json:"sampleIndex"`
	Unit          string                `json:"unit"`
	Total         int64                 `json:"total"`
	DurationNanos int64                 `json:"durationNanos"`
	Top           []ProfilingTopItem    `json:"top"`
	Flame         *ProfilingFlameNode   `json:"flame"`
	Stacks        []ProfilingStack      `json:"stacks"`
}

// ProfilingDownloadRes 下载直接写出 zip，没有 JSON 响应体。
type ProfilingDownloadRes struct{}

// ProfilingDeleteRes 删除没有响应数据。
type ProfilingDeleteRes struct{}
