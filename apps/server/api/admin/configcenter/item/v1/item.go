package v1

import (
	configcenterapi "vogo/api/admin/configcenter"
)

type ConfigItem struct {
	configcenterapi.AuditInfo
	Id         int64  `json:"id,string"`
	Key        string `json:"key"`
	Value      string `json:"value"`
	ValueType  string `json:"valueType"`
	IsSecret   bool   `json:"isSecret"`
	HasValue   bool   `json:"hasValue"`
	Status     int    `json:"status"`
	Remark     string `json:"remark"`
	ChangeType string `json:"changeType"`
}

type ImportItem struct {
	Key       string `json:"key" v:"max-length:256#config_center.item_key_too_long"`
	Value     string `json:"value" v:"max-length:65536#config_center.item_value_too_long"`
	ValueType string `json:"valueType" v:"max-length:16#config_center.item_value_type_invalid"`
	IsSecret  bool   `json:"isSecret"`
	Remark    string `json:"remark" v:"max-length:500#config_center.item_remark_too_long"`
}

type Fields struct {
	NamespaceId int64  `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	Key         string `json:"key" v:"required|max-length:256#config_center.item_key_required|config_center.item_key_too_long"`
	Value       string `json:"value" v:"max-length:65536#config_center.item_value_too_long"`
	ValueType   string `json:"valueType" d:"string" v:"max-length:16#config_center.item_value_type_invalid"`
	IsSecret    bool   `json:"isSecret"`
	KeepSecret  bool   `json:"keepSecret"`
	Status      int    `json:"status" d:"1"`
	Remark      string `json:"remark" v:"max-length:500#config_center.item_remark_too_long"`
}
