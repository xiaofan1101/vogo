package model

// DictTransfer 是字典导出文件的内容，导入时使用同一结构。
type DictTransfer struct {
	Dictionaries []DictTransferType `json:"dictionaries"`
}

// DictTransferType 按编码识别字典；校验规则与字典编辑表单一致。
type DictTransferType struct {
	Type   string             `json:"type" v:"required|regex:^[a-z][a-z0-9_]{0,63}$#dict.type_code_required|dict.type_code_format"`
	Name   string             `json:"name" v:"required|max-length:64#dict.name_required|dict.name_too_long"`
	Status int                `json:"status" v:"in:1,2#common.status_invalid"`
	Sort   int                `json:"sort"`
	Remark string             `json:"remark" v:"max-length:500#common.remark_too_long"`
	Items  []DictTransferItem `json:"items"`
}

// DictTransferItem 按值识别字典项；校验规则与字典项编辑表单一致。
type DictTransferItem struct {
	Label     string `json:"label" v:"required|max-length:128#dict.label_required|dict.label_too_long"`
	Value     string `json:"value" v:"required|max-length:128#dict.value_required|dict.value_too_long"`
	CssClass  string `json:"cssClass" v:"max-length:128#dict.css_class_too_long"`
	ListClass string `json:"listClass" v:"max-length:128#dict.list_class_too_long"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status" v:"in:1,2#common.status_invalid"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// DictImportResult 汇总本次导入保存的字典与字典项数量。
type DictImportResult struct {
	Types int
	Items int
}
