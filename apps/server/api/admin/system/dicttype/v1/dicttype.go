package v1

import (
	systemapi "vogo/api/admin/system"
)

// Item 字典类型项
type Item struct {
	systemapi.AuditInfo
	Id     int64  `json:"id,string"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Status int    `json:"status"`
	Remark string `json:"remark"`
	// IsBuiltin 内置字典不能删除、改编码或停用；Inherited 是继承的平台字典，只读。
	IsBuiltin bool `json:"isBuiltin"`
	Inherited bool `json:"inherited"`
}

// DictTransferType 导入导出文件里的字典，按编码识别
type DictTransferType struct {
	Type   string             `json:"type" v:"max-length:64#dict.type_code_too_long"`
	Name   string             `json:"name" v:"max-length:64#dict.name_too_long"`
	Status int                `json:"status"`
	Remark string             `json:"remark" v:"max-length:500#common.remark_too_long"`
	Items  []DictTransferItem `json:"items" v:"max-length:1000#dict.import_items_too_many"`
}

// DictTransferItem 导入导出文件里的字典项，按值识别
type DictTransferItem struct {
	Label     string `json:"label" v:"max-length:128#dict.label_too_long"`
	Value     string `json:"value" v:"max-length:128#dict.value_too_long"`
	CssClass  string `json:"cssClass" v:"max-length:128#dict.css_class_too_long"`
	ListClass string `json:"listClass" v:"max-length:128#dict.list_class_too_long"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type Fields struct {
	Name   string `json:"name" v:"required|max-length:64#dict.name_required|dict.name_too_long"`
	Type   string `json:"type" v:"required|max-length:64|regex:^[a-z][a-z0-9_]{0,63}$#dict.type_code_required|dict.type_code_too_long|dict.type_code_format"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
