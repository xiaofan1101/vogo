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

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

// GenColumn 模板中使用的列配置（从 masterColumns JSON 解析）
type GenColumn struct {
	Id           int         `json:"id"`
	Index        string      `json:"index"`
	Extra        string      `json:"extra"`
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
	RefTable     string      `json:"refTable"` // 引用的表，见 reference.go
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
	Table           string
	Module          string
	Comment         string
	Schema          string
	EntityName      string
	VarName         string
	ModulePath      string
	ShortTable      string
	Resource        string // 资源码，见 ResourceCode
	GenType         int
	Options         map[string]interface{}
	AllColumns      []GenColumn
	EditColumns     []GenColumn  // 可编辑的业务列，主键和系统维护列不参与表单赋值
	ListColumns     []GenColumn  // isList=true：表格里显示的列
	ItemColumns     []GenColumn  // 列表项里主键以外的字段：列表项总带主键 id（编辑、删除、状态开关按它调接口），其余字段按 isList
	QueryColumns    []GenColumn  // isQuery=true，不含审计列：创建时间区间总走「更多筛选」的 createdFrom/createdTo
	QueryFields     []QueryField // QueryColumns 各自的请求参数、校验和查询条件，见 queryFieldOf
	DefaultOrder    string       // 由生成配置决定，与运行时表头排序无关
	Sortable        []string
	HasManualOrder  bool
	EditManualOrder bool
	RecycleList     []GenColumn  // 回收站列表显示、按关键字搜索的列，见 recycleFieldsOf
	References      []Reference  // 引用别的表 ID 的列，生成的 service 登记到 relations，见 referencesOf
	HasStatus       bool         // 是否生成状态开关、状态接口和状态按钮：有名为 status 的整数或布尔列
	Status          StatusSwitch // HasStatus 时 status 列的开关取值和类型
	HasGTime        bool
	HasGJSON        bool
	Keys            Keys // 生成的接口复用的通用提示编码
}

// PrimaryKeyName 是生成代码要求的主键列名：列表项、详情和编辑都按它传记录，主键检查也按它。
const PrimaryKeyName = "id"

// IsManagedColumn 这些字段由租户上下文、主键分配、审计和软删除逻辑维护，不接受表单写入。
func IsManagedColumn(name string) bool {
	switch name {
	case PrimaryKeyName, "tenant_id", "created_by", "updated_by", "deleted_by", "created_at", "updated_at", "deleted_at", "delete_batch_id":
		return true
	}
	return false
}

// BuildTplData 构建模板数据（基于 masterColumns JSON）
func BuildTplData(tableName, moduleName, comment, schemaName string, genType int, optionsJson string, masterColumnsJson string) (TplData, error) {
	// 解析 masterColumns JSON
	var allColumns []GenColumn
	if masterColumnsJson != "" {
		if err := json.Unmarshal([]byte(masterColumnsJson), &allColumns); err != nil {
			return TplData{}, gerror.Wrap(err, "解析 masterColumns JSON 失败")
		}
	}

	// 解析 options JSON
	var options map[string]interface{}
	if optionsJson != "" {
		if err := json.Unmarshal([]byte(optionsJson), &options); err != nil {
			return TplData{}, gerror.Wrap(err, "解析 options JSON 失败")
		}
	}

	// 计算 EntityName、VarName、ShortTable
	entityName := SnakeToPascal(tableName)
	shortTable := tableName
	if strings.HasPrefix(tableName, moduleName+"_") {
		shortTable = strings.TrimPrefix(tableName, moduleName+"_")
	}

	// 按条件过滤列
	var editColumns, listColumns, itemColumns, queryColumns []GenColumn
	var order []string
	sortable := []string{}
	var manual, editManual bool
	var status StatusSwitch
	hasStatus := false
	for _, col := range allColumns {
		if col.Name == "status" {
			status, hasStatus = statusSwitchOf(col)
		}
		// 编辑请求、详情和 model 总带主键 Id（新增时为空、编辑时按它更新），主键不再作为可编辑字段，否则会生成两个 Id。
		if col.Name == "sort" {
			manual = col.IsList
			editManual = col.IsEdit
			col.Required = false
		}
		if col.IsEdit && !IsManagedColumn(col.Name) {
			editColumns = append(editColumns, col)
		}
		// 创建人、修改人和时间由列表项的审计信息统一返回、显示在列表末尾，不再作为普通列。
		if col.IsList && !auditColumns[col.Name] {
			listColumns = append(listColumns, col)
			if col.Name != PrimaryKeyName {
				itemColumns = append(itemColumns, col)
			}
		}
		if col.IsQuery && !auditColumns[col.Name] {
			queryColumns = append(queryColumns, col)
		}
		if col.IsSort && col.Name != "id" && col.Name != "sort" {
			order = append(order, col.Name+" ASC")
		}
		if col.IsList && (col.Name == "code" || col.Name == "id") {
			sortable = append(sortable, col.TsName)
		}
	}

	// 数字人工顺序优先。没有业务排序列时，新建记录在前。
	defaultOrder := "id DESC"
	if manual || editManual {
		defaultOrder = "sort ASC, id ASC"
	} else if len(order) > 0 {
		defaultOrder = strings.Join(append(order, "id ASC"), ", ")
	}
	data := TplData{
		Table:        tableName,
		Module:       moduleName,
		Comment:      comment,
		Schema:       schemaName,
		EntityName:   entityName,
		VarName:      PascalToCamel(entityName),
		ModulePath:   moduleName,
		ShortTable:   shortTable,
		Resource:     ResourceCode(moduleName, shortTable),
		GenType:      genType,
		Options:      options,
		AllColumns:   allColumns,
		EditColumns:  editColumns,
		ListColumns:  statusAndSortLast(listColumns),
		ItemColumns:  itemColumns,
		QueryColumns: queryColumns,
		DefaultOrder: defaultOrder, Sortable: sortable, HasManualOrder: manual, EditManualOrder: editManual,
		RecycleList: recycleFieldsOf(itemColumns),
		HasStatus:   hasStatus,
		Status:      status,
		HasGTime:    usesGoType("gtime.Time", itemColumns, editColumns),
		HasGJSON:    usesGoType("gjson.Json", itemColumns, editColumns),
		Keys:        commonKeys,
	}
	data.QueryFields = queryFieldsOf(data)
	data.References = referencesOf(data)
	return data, nil
}

