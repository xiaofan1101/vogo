package v1

import (
	agentmanagerapi "vogo/api/admin/agentmanager"
)

type Item struct {
	agentmanagerapi.AuditInfo
	Id                     int64             `json:"id,string"`
	EnvironmentId          int64             `json:"environmentId,string"`
	EnvironmentCode        string            `json:"environmentCode"`
	EnvironmentName        string            `json:"environmentName"`
	AgentType              string            `json:"agentType"`
	MachineId              string            `json:"machineId"`
	AgentId                string            `json:"agentId"`
	Name                   string            `json:"name"`
	Hostname               string            `json:"hostname"`
	Ip                     string            `json:"ip"`
	Version                string            `json:"version"`
	Os                     string            `json:"os"`
	Arch                   string            `json:"arch"`
	Labels                 map[string]string `json:"labels"`
	Capabilities           []string          `json:"capabilities"`
	TotalSlots             int               `json:"totalSlots"`
	AvailableSlots         int               `json:"availableSlots"`
	ConfigRevision         int64             `json:"configRevision,string" dc:"Agent 最近一次确认的配置版本"`
	CurrentConfigRevision  int64             `json:"currentConfigRevision,string" dc:"所属环境当前启用的配置版本，没有时为 0"`
	Status                 string            `json:"status"`
	DrainRequested         bool              `json:"drainRequested"`
	RegisteredAt           string            `json:"registeredAt"`
	LastSeenAt             string            `json:"lastSeenAt"`
	CredentialExpiresAt    string            `json:"credentialExpiresAt"`
	CertificateFingerprint string            `json:"certificateFingerprint"`
}
