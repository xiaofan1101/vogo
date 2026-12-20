package v1

import (
	agentmanagerapi "vogo/api/admin/agentmanager"
)

type Item struct {
	agentmanagerapi.AuditInfo
	Id                   int64  `json:"id,string"`
	EnvironmentId        int64  `json:"environmentId,string"`
	EnvironmentCode      string `json:"environmentCode"`
	EnvironmentName      string `json:"environmentName"`
	Name                 string `json:"name"`
	CertificatePem       string `json:"certificatePem"`
	Fingerprint          string `json:"fingerprint"`
	SerialNumber         string `json:"serialNumber"`
	NotBefore            string `json:"notBefore"`
	NotAfter             string `json:"notAfter"`
	Status               string `json:"status"`
	PrivateKeyConfigured bool   `json:"privateKeyConfigured"`
}

type Fields struct {
	EnvironmentId  int64  `json:"environmentId,string" v:"required#agent.environment_id_required"`
	Name           string `json:"name" v:"required|length:1,128#agent.ca_name_required|agent.ca_name_too_long"`
	CertificatePem string `json:"certificatePem" v:"required|max-length:65536#agent.ca_certificate_required|agent.ca_certificate_too_large"`
	PrivateKeyPem  string `json:"privateKeyPem" v:"max-length:65536#agent.ca_private_key_too_large"`
	Enabled        bool   `json:"enabled"`
}
