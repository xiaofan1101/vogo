package v1

import (
	systemapi "vogo/api/admin/system"
)

type RegistrationItem struct {
	systemapi.OpenAPIPermission
	// NameZh、NameEn 是登记的中英文名称原文（没有登记时是内置的默认名称），编辑时用；列表显示用按请求语言选好的 Name。
	NameZh    string `json:"nameZh"`
	NameEn    string `json:"nameEn"`
	Id        int64  `json:"id,string"`
	Status    int    `json:"status"`
	AuthMode  string `json:"authMode"`
	PublicKey string `json:"publicKey"`
	// DeveloperVisible 是开发者可申请：出现在开发者门户的文档和申请清单里。
	DeveloperVisible bool   `json:"developerVisible"`
	Remark           string `json:"remark"`
	systemapi.OpenAPIScope
	systemapi.OpenAPIScopeNames
}

type Option struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

type Fields struct {
	Code     string `json:"code" v:"required|max-length:128#openapi.code_required|openapi.code_too_long"`
	Name     string `json:"name" v:"required|max-length:100#openapi.name_required|openapi.name_too_long"`
	NameEn   string `json:"nameEn" v:"max-length:150#openapi.name_en_too_long"`
	AuthMode string `json:"authMode" v:"required|in:token,public#openapi.auth_mode_required|openapi.auth_mode_invalid"`
	Status   int    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
	// DeveloperVisible 是开发者可申请。
	DeveloperVisible bool `json:"developerVisible"`
	systemapi.OpenAPIScopeInput
}
