package v1

import (
	memberapi "vogo/api/admin/member"
)

type Item struct {
	memberapi.AuditInfo
	Id      int64    `json:"id,string"`
	Name    string   `json:"name"`
	Code    string   `json:"code"`
	Status  int      `json:"status"`
	Sort    int      `json:"sort"`
	Remark  string   `json:"remark"`
	MenuIds []string `json:"menuIds"`
}

type Fields struct {
	Name    string  `json:"name" v:"required|max-length:100#member.group_name_required|member.group_name_too_long"`
	Code    string  `json:"code" v:"required|max-length:64#member.group_code_required|member.group_code_too_long"`
	Status  int     `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort    *int    `json:"sort"`
	Remark  string  `json:"remark" v:"max-length:500#common.remark_too_long"`
	MenuIds []int64 `json:"menuIds" v:"max-length:1000#member.menus_too_many"`
}
