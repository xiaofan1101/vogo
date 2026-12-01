package generator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"

	"vogo/hack/cli/parser"
)

// GenColumn 模板中使用的列配置（从 masterColumns JSON 解析）
type GenColumn struct {
	Name         string      `json:"name"`
	Dc           string      `json:"dc"`
	DataType     string      `json:"dataType"`
	SqlType      string      `json:"sqlType"`
	Length       int64       `json:"length"`
	IsAllowNull  string      `json:"isAllowNull"`
	DefaultValue interface{} `json:"defaultValue"`
	GoName       string      `json:"goName"`
	GoType       string      `json:"goType"`
	TsName       string      `json:"tsName"`
	TsType       string      `json:"tsType"`
	IsEdit       bool        `json:"isEdit"`
	Required     bool        `json:"required"`
	Unique       bool        `json:"unique"`
	FormMode     string      `json:"formMode"`
	FormRole     string      `json:"formRole"`
	FormGridSpan int         `json:"formGridSpan"`
	DictType     interface{} `json:"dictType"`
	IsList       bool        `json:"isList"`
	IsExport     bool        `json:"isExport"`
	IsSort       bool        `json:"isSort"`
	IsQuery      bool        `json:"isQuery"`
	QueryWhere   string      `json:"queryWhere"`
	Align        string      `json:"align"`
	Width        int64       `json:"width"`
	IsPrimary    bool        `json:"isPrimary"`
}

// TplDataV2 模板数据（v2，基于 masterColumns 配置）
type TplDataV2 struct {
	Table        string
	Module       string
	Comment      string
	Schema       string
	EntityName   string
	VarName      string
	ModulePath   string
	ShortTable   string
	GenType      int
	Options      map[string]interface{}
	AllColumns   []GenColumn
	EditColumns  []GenColumn // isEdit=true
	ListColumns  []GenColumn // isList=true
	QueryColumns []GenColumn // isQuery=true
	SortColumns  []GenColumn // isSort=true
	HasStatus    bool        // 是否有 status 字段
	HasGTime     bool
	HasGJSON     bool
}

// BuildTplDataV2 构建 V2 模板数据（基于 masterColumns JSON）
func BuildTplDataV2(tableName, moduleName, comment, schemaName string, genType int, optionsJson string, masterColumnsJson string) (TplDataV2, error) {
	// 解析 masterColumns JSON
	var allColumns []GenColumn
	if masterColumnsJson != "" {
		if err := json.Unmarshal([]byte(masterColumnsJson), &allColumns); err != nil {
			return TplDataV2{}, fmt.Errorf("解析 masterColumns JSON 失败: %w", err)
		}
	}

	// 解析 options JSON
	var options map[string]interface{}
	if optionsJson != "" {
		if err := json.Unmarshal([]byte(optionsJson), &options); err != nil {
			return TplDataV2{}, fmt.Errorf("解析 options JSON 失败: %w", err)
		}
	}

	// 计算 EntityName、VarName、ShortTable
	entityName := SnakeToPascal(tableName)
	shortTable := tableName
	if strings.HasPrefix(tableName, moduleName+"_") {
		shortTable = strings.TrimPrefix(tableName, moduleName+"_")
	}

	// 按条件过滤列
	var editColumns, listColumns, queryColumns, sortColumns []GenColumn
	hasStatus := false
	hasGTime := false
	hasGJSON := false
	for _, col := range allColumns {
		if col.Name == "status" {
			hasStatus = true
		}
		if strings.Contains(col.GoType, "gtime.Time") {
			hasGTime = true
		}
		if strings.Contains(col.GoType, "gjson.Json") {
			hasGJSON = true
		}
		if col.IsEdit {
			editColumns = append(editColumns, col)
		}
		if col.IsList {
			listColumns = append(listColumns, col)
		}
		if col.IsQuery {
			queryColumns = append(queryColumns, col)
		}
		if col.IsSort {
			sortColumns = append(sortColumns, col)
		}
	}

	return TplDataV2{
		Table:        tableName,
		Module:       moduleName,
		Comment:      comment,
		Schema:       schemaName,
		EntityName:   entityName,
		VarName:      PascalToCamel(entityName),
		ModulePath:   moduleName,
		ShortTable:   shortTable,
		GenType:      genType,
		Options:      options,
		AllColumns:   allColumns,
		EditColumns:  editColumns,
		ListColumns:  listColumns,
		QueryColumns: queryColumns,
		SortColumns:  sortColumns,
		HasStatus:    hasStatus,
		HasGTime:     hasGTime,
		HasGJSON:     hasGJSON,
	}, nil
}

// Config 生成器配置
type Config struct {
	Table     string
	Module    string
	Comment   string
	Schema    string
	TableInfo *parser.TableInfo
}

// TplData 模板数据
type TplData struct {
	Config
	EntityName string
	VarName    string
	ModulePath string
	ShortTable string
	Columns    []parser.Column
	BizColumns []parser.Column
}

var commonFields = map[string]bool{
	"id": true, "tenant_id": true, "status": true, "sort": true,
	"remark": true, "created_by": true, "updated_by": true, "deleted_by": true,
	"created_at": true, "updated_at": true, "deleted_at": true,
}

var treeFields = map[string]bool{
	"pid": true, "level": true, "tree_path": true,
}

