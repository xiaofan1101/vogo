package model

// DictTransfer 是字典导出文件的内容，导入时使用同一结构。
type DictTransfer struct {
	Dictionaries []DictTransferType `json:"dictionaries"`
}

// DictTransferType 按编码识别字典；校验规则与字典编辑表单一致。
type DictTransferType struct {
	Type   string             `json:"type" v:"required|regex:^[a-z][a-z0-9_]{0,63}$#字典类型编码不能为空|字典类型编码只能包含小写字母、数字和下划线，以字母开头，最长 64 位"`
	Name   string             `json:"name" v:"required|max-length:64#字典名称不能为空|字典名称最长 64 个字符"`
	Status int                `json:"status" v:"in:1,2#状态值无效"`
	Sort   int                `json:"sort"`
	Remark string             `json:"remark" v:"max-length:500#备注最长 500 个字符"`
	Items  []DictTransferItem `json:"items"`
}

// DictTransferItem 按值识别字典项；校验规则与字典项编辑表单一致。
type DictTransferItem struct {
	Label     string `json:"label" v:"required|max-length:128#字典标签不能为空|字典标签最长 128 个字符"`
	Value     string `json:"value" v:"required|max-length:128#字典值不能为空|字典值最长 128 个字符"`
	CssClass  string `json:"cssClass" v:"max-length:128#样式最长 128 个字符"`
	ListClass string `json:"listClass" v:"max-length:128#回显样式最长 128 个字符"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status" v:"in:1,2#状态值无效"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark" v:"max-length:500#备注最长 500 个字符"`
}

// DictImportResult 汇总本次导入保存的字典与字典项数量。
type DictImportResult struct {
	Types int
	Items int
}
