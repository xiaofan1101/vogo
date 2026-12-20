package v1

import (
	contentapi "vogo/api/admin/content"
)

type Item struct {
	contentapi.AuditInfo
	Id     int64  `json:"id,string"`
	Pid    int64  `json:"pid,string"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Status int    `json:"status"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type Fields struct {
	Pid    int64  `json:"pid"`
	Name   string `json:"name" v:"required|max-length:100#content.category_name_required|content.category_name_too_long"`
	Slug   string `json:"slug" v:"max-length:120#content.category_slug_too_long"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort   *int   `json:"sort"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
