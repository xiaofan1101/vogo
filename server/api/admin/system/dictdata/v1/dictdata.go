package v1

import (
	systemapi "vogo/api/admin/system"
)

// Item 字典数据项
type Item struct {
	systemapi.AuditInfo
	Id        int64  `json:"id,string"`
	DictType  string `json:"dictType"`
	Label     string `json:"label"`
	Value     string `json:"value"`
	CssClass  string `json:"cssClass"`
	ListClass string `json:"listClass"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark"`
}

// DictOption 字典选项
type DictOption struct {
	Label     string `json:"label"`
	Value     string `json:"value"`
	ListClass string `json:"listClass"`
	CssClass  string `json:"cssClass"`
	IsDefault bool   `json:"isDefault"`
}

type Fields struct {
	DictType  string `json:"dictType" v:"required|max-length:64|regex:^[a-z][a-z0-9_]{0,63}$#dict.type_required|dict.type_code_too_long|dict.type_code_format"`
	Label     string `json:"label" v:"required|max-length:128#dict.label_required|dict.label_too_long"`
	Value     string `json:"value" v:"required|max-length:128#dict.value_required|dict.value_too_long"`
	CssClass  string `json:"cssClass" v:"max-length:128#dict.css_class_too_long"`
	ListClass string `json:"listClass" v:"max-length:128#dict.list_class_too_long"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort      *int   `json:"sort"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
