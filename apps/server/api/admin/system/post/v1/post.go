package v1

import (
	systemapi "vogo/api/admin/system"
)

// Item 岗位项
type Item struct {
	systemapi.AuditInfo
	Id     int64  `json:"id,string"`
	Name   string `json:"name"`
	Code   string `json:"code"`
	Status int    `json:"status"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type Fields struct {
	Name   string `json:"name" v:"required|max-length:64#post.name_required|post.name_too_long"`
	Code   string `json:"code" v:"required|max-length:64#post.code_required|post.code_too_long"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort   *int   `json:"sort"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
