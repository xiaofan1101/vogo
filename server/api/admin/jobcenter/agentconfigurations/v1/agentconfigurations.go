package v1

import (
	jobcenterapi "vogo/api/admin/jobcenter"
)

type Item struct {
	jobcenterapi.AuditInfo
	Id              int64          `json:"id,string"`
	EnvironmentId   int64          `json:"environmentId,string"`
	EnvironmentCode string         `json:"environmentCode"`
	EnvironmentName string         `json:"environmentName"`
	RouteStrategy   string         `json:"routeStrategy"`
	BlockStrategy   string         `json:"blockStrategy"`
	MaxConcurrency  int            `json:"maxConcurrency"`
	Settings        map[string]any `json:"settings"`
	Revision        int64          `json:"revision,string"`
	Status          string         `json:"status"`
}
