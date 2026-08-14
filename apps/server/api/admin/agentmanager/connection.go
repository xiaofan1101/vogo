package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type ChannelItem struct {
	Channel       string `json:"channel"`
	Connected     bool   `json:"connected"`
	ConnectedAt   string `json:"connectedAt"`
	LastSeenAt    string `json:"lastSeenAt"`
	RemoteAddress string `json:"remoteAddress"`
}

type ConnectionItem struct {
	MachineId              string        `json:"machineId"`
	AgentId                string        `json:"agentId"`
	AgentType              string        `json:"agentType"`
	EnvironmentId          int64         `json:"environmentId,string"`
	EnvironmentCode        string        `json:"environmentCode"`
	ProtocolVersion        string        `json:"protocolVersion"`
	ServerNode             string        `json:"serverNode"`
	CertificateFingerprint string        `json:"certificateFingerprint"`
	Channels               []ChannelItem `json:"channels"`
}

type ConnectionListReq struct {
	g.Meta `path:"/connections" method:"get" tags:"Agent 管理" summary:"Agent WebSocket 连接列表"`
}

type ConnectionListRes struct {
	Items []ConnectionItem `json:"items"`
}
