package model

import (
	"github.com/gogf/gf/v2/os/gtime"
	"vogo/internal/library/directory"
)

type IdentityMapping struct {
	ID            int64  `json:"id,string"`
	ExternalGroup string `json:"externalGroup"`
	RoleId        int64  `json:"roleId,string"`
}
type IdentitySourceCreateInput struct {
	Version          int64             `json:"version"`
	Name             string            `json:"name"`
	Kind             string            `json:"kind"`
	Status           int               `json:"status"`
	Config           directory.Config  `json:"config"`
	AutoCreate       bool              `json:"autoCreate"`
	SyncInterval     int               `json:"syncInterval"`
	StaleSeconds     int               `json:"staleSeconds"`
	MaxRevokePercent int               `json:"maxRevokePercent"`
	Mappings         []IdentityMapping `json:"mappings"`
}

type IdentitySourceUpdateInput struct {
	Id int64 `json:"id,string"`
	IdentitySourceCreateInput
}
type IdentitySourceItem struct {
	IdentitySourceUpdateInput
	HasSecret          bool        `json:"hasSecret"`
	HasDirectorySecret bool        `json:"hasDirectorySecret"`
	RootDeptId         int64       `json:"rootDeptId,string"`
	LastSyncAt         *gtime.Time `json:"lastSyncAt"`
	LastError          string      `json:"lastError"`
	BoundUsers         int         `json:"boundUsers"`
}
type IdentityQuery struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Keyword  string `json:"keyword"`
	SourceId int64  `json:"sourceId,string"`
	RunId    int64  `json:"runId,string"`
	Status   string `json:"status"`
}
type IdentityPublicProvider struct {
	ID   int64  `json:"id,string"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}
type IdentityAccount struct {
	EmployeeId    int64       `json:"employeeId,string"`
	Email         string      `json:"email,omitempty"`
	Phone         string      `json:"phone,omitempty"`
	DepartmentIDs []string    `json:"departmentIds,omitempty"`
	Id            int64       `json:"id,string"`
	SourceId      int64       `json:"sourceId,string"`
	UserId        int64       `json:"userId,string"`
	ExternalId    string      `json:"externalId"`
	Username      string      `json:"username"`
	DisplayName   string      `json:"displayName"`
	Status        string      `json:"status"`
	Reason        string      `json:"reason"`
	VerifiedAt    *gtime.Time `json:"verifiedAt"`
	ValidUntil    *gtime.Time `json:"validUntil"`
}

type IdentityOrgUnit struct {
	ExternalId       string `json:"externalId"`
	ParentExternalId string `json:"parentExternalId"`
	ExternalName     string `json:"externalName"`
	DeptId           int64  `json:"deptId,string"`
	DeptName         string `json:"deptName"`
	Status           string `json:"status"`
}
type IdentitySyncRun struct {
	Id            int64          `json:"id,string"`
	SourceId      int64          `json:"sourceId,string"`
	SourceVersion int64          `json:"sourceVersion"`
	Mode          string         `json:"mode"`
	Status        string         `json:"status"`
	ErrorMessage  string         `json:"errorMessage"`
	CreatedAt     *gtime.Time    `json:"createdAt"`
	FinishedAt    *gtime.Time    `json:"finishedAt"`
	Summary       map[string]any `json:"summary"`
}
type IdentitySyncItem struct {
	Id         int64  `json:"id,string"`
	ObjectType string `json:"objectType"`
	ExternalId string `json:"externalId"`
	Name       string `json:"name"`
	Action     string `json:"action"`
	Reason     string `json:"reason"`
}
