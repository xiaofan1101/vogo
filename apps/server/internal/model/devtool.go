package model

import "github.com/gogf/gf/v2/encoding/gjson"

type GenTableListInput struct {
	TableName string
}

type GenTableItem struct {
	TableName    string
	TableComment string
}

type GenSchemaItem struct {
	SchemaName string
}

type GenColumnListInput struct {
	TableName string
	Schema    string
}

type GenColumnItem struct {
	Name       string
	Type       string
	SqlType    string
	Length     int64
	GoType     string
	TsType     string
	Comment    string
	IsNullable bool
	IsPrimary  bool
	Index      string
}

type GenCreateTableInput struct {
	SchemaName   string
	TableName    string
	TableComment string
	Columns      []GenCreateTableColumn
}

type GenCreateTableColumn struct {
	Name         string
	SqlType      string
	Comment      string
	IsPrimary    bool
	Nullable     bool
	DefaultValue string
}

type GenCreateTableOutput struct {
	TableName string
}

type GenCodesListInput struct {
	Page      int
	PageSize  int
	GenType   int
	VarName   string
	GenStatus int
}

type GenCodesItem struct {
	Id           int64
	GenType      int
	GenTemplate  int
	VarName      string
	DbName       string
	TableName    string
	TableComment string
	ModuleName   string
	BusinessName string
	GenStatus    int
	CreatedAt    string
}

type GenCodesListOutput struct {
	Items []GenCodesItem
	Total int
}

type GenDetailOutput struct {
	Id            int64
	GenType       int
	GenTemplate   int
	VarName       string
	Options       *gjson.Json
	DbName        string
	TableName     string
	TableComment  string
	ModuleName    string
	BusinessName  string
	SchemaName    string
	MasterColumns *gjson.Json
	GenStatus     int
	CreatedAt     string
}

type GenCodesEditInput struct {
	Id            int64
	GenType       int
	GenTemplate   int
	VarName       string
	DbName        string
	TableName     string
	TableComment  string
	ModuleName    string
	BusinessName  string
	SchemaName    string
	Options       string
	MasterColumns string
	Remark        string
}

type GenCodesEditOutput struct {
	Id int64
}

type GenSyncColumnsInput struct {
	Id    int64
	Reset bool
}

type GenPreviewOutput struct {
	Files []GenPreviewFile
}

type GenPreviewFile struct {
	Name    string
	Path    string
	Content string
}

type GenExecuteOutput struct {
	Files []string
}

type GenSelectOption struct {
	Value interface{}
	Label string
}

type GenSelectsOutput struct {
	GenTypes    []GenSelectOption
	FormModes   []GenSelectOption
	FormRoles   []GenSelectOption
	QueryWheres []GenSelectOption
	TableAligns []GenSelectOption
	DictTypes   []GenSelectOption
}
