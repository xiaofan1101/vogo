package model

type AppConfigListInput struct {
	Page      int
	PageSize  int
	ConfigKey string
}

type AppConfigListOutput struct {
	Items []AppConfigItem
	Total int
}

type AppConfigItem struct {
	AuditInfo
	Id          int64
	ConfigKey   string
	ConfigValue string
	ValueType   string
	Status      int
	Sort        int
	Remark      string
}

type AppConfigEditInput struct {
	Id          int64
	ConfigKey   string
	ConfigValue string
	ValueType   string
	Status      int
	Sort        int
	Remark      string
}
