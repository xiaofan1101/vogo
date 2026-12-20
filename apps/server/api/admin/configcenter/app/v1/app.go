package v1

import (
	configcenterapi "vogo/api/admin/configcenter"
)

type Item struct {
	configcenterapi.AuditInfo
	Id          int64  `json:"id,string"`
	AppId       string `json:"appId"`
	Name        string `json:"name"`
	Owner       string `json:"owner"`
	Description string `json:"description"`
	Status      int    `json:"status"`
}

type Fields struct {
	AppId       string `json:"appId" v:"required|max-length:64#config_center.app_code_required|config_center.app_code_too_long"`
	Name        string `json:"name" v:"required|max-length:128#config_center.app_name_required|config_center.app_name_too_long"`
	Owner       string `json:"owner" v:"max-length:128#config_center.app_owner_too_long"`
	Description string `json:"description" v:"max-length:2000#config_center.app_description_too_long"`
	Status      int    `json:"status" d:"1"`
}
