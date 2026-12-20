package v1

import (
	systemapi "vogo/api/admin/system"
)

type Item struct {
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
	systemapi.OpenAPIScope
}

type Fields struct {
	Name      string `json:"name" v:"required|max-length:100#openapi.token_name_required|openapi.token_name_too_long"`
	RoleId    int64  `json:"roleId" v:"required|min:1#openapi.role_required|openapi.role_required"`
	Status    int    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	ExpiresAt string `json:"expiresAt" v:"max-length:40#openapi.expires_at_format"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
	systemapi.OpenAPIScopeInput
}
