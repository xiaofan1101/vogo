package v1

type CreateTableColumn struct {
	Name         string `json:"name" v:"required|max-length:63#devtool.column_name_required|devtool.column_name_too_long"`
	SqlType      string `json:"sqlType" v:"required|max-length:64#devtool.column_type_required|devtool.column_type_too_long"`
	Comment      string `json:"comment" v:"max-length:1024#devtool.column_comment_max"`
	IsMultiValue bool   `json:"isMultiValue" dc:"jsonb 多值列，建表时自动建立 GIN 索引"`
	IsPrimary    bool   `json:"isPrimary"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue" v:"max-length:1024#devtool.default_value_too_long"`
}

type Item struct {
	Id           int64  `json:"id,string"`
	GenType      int    `json:"genType"`
	GenTemplate  int    `json:"genTemplate"`
	VarName      string `json:"varName"`
	DbName       string `json:"dbName"`
	TableName    string `json:"tableName"`
	TableComment string `json:"tableComment"`
	ModuleName   string `json:"moduleName"`
	BusinessName string `json:"businessName"`
	GenStatus    int    `json:"genStatus"`
	CreatedAt    string `json:"createdAt"`
}

type PreviewFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

type SelectOption struct {
	Value interface{} `json:"value"`
	Label string      `json:"label"`
}

type ReferenceTableOption struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	IsTree bool   `json:"isTree"`
}

type Fields struct {
	GenType       int    `json:"genType" v:"required#devtool.gen_type_required"`
	GenTemplate   int    `json:"genTemplate"`
	DbName        string `json:"dbName" v:"max-length:128#devtool.db_name_too_long" d:"default"`
	TableName     string `json:"tableName" v:"required|max-length:46#devtool.table_name_required|devtool.table_name_rule"`
	TableComment  string `json:"tableComment" v:"max-length:255#devtool.table_comment_max_255"`
	ModuleName    string `json:"moduleName" v:"required|max-length:64#devtool.module_name_required|devtool.module_name_too_long"`
	BusinessName  string `json:"businessName" v:"required|max-length:64#devtool.business_name_required|devtool.business_name_too_long"`
	SchemaName    string `json:"schemaName" v:"max-length:64#devtool.schema_too_long" d:"shared"`
	Options       string `json:"options" v:"required|max-length:524288#devtool.options_required|devtool.options_too_long"`
	MasterColumns string `json:"masterColumns" v:"max-length:524288#devtool.columns_config_too_long"`
	Remark        string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
