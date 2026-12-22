package generator

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"vogo/internal/consts"
)

// Control 描述列的物理存储、可配置属性和查询能力。列宽、对齐和跨度是列设置，不重复存进 props。
type Control struct {
	Types   []string `json:"types"`
	Props   []string `json:"props"`
	Queries []string `json:"queries"`
	Source  string   `json:"source"`
}

var (
	textTypes = []string{"varchar", "text"}
	intTypes  = []string{"smallint", "integer"}
	dictTypes = []string{"varchar", "smallint", "integer"}
	idTypes   = []string{"bigint"}
	jsonTypes = []string{"jsonb"}
	equal     = []string{"="}
	choices   = []string{"=", "IN"}
	anyValue  = []string{consts.WhereModeAny}
	noQuery   = []string{}
)

func control(types, queries []string, source string, props ...string) Control {
	keys := []string{"disabled"}
	if source != "json" {
		keys = append(keys, "fixed")
	}
	return Control{Types: types, Props: append(keys, props...), Queries: queries, Source: source}
}

// Controls 与前端 controls.ts 由 TestControlCatalogGoldenIsCurrent 和前端挂载测试共同核对。
var Controls = map[string]Control{
	consts.FormModeInput:             control(textTypes, queryModes[QueryKindText], "", "placeholder"),
	consts.FormModeInputNumber:       control([]string{"smallint", "integer", "bigint"}, queryModes[QueryKindNumber], "", "placeholder", "min", "max"),
	consts.FormModeInputDecimal:      control([]string{"numeric"}, queryModes[QueryKindNumber], "", "placeholder", "min", "max", "precision"),
	consts.FormModeInputTextarea:     control(textTypes, queryModes[QueryKindText], "", "placeholder", "rows"),
	consts.FormModeInputEditor:       control([]string{"text"}, noQuery, "", "placeholder"),
	consts.FormModeIcon:              control([]string{"varchar"}, equal, "", "placeholder"),
	consts.FormModeColor:             control([]string{"varchar"}, equal, "", "placeholder"),
	consts.FormModeSwitch:            control([]string{"boolean", "smallint", "integer"}, equal, "", "checked-value", "unchecked-value"),
	consts.FormModeRate:              control(intTypes, queryModes[QueryKindNumber], "", "count"),
	consts.FormModeDate:              control([]string{"date"}, queryModes[QueryKindDate], "", "placeholder"),
	consts.FormModeDateTime:          control([]string{"timestamp", "timestamptz"}, queryModes[QueryKindTime], "", "placeholder"),
	consts.FormModeSelect:            control(dictTypes, choices, "dict", "placeholder"),
	consts.FormModeRadio:             control(dictTypes, choices, "dict"),
	consts.FormModeSelectMultiple:    control(jsonTypes, anyValue, "dict", "placeholder"),
	consts.FormModeCheckbox:          control(jsonTypes, anyValue, "dict"),
	consts.FormModeReference:         control(idTypes, choices, "reference", "placeholder"),
	consts.FormModeReferenceMultiple: control(jsonTypes, anyValue, "reference", "placeholder"),
	consts.FormModeTreeSelect:        control(idTypes, equal, "tree", "placeholder"),
	consts.FormModeCascader:          control(idTypes, equal, "tree", "placeholder"),
	consts.FormModePidTreeSelect:     control(idTypes, equal, "parent", "placeholder"),
	consts.FormModeUploadImage:       control(idTypes, noQuery, "attachment", "accept"),
	consts.FormModeUploadImages:      control(jsonTypes, noQuery, "attachment", "accept", "limit"),
	consts.FormModeUploadFile:        control(idTypes, noQuery, "attachment", "accept"),
	consts.FormModeUploadFiles:       control(jsonTypes, noQuery, "attachment", "accept", "limit"),
	consts.FormModeJson:              control(jsonTypes, noQuery, "json", "placeholder"),
}

const MaxNumericPrecision = 1000

func SupportsColumnType(kind string) bool {
	for _, spec := range Controls {
		if slices.Contains(spec.Types, kind) {
			return true
		}
	}
	return false
}

var columnTypePattern = regexp.MustCompile(`^([a-z0-9 ]+?)(?:\((\d+)(?:,\s*(\d+))?\))?$`)

