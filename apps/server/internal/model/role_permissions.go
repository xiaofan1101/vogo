package model

type OpenAPIPermission struct {
	ServiceName   string `json:"serviceName"`
	ServiceNameEn string `json:"serviceNameEn"`
	Registered    bool   `json:"registered"`
	Enabled       bool   `json:"enabled"`
	Code          string `json:"code"`
	Service       string `json:"service"`
	Name          string `json:"name"`
	NameEn        string `json:"nameEn"`
	Method        string `json:"method"`
	Path          string `json:"path"`
	Kind          string `json:"kind"`
	Credential    string `json:"credential"`
}

type RolePermissionMenu struct {
	Id         string `json:"id"`
	Pid        string `json:"pid"`
	Title      string `json:"title"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	AuthCode   string `json:"authCode"`
	Type       int    `json:"type"`
	Status     int    `json:"status"`
	Assignable bool   `json:"assignable"`
	Reason     string `json:"reason"`
	ReadOnly   bool   `json:"readOnly"`
}

type RolePermissionSnapshot struct {
	Role    RoleItem
	MenuIds []string
	Version string
}

type RolePermissionWorkspace struct {
	CanGrantAllData bool `json:"canGrantAllData"`
	Snapshot        RolePermissionSnapshot
	CatalogVersion  string
	Menus           []RolePermissionMenu
	Fields          []FieldPermissionResource
	APIs            []OpenAPIPermission
	Departments     []RolePermissionDept
}

type RolePermissionDept struct {
	Id         string `json:"id"`
	Pid        string `json:"pid"`
	Name       string `json:"name"`
	Assignable bool   `json:"assignable"`
}

type APIRoleOption struct {
	Id             int64
	Name           string
	APIPermissions []string
}
