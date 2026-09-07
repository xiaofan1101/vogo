package model

type OpenAPIScope struct {
	ConfigAppId         int64    `json:"configAppId,string"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId,string"`
	NamespaceScopes     []string `json:"namespaceScopes"`
	JobId               int64    `json:"jobId,string"`
}

type OpenAPIGroupInput struct {
	Id                         int64
	Code, Name, NameEn, Remark string
	Status, Sort               int
}

type OpenAPIRegistrationInput struct {
	Id, GroupId                          int64
	Code, Name, NameEn, AuthMode, Remark string
	Status                               int
	OpenAPIScope
}

type OpenAPITokenInput struct {
	Id, RoleId              int64
	Name, ExpiresAt, Remark string
	Status                  int
	OpenAPIScope
}

type OpenAPIGroupItem struct {
	Id       int64  `json:"id,string"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	NameEn   string `json:"nameEn"`
	Status   int    `json:"status"`
	Sort     int    `json:"sort"`
	Remark   string `json:"remark"`
	APICount int    `json:"apiCount"`
}

type OpenAPIRegistrationItem struct {
	OpenAPIPermission
	Id          int64  `json:"id,string"`
	GroupId     int64  `json:"groupId,string"`
	GroupName   string `json:"groupName"`
	GroupStatus int    `json:"groupStatus"`
	Status      int    `json:"status"`
	AuthMode    string `json:"authMode"`
	PublicKey   string `json:"publicKey"`
	Remark      string `json:"remark"`
	OpenAPIScope
}

type OpenAPITokenItem struct {
	Id         int64  `json:"id,string"`
	Name       string `json:"name"`
	TokenKey   string `json:"tokenKey"`
	RoleId     int64  `json:"roleId,string"`
	RoleName   string `json:"roleName"`
	Status     int    `json:"status"`
	ExpiresAt  string `json:"expiresAt"`
	LastUsedAt string `json:"lastUsedAt"`
	CreatedAt  string `json:"createdAt"`
	Remark     string `json:"remark"`
	OpenAPIScope
}

type OpenAPIOption struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

// OpenAPIAccess is server-established identity; no HTTP input is decoded into it.
type OpenAPIAccess struct {
	TenantId, Code, Key     string
	RegistrationId, TokenId int64
	Public                  bool
	OpenAPIScope
}
