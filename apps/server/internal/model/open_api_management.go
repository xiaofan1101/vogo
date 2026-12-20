package model

type OpenAPIScope struct {
	ConfigAppId         int64    `json:"configAppId,string"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId,string"`
	NamespaceScopes     []string `json:"namespaceScopes"`
	JobId               int64    `json:"jobId,string"`
}

type OpenAPIRegistrationCreateInput struct {
	Code, Name, NameEn, AuthMode, Remark string
	Status                               int
	OpenAPIScope
}

type OpenAPIRegistrationUpdateInput struct {
	Id int64
	OpenAPIRegistrationCreateInput
}

type OpenAPITokenCreateInput struct {
	RoleId                  int64
	Name, ExpiresAt, Remark string
	Status                  int
	OpenAPIScope
}

type OpenAPITokenUpdateInput struct {
	Id int64
	OpenAPITokenCreateInput
}

type OpenAPIRegistrationItem struct {
	OpenAPIPermission
	// NameZh、NameEn 是登记的中英文名称原文（没有登记时是内置的默认名称），编辑时用；列表显示用按请求语言选好的 Name。
	NameZh    string `json:"nameZh"`
	NameEn    string `json:"nameEn"`
	Id        int64  `json:"id,string"`
	Status    int    `json:"status"`
	AuthMode  string `json:"authMode"`
	PublicKey string `json:"publicKey"`
	Remark    string `json:"remark"`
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
	// TenantInMaintenance 是租户在维护中：读请求照常，但不写令牌的最近使用时间、配置中心的客户端实例这些附带记录。
	TenantInMaintenance bool
	OpenAPIScope
}
