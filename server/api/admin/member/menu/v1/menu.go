package v1

import (
	memberapi "vogo/api/admin/member"
)

type Item struct {
	memberapi.AuditInfo
	Id       int64  `json:"id,string"`
	Pid      int64  `json:"pid,string"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Icon     string `json:"icon"`
	MenuType string `json:"menuType"`
	External bool   `json:"external"`
	Status   int    `json:"status"`
	Sort     int    `json:"sort"`
	Remark   string `json:"remark"`
}

type Fields struct {
	Pid      int64  `json:"pid"`
	Name     string `json:"name" v:"required|max-length:100#member.menu_name_required|member.menu_name_too_long"`
	Path     string `json:"path" v:"required|max-length:512#member.menu_path_required|member.menu_path_too_long"`
	Icon     string `json:"icon" v:"max-length:100#member.menu_icon_too_long"`
	MenuType string `json:"menuType" d:"menu" v:"in:menu,link#member.menu_type_invalid"`
	External bool   `json:"external"`
	Status   int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
