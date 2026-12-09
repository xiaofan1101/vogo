package generator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
	"unicode"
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

// TplData 模板数据（基于 masterColumns 配置）
type TplData struct {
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
	EditColumns  []GenColumn  // isEdit=true 的字段，不含主键 id：主键总在编辑请求里，不随可编辑配置
	ListColumns  []GenColumn  // isList=true：表格里显示的列
	ItemColumns  []GenColumn  // 列表项里主键以外的字段：列表项总带主键 id（编辑、删除、状态开关按它调接口），其余字段按 isList
	QueryColumns []GenColumn  // isQuery=true
	SortColumns  []GenColumn  // isSort=true
	HasStatus    bool         // 是否生成状态开关、状态接口和状态按钮：有名为 status 的整数或布尔列
	Status       StatusSwitch // HasStatus 时 status 列的开关取值和类型
	HasGTime     bool
	HasGJSON     bool
	Keys         Keys // 生成的接口复用的通用提示编码
}

// PrimaryKeyName 是生成代码要求的主键列名：列表项、详情和编辑都按它传记录，主键检查也按它。
const PrimaryKeyName = "id"

// BuildTplData 构建模板数据（基于 masterColumns JSON）
func BuildTplData(tableName, moduleName, comment, schemaName string, genType int, optionsJson string, masterColumnsJson string) (TplData, error) {
	// 解析 masterColumns JSON
	var allColumns []GenColumn
	if masterColumnsJson != "" {
		if err := json.Unmarshal([]byte(masterColumnsJson), &allColumns); err != nil {
			return TplData{}, fmt.Errorf("解析 masterColumns JSON 失败: %w", err)
		}
	}

	// 解析 options JSON
	var options map[string]interface{}
	if optionsJson != "" {
		if err := json.Unmarshal([]byte(optionsJson), &options); err != nil {
			return TplData{}, fmt.Errorf("解析 options JSON 失败: %w", err)
		}
	}

	// 计算 EntityName、VarName、ShortTable
	entityName := SnakeToPascal(tableName)
	shortTable := tableName
	if strings.HasPrefix(tableName, moduleName+"_") {
		shortTable = strings.TrimPrefix(tableName, moduleName+"_")
	}

	// 按条件过滤列
	var editColumns, listColumns, itemColumns, queryColumns, sortColumns []GenColumn
	var status StatusSwitch
	hasStatus := false
	hasGTime := false
	hasGJSON := false
	for _, col := range allColumns {
		if col.Name == "status" {
			status, hasStatus = statusSwitchOf(col)
		}
		if strings.Contains(col.GoType, "gtime.Time") {
			hasGTime = true
		}
		if strings.Contains(col.GoType, "gjson.Json") {
			hasGJSON = true
		}
		// 编辑请求、详情和 model 总带主键 Id（新增时为空、编辑时按它更新），主键不再作为可编辑字段，否则会生成两个 Id。
		if col.IsEdit && col.Name != PrimaryKeyName {
			editColumns = append(editColumns, col)
		}
		// 创建人、修改人和时间由列表项的审计信息统一返回、显示在列表末尾，不再作为普通列。
		if col.IsList && !auditColumns[col.Name] {
			listColumns = append(listColumns, col)
			if col.Name != PrimaryKeyName {
				itemColumns = append(itemColumns, col)
			}
		}
		if col.IsQuery {
			queryColumns = append(queryColumns, col)
		}
		if col.IsSort {
			sortColumns = append(sortColumns, col)
		}
	}

	return TplData{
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
		ListColumns:  statusAndSortLast(listColumns),
		ItemColumns:  itemColumns,
		QueryColumns: queryColumns,
		SortColumns:  sortColumns,
		HasStatus:    hasStatus,
		Status:       status,
		HasGTime:     hasGTime,
		HasGJSON:     hasGJSON,
		Keys:         commonKeys,
	}, nil
}

// statusAndSortLast 把状态列、排序列依次挪到列表末尾（审计列之前），与其他管理列表的列顺序一致。
func statusAndSortLast(columns []GenColumn) []GenColumn {
	ordered := make([]GenColumn, 0, len(columns))
	var tail []GenColumn
	for _, name := range []string{"status", "sort"} {
		for _, col := range columns {
			if col.Name == name {
				tail = append(tail, col)
			}
		}
	}
	for _, col := range columns {
		if col.Name != "status" && col.Name != "sort" {
			ordered = append(ordered, col)
		}
	}
	return append(ordered, tail...)
}

// 列表列宽的范围（像素），与前端列表约定一致；没有配置列宽时用默认值。
const (
	minListColumnWidth     = 50
	maxListColumnWidth     = 360
	defaultListColumnWidth = 150
)

// listColumnWidth 返回列表列的像素宽度：没有配置时用默认值，超出范围时取最近的边界。
func listColumnWidth(width int64) int64 {
	if width <= 0 {
		return defaultListColumnWidth
	}
	return min(max(width, minListColumnWidth), maxListColumnWidth)
}

