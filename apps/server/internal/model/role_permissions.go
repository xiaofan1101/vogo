package model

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
}

type RolePermissionDept struct {
	Id          string                   `json:"id"`
	Pid         string                   `json:"pid"`
	Name        string                   `json:"name"`
	Assignable  bool                     `json:"assignable"`
	HasChildren bool                     `json:"hasChildren"`
	TreePath    []RolePermissionDeptNode `json:"treePath,omitempty"`
}

type RolePermissionDeptNode struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

// RolePermissionDeptOutput 是角色授权按上级分批取的一批部门。
type RolePermissionDeptOutput struct {
	Items []RolePermissionDept
	Total int
}