// ColumnType 按 PostgreSQL 实际类型判定。numeric 只接受显式精度，避免猜测金额位数。
func ColumnType(sqlType string) (kind string, length, scale int) {
	parts := columnTypePattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(sqlType)))
	if len(parts) == 0 {
		return "", 0, 0
	}
	length, _ = strconv.Atoi(parts[2])
	scale, _ = strconv.Atoi(parts[3])
	kind = parts[1]
	switch kind {
	case "character varying":
		kind = "varchar"
	case "timestamp with time zone":
		kind = "timestamptz"
	case "timestamp without time zone":
		kind = "timestamp"
	case "decimal":
		kind = "numeric"
	case "int8":
		kind = "bigint"
	case "int4", "int":
		kind = "integer"
	case "int2":
		kind = "smallint"
	case "bool":
		kind = "boolean"
	}
	return
}

func (col GenColumn) Storage() (string, int, int) {
	sqlType := col.SqlType
	if sqlType == "" {
		sqlType = col.DataType
	}
	kind, length, scale := ColumnType(sqlType)
	if kind == "varchar" && length == 0 {
		length = int(col.Length)
	}
	return kind, length, scale
}

func (col GenColumn) AllowsControl(mode string, genType int) bool {
	c, ok := Controls[mode]
	kind, n, s := col.Storage()
	if !ok || !slices.Contains(c.Types, kind) {
		return false
	}
	if col.Name == "sort" {
		return mode == consts.FormModeInputNumber && (kind == "smallint" || kind == "integer")
	}
	switch mode {
	case consts.FormModeColor:
		return n == 0 || n >= 7
	case consts.FormModeInputDecimal:
		return n > 0 && n <= MaxNumericPrecision && s <= n
	case consts.FormModePidTreeSelect:
		return genType == consts.GenTypeTree && (col.Name == "pid" || col.Name == "parent_id")
	}
	return !IsManagedColumn(col.Name) || c.Source == ""
}

func (col GenColumn) IsArray() bool {
	kind, _, _ := col.Storage()
	return kind == "jsonb" && col.FormMode != consts.FormModeJson && Controls[col.FormMode].Source != ""
}

func (col *GenColumn) SetControlTypes() {
	kind, _, _ := col.Storage()
	if kind == "numeric" {
		col.GoType, col.TsType = "string", "string"
	}
	if kind == "jsonb" {
		col.GoType, col.TsType = "*gjson.Json", "unknown"
		if col.IsArray() {
			col.GoType, col.TsType = "[]string", "string[]"
		}
	}
}

func InferControl(col GenColumn, genType int) string {
	kind, n, _ := col.Storage()
	name := col.Name
	switch kind {
	case "varchar", "text":
		if kind == "text" && containsAnyWord(name, "content", "body") {
			return consts.FormModeInputEditor
		}
		if kind == "text" || name == "remark" || n > 500 {
			return consts.FormModeInputTextarea
		}
		if name == "icon" {
			return consts.FormModeIcon
		}
		if name == "color" && (n == 0 || n >= 7) {
			return consts.FormModeColor
		}
		return consts.FormModeInput
	case "smallint", "integer":
		if strings.Contains(name, "status") {
			return consts.FormModeSelect
		}
		return consts.FormModeInputNumber
	case "bigint":
		if IsManagedColumn(name) {
			return consts.FormModeInputNumber
		}
		if col.AllowsControl(consts.FormModePidTreeSelect, genType) {
			return consts.FormModePidTreeSelect
		}
		if col.RefTable != "" && col.RefTable != "sys_attachment" && col.RefTable != RefTableNone {
			return consts.FormModeReference
		}
		if col.RefTable != RefTableNone {
			if containsAnyWord(name, "image", "avatar", "logo", "cover") {
				return consts.FormModeUploadImage
			}
			if col.RefTable == "sys_attachment" || containsAnyWord(name, "file", "attach") {
				return consts.FormModeUploadFile
			}
		}
		return consts.FormModeInputNumber
	case "boolean":
		return consts.FormModeSwitch
	case "date":
		return consts.FormModeDate
	case "timestamp", "timestamptz":
		return consts.FormModeDateTime
	case "numeric":
		return consts.FormModeInputDecimal
	case "jsonb":
		if containsAnyWord(name, "image", "avatar", "logo") {
			return consts.FormModeUploadImages
		}
		if containsAnyWord(name, "file", "attach") {
			return consts.FormModeUploadFiles
		}
		return consts.FormModeJson
	}
	return ""
}