// usesGoType 报告接口和 model 里写出的字段（列表项、编辑请求和详情）有没有用到某个类型，决定是否导入它的包：
// 只查询或只在配置里出现的列（审计时间列、时间区间查询的列）不写成这个类型的字段，导入了会编译不过。
func usesGoType(goType string, groups ...[]GenColumn) bool {
	for _, columns := range groups {
		for _, col := range columns {
			if strings.Contains(col.GoType, goType) {
				return true
			}
		}
	}
	return false
}

// ResourceCode 返回生成模块的资源码：模块名加表名（去掉模块前缀），表名里的下划线换成连字符，与项目权限码「全小写、
// 多词用连字符」的写法一致（如 demo:order-item）。权限码前缀（<资源码>:list 等）、回收站资源、字段权限资源和
// 「更多筛选」的资源名都用它。
func ResourceCode(moduleName, shortTable string) string {
	return moduleName + ":" + strings.ReplaceAll(shortTable, "_", "-")
}

// maxRecycleFields 是回收站列表最多显示的业务列数，与手写模块的回收站资源（一般是名称、编码等两三列）一致。
const maxRecycleFields = 3

// recycleSensitiveColumns 是不进回收站列表的列名（名字里带 password、secret、token 的列另外排除）：回收站按列名原样显示、
// 按关键字搜索，不能露出凭证和联系方式。与手写资源的回收站目录排除的列一致。
var recycleSensitiveColumns = map[string]bool{"email": true, "phone": true, "value": true, "field_permissions": true}

// recycleFieldsOf 选出回收站列表显示的列：列表里显示的字符串列（名称、编码、标题这类能认出记录的列），按列表顺序
// 最多 maxRecycleFields 个，跳过敏感列和名字里带 password、secret、token 的列。没有这样的列时回收站只显示删除人和删除时间。
func recycleFieldsOf(items []GenColumn) []GenColumn {
	var fields []GenColumn
	for _, col := range items {
		if len(fields) == maxRecycleFields {
			break
		}
		if col.GoType != "string" || recycleSensitiveColumns[col.Name] || containsAnyWord(col.Name, "password", "secret", "token") {
			continue
		}
		fields = append(fields, col)
	}
	return fields
}

func containsAnyWord(name string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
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

// ListColumnWidth 给导入、同步新增字段和未指定宽度的模板列使用同一套默认值。
// 用户配置的像素宽度优先，保留生成器原有的上下限。
func ListColumnWidth(col GenColumn) int {
	if col.Width > 0 {
		return int(min(max(col.Width, minListColumnWidth), maxListColumnWidth))
	}
	if col.IsPrimary || col.Name == PrimaryKeyName || col.Name == "pid" || strings.HasSuffix(col.Name, "_id") {
		return 200
	}
	switch col.Name {
	case "username", "real_name", "display_name":
		return 160
	case "phone":
		return 140
	case "dept_name", "post_name", "post_names", "created_by", "updated_by", "deleted_by", "created_at", "updated_at", "deleted_at":
		return 180
	case "package_name":
		return 200
	case "name", "tenant_name", "invoice_no":
		return 220
	case "email", "role_names":
		return 240
	case "order_no":
		return 320
	case "remark":
		return 300
	case "sort":
		return 90
	case "status":
		return 100
	}
	switch col.FormMode {
	case consts.FormModeUploadImage, consts.FormModeUploadFile:
		return 100
	case consts.FormModeInputEditor, consts.FormModeInputTextarea:
		return 300
	}
	switch col.GoType {
	case "*gtime.Time":
		return 180
	case "bool":
		return 80
	case "int", "int64", "float64":
		return 100
	}
	return defaultListColumnWidth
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
		"dictTypeName":    dictTypeName,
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
		"listColumnWidth": ListColumnWidth,
		"hasDictType":     hasDictType,
	}
}

// hasDictType 报告字段是否绑定了字典（配置里没选字典时是 0 或空串）。
func hasDictType(dt interface{}) bool {
	return dictTypeName(dt) != ""
}

// dictTypeName 返回字段绑定的字典编码，没有时返回空串。
func dictTypeName(dt interface{}) string {
	switch v := dt.(type) {
	case string:
		if v == "0" {
			return ""
		}
		return strings.TrimSpace(v)
	case float64:
		if v != 0 {
			return fmt.Sprint(v)
		}
	case int:
		if v != 0 {
			return fmt.Sprint(v)
		}
	}
	return ""
}

// RenderTemplateToString 渲染模板为字符串（不写入文件）
func RenderTemplateToString(tplPath string, data interface{}) (string, error) {
	tplContent, err := os.ReadFile(tplPath)
	if err != nil {
		return "", gerror.Wrapf(err, "读取模板失败 %s", tplPath)
	}

	funcMap := newFuncMap()

	tmpl, err := template.New(filepath.Base(tplPath)).Funcs(funcMap).Parse(string(tplContent))
	if err != nil {
		return "", gerror.Wrap(err, "解析模板失败")
	}

	var buf bytes.Buffer
	if err = tmpl.Execute(&buf, data); err != nil {
		return "", gerror.Wrap(err, "渲染模板失败")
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
