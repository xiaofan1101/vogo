package v1

type Item struct {
	Id              int64  `json:"id,string"`
	AppId           int64  `json:"appId,string"`
	Code            string `json:"code"`
	Name            string `json:"name"`
	RequireApproval bool   `json:"requireApproval"`
	Status          int    `json:"status"`
	Sort            int    `json:"sort"`
}

type Fields struct {
	AppId           int64  `json:"appId" v:"required#config_center.app_id_required"`
	Code            string `json:"code" v:"required|max-length:32#config_center.environment_code_required|config_center.environment_code_too_long"`
	Name            string `json:"name" v:"required|max-length:64#config_center.environment_name_required|config_center.environment_name_too_long"`
	RequireApproval bool   `json:"requireApproval"`
	Status          int    `json:"status" d:"1"`
	Sort            int    `json:"sort"`
}
