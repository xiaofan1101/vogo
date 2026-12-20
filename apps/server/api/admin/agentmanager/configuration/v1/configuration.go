package v1

import (
	agentmanagerapi "vogo/api/admin/agentmanager"
)

type Item struct {
	agentmanagerapi.AuditInfo
	Id                      int64  `json:"id,string"`
	RuntimeEnvironmentId    int64  `json:"environmentId,string"`
	EnvironmentCode         string `json:"environmentCode"`
	EnvironmentName         string `json:"environmentName"`
	AgentType               string `json:"agentType"`
	CertificateAuthorityId  int64  `json:"certificateAuthorityId,string"`
	CertificateValidityDays int    `json:"certificateValidityDays"`
	Revision                int64  `json:"revision,string"`
	Status                  string `json:"status"`
}

type PackageTarget struct {
	OS             string `json:"os"`
	Arch           string `json:"arch"`
	Available      bool   `json:"available"`
	Reason         string `json:"reason,omitempty"`
	FileName       string `json:"fileName,omitempty"`
	Version        string `json:"version,omitempty"`
	TemplateSHA256 string `json:"templateSha256,omitempty"`
}

type Fields struct {
	EnvironmentId           int64  `json:"environmentId,string" v:"required#agent.environment_id_required"`
	AgentType               string `json:"agentType" v:"required|in:task#agent.agent_type_required|agent.agent_type_invalid"`
	CertificateAuthorityId  int64  `json:"certificateAuthorityId,string" v:"required#agent.client_ca_required"`
	CertificateValidityDays int    `json:"certificateValidityDays" d:"90" v:"min:1|max:3650#agent.certificate_validity_too_short|agent.certificate_validity_too_long"`
	Enabled                 bool   `json:"enabled"`
}
