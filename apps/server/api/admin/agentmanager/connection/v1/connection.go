package v1

type ChannelItem struct {
	Channel       string `json:"channel"`
	Connected     bool   `json:"connected"`
	ConnectedAt   string `json:"connectedAt"`
	LastSeenAt    string `json:"lastSeenAt"`
	RemoteAddress string `json:"remoteAddress"`
}

type Item struct {
	NodeId                 int64         `json:"nodeId,string"`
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