// BuildTplData 构建模板数据
func BuildTplData(cfg Config) TplData {
	entityName := SnakeToPascal(cfg.Table)
	shortTable := cfg.Table
	if strings.HasPrefix(cfg.Table, cfg.Module+"_") {
		shortTable = strings.TrimPrefix(cfg.Table, cfg.Module+"_")
	}

	var bizColumns []parser.Column
	if cfg.TableInfo != nil {
		for _, col := range cfg.TableInfo.Columns {
			if !commonFields[col.Name] && !treeFields[col.Name] {
				bizColumns = append(bizColumns, col)
			}
		}
	}

	var columns []parser.Column
	if cfg.TableInfo != nil {
		columns = cfg.TableInfo.Columns
	}

	return TplData{
		Config:     cfg,
		EntityName: entityName,
		VarName:    PascalToCamel(entityName),
		ModulePath: cfg.Module,
		ShortTable: shortTable,
		Columns:    columns,
		BizColumns: bizColumns,
	}
}

// textFieldMaxLength 是不限长的文本列（text 等，列宽为 0）在生成的请求结构体里的长度上限。
const textFieldMaxLength = 65535

// stringFieldMaxLength 返回字符串字段的长度上限：有列宽按列宽，否则取 textFieldMaxLength。
func stringFieldMaxLength(col GenColumn) int64 {
	if col.Length > 0 {
		return col.Length
	}
	return textFieldMaxLength
}

// queryBoundTag 返回查询字段的校验标签：字符串字段按列宽限长。字段说明在服务端已拒绝引号、反引号等字符。
func queryBoundTag(col GenColumn) string {
	if col.GoType != "string" {
		return ""
	}
	limit := stringFieldMaxLength(col)
	return fmt.Sprintf(` v:"max-length:%d#%s不能超过%d个字符"`, limit, col.Dc, limit)
}

// editBoundTag 返回编辑字段的校验标签：必填规则与字符串长度上限合在一个 v 标签里。
func editBoundTag(col GenColumn) string {
	var rules, messages []string
	if col.Required {
		rules, messages = append(rules, "required"), append(messages, col.Dc+"不能为空")
	}
	if col.GoType == "string" {
		limit := stringFieldMaxLength(col)
		rules, messages = append(rules, fmt.Sprintf("max-length:%d", limit)), append(messages, fmt.Sprintf("%s不能超过%d个字符", col.Dc, limit))
	}
	if len(rules) == 0 {
		return ""
	}
	return fmt.Sprintf(` v:"%s#%s"`, strings.Join(rules, "|"), strings.Join(messages, "|"))
}

// newFuncMap 创建模板函数映射
func newFuncMap() template.FuncMap {
	return template.FuncMap{
		"queryBoundTag": queryBoundTag,
		"editBoundTag":  editBoundTag,
		"toPascal":      SnakeToPascal,
		"toCamel":       func(s string) string { return PascalToCamel(SnakeToPascal(s)) },
		"toSnake":       func(s string) string { return s },
		"lower":         strings.ToLower,
		"upper":         strings.ToUpper,
		// V2 模板函数
		"hasDictType": func(dt interface{}) bool {
			if dt == nil {
				return false
			}
			switch v := dt.(type) {
			case string:
				return v != "" && v != "0"
			case float64:
				return v != 0
			case int:
				return v != 0
			default:
				return false
			}
		},
		"isSelectFormMode": func(fm string) bool {
			switch fm {
			case "Radio", "Checkbox", "Select", "SelectMultiple", "TreeSelect", "Cascader":
				return true
			}
			return false
		},
	}
}

// RenderTemplate 渲染模板到文件
func RenderTemplate(tplPath, outputPath string, data interface{}) error {
	tplContent, err := os.ReadFile(tplPath)
	if err != nil {
		return fmt.Errorf("读取模板失败 %s: %w", tplPath, err)
	}

	funcMap := newFuncMap()

	tmpl, err := template.New(filepath.Base(tplPath)).Funcs(funcMap).Parse(string(tplContent))
	if err != nil {
		return fmt.Errorf("解析模板失败: %w", err)
	}

	var buf bytes.Buffer
	if err = tmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("渲染模板失败: %w", err)
	}

	if err = os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return err
	}

	return os.WriteFile(outputPath, buf.Bytes(), 0644)
}

// RenderTemplateToString 渲染模板为字符串（不写入文件）
func RenderTemplateToString(tplPath string, data interface{}) (string, error) {
	tplContent, err := os.ReadFile(tplPath)
	if err != nil {
		return "", fmt.Errorf("读取模板失败 %s: %w", tplPath, err)
	}

	funcMap := newFuncMap()

	tmpl, err := template.New(filepath.Base(tplPath)).Funcs(funcMap).Parse(string(tplContent))
	if err != nil {
		return "", fmt.Errorf("解析模板失败: %w", err)
	}

	var buf bytes.Buffer
	if err = tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("渲染模板失败: %w", err)
	}

	return buf.String(), nil
}

// SnakeToPascal admin_user -> AdminUser
func SnakeToPascal(s string) string {
	parts := strings.Split(s, "_")
	for i, part := range parts {
		if len(part) > 0 {
			runes := []rune(part)
			runes[0] = unicode.ToUpper(runes[0])
			parts[i] = string(runes)
		}
	}
	return strings.Join(parts, "")
}

// PascalToCamel AdminUser -> adminUser
func PascalToCamel(s string) string {
	if len(s) == 0 {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}