// auditColumns 是列表项审计信息（AuditInfo）里的列。
var auditColumns = map[string]bool{"created_by": true, "created_at": true, "updated_by": true, "updated_at": true}

// textFieldMaxLength 是不限长的文本列（text 等，列宽为 0）在生成的请求结构体里的长度上限。
const textFieldMaxLength = 65535

// stringFieldMaxLength 返回字符串字段的长度上限：有列宽按列宽，否则取 textFieldMaxLength。
func stringFieldMaxLength(col GenColumn) int64 {
	if col.Length > 0 {
		return col.Length
	}
	return textFieldMaxLength
}

// 整数列的开关按项目统一的状态值取值（与 sys_common_status 一致）：开 = 1（启用）、关 = 2（停用）；bool 列的开关仍是 true/false。
const (
	switchOnValue  = 1
	switchOffValue = 2
)

// intSwitchLiteral 返回整数列开关的某个取值在生成的 TS 里的写法：int 写成数字；int64 在前端按字符串传（与雪花 ID 一致），
// 写成字符串字面量。不是整数列返回空串，模板据此不给开关加取值属性。
func intSwitchLiteral(col GenColumn, value int) string {
	switch col.GoType {
	case "int":
		return strconv.Itoa(value)
	case "int64":
		return "'" + strconv.Itoa(value) + "'"
	}
	return ""
}

// StatusSwitch 是列表页状态开关和状态接口（StatusReq、service 的 SetStatus、前端的 set…StatusApi）按 status 列类型取的值，
// 前后端都用这一份：开关比较、切换后提交的值和各层参数的类型一致。
type StatusSwitch struct {
	GoType string // 状态接口参数的 Go 类型，与列一致
	TsType string // 前端状态参数的类型：int64 在前端按字符串传
	On     string // 开的取值在生成的 TS 里的写法
	Off    string // 关的取值在生成的 TS 里的写法
	Rule   string // 状态接口参数的校验标签
}

// statusSwitchOf 按 status 列的类型给出开关取值：整数列开 = 1、关 = 2（int64 写成字符串），布尔列开 = true、关 = false。
// 其他类型没有开、关两个值，返回 false：不生成状态开关、状态接口和状态按钮。
func statusSwitchOf(col GenColumn) (StatusSwitch, bool) {
	switch col.GoType {
	case "bool":
		return StatusSwitch{GoType: "bool", TsType: "boolean", On: "true", Off: "false", Rule: statusRule("boolean")}, true
	case "int", "int64":
		tsType := "number"
		if col.GoType == "int64" {
			tsType = "string"
		}
		return StatusSwitch{
			GoType: col.GoType,
			TsType: tsType,
			On:     intSwitchLiteral(col, switchOnValue),
			Off:    intSwitchLiteral(col, switchOffValue),
			Rule:   statusRule(fmt.Sprintf("in:%d,%d", switchOnValue, switchOffValue)),
		}, true
	}
	return StatusSwitch{}, false
}

// statusRule 返回状态接口参数的校验标签：必填，取值按 valueRule 校验。
func statusRule(valueRule string) string {
	return "required|" + valueRule + "#" + commonKeys.StatusRequired + "|" + commonKeys.StatusInvalid
}

// newFormDefaults 返回新增表单的初值：整数开关默认开（1，sys_common_status 的默认项是启用），否则开关显示「关」、
// 提交的却是空值，后端整数字段收到 0。没有整数开关时是空对象。
func newFormDefaults(columns []GenColumn) string {
	var fields []string
	for _, col := range columns {
		if col.FormMode != "Switch" {
			continue
		}
		if value := intSwitchLiteral(col, switchOnValue); value != "" {
			fields = append(fields, col.TsName+": "+value)
		}
	}
	if len(fields) == 0 {
		return "{}"
	}
	return "{ " + strings.Join(fields, ", ") + " }"
}

// newFuncMap 创建模板函数映射
func newFuncMap() template.FuncMap {
	return template.FuncMap{
		"queryBoundTag":   queryBoundTag,
		"editBoundTag":    editBoundTag,
		"newFormDefaults": newFormDefaults,
		"webTitleKey":     webTitleKey,
		"webFieldKey":     webFieldKey,
		"switchOn":        func(col GenColumn) string { return intSwitchLiteral(col, switchOnValue) },
		"switchOff":       func(col GenColumn) string { return intSwitchLiteral(col, switchOffValue) },
		"toPascal":        SnakeToPascal,
		"toCamel":         func(s string) string { return PascalToCamel(SnakeToPascal(s)) },
		"toSnake":         func(s string) string { return s },
		"lower":           strings.ToLower,
		"upper":           strings.ToUpper,
		// vueText 写出 Vue 模板里显示一条文字的插值 {{ $t('编码') }}：Go 模板的分隔符也是 {{ }}，不能直接写在模板里。
		"vueText":         func(key string) string { return "{{ $t('" + key + "') }}" },
		"listColumnWidth": listColumnWidth,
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
