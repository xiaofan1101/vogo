package generator

import (
	"fmt"
	"slices"
	"strings"

	"vogo/internal/consts"
)

// 搜索栏的查询条件按列的类型分类，每类只支持说得通的查询方式（生成配置保存和生成时都按这张表校验）：
//
//	文字（varchar、text）    =、!=、IN、NOT IN、LIKE（前缀）、LIKE %...%（包含）
//	数字（整数、bigint、numeric）=、!=、>、>=、<、<=、IN、NOT IN、BETWEEN
//	布尔                      =
//	时间、日期                BETWEEN：只填起点即「>=」、只填终点即「<」，与创建时间区间一致
//	JSON                      多选控件可查包含任一，其他不查询
const (
	QueryKindText   = "text"
	QueryKindNumber = "number"
	QueryKindBool   = "bool"
	QueryKindTime   = "time" // timestamp：起止按带时区偏移的 RFC 3339 收发，终点不包含
	QueryKindDate   = "date" // date：起止按 YYYY-MM-DD 收发，终点不包含（前端把选中的结束日期加一天）
)

var queryModes = map[string][]string{
	QueryKindText:   {consts.WhereModeEq, consts.WhereModeNeq, consts.WhereModeIn, consts.WhereModeNotIn, consts.WhereModeLike, consts.WhereModeLikeAll},
	QueryKindNumber: {consts.WhereModeEq, consts.WhereModeNeq, consts.WhereModeGt, consts.WhereModeGte, consts.WhereModeLt, consts.WhereModeLte, consts.WhereModeIn, consts.WhereModeNotIn, consts.WhereModeBetween},
	QueryKindBool:   {consts.WhereModeEq},
	QueryKindTime:   {consts.WhereModeBetween},
	QueryKindDate:   {consts.WhereModeBetween},
}

// maxQueryListValues 是 IN、NOT IN 一次最多带的值，与批量操作的上限一致。
const maxQueryListValues = 100

// queryTimeBoundMaxLength 是时间区间起止参数的长度上限，与创建时间区间（createdFrom、createdTo）一致。
const queryTimeBoundMaxLength = 40

// queryTimeInvalidKey 是时间、日期区间的起止参数格式不对时的提示，与「更多筛选」的时间条件共用。
const queryTimeInvalidKey = "list_filter.time_invalid"

// QueryKindOf 返回列在查询条件里的类型；不能查询的列（JSON 等）返回空串。
func QueryKindOf(col GenColumn) string {
	if col.FormMode == consts.FormModeInputDecimal {
		return QueryKindNumber
	}
	if col.IsArray() {
		return QueryKindText
	}
	switch col.GoType {
	case "string":
		return QueryKindText
	case "int", "int64", "float64":
		return QueryKindNumber
	case "bool":
		return QueryKindBool
	case "*gtime.Time":
		if strings.EqualFold(strings.TrimSpace(col.DataType), "date") {
			return QueryKindDate
		}
		return QueryKindTime
	}
	return ""
}

// QueryModeOf 返回列实际使用的查询方式：没选时按「=」。
func QueryModeOf(col GenColumn) string {
	if col.QueryWhere == "" {
		return consts.WhereModeEq
	}
	return col.QueryWhere
}

// SupportedQueryModes 返回列支持的查询方式，不能查询的列返回空。
func SupportedQueryModes(col GenColumn) []string {
	if spec, ok := Controls[col.FormMode]; ok {
		return spec.Queries
	}
	return queryModes[QueryKindOf(col)]
}

// QueryModeSupported 报告列能否用给定的查询方式。
func QueryModeSupported(col GenColumn, mode string) bool {
	return slices.Contains(SupportedQueryModes(col), mode)
}

// DefaultQueryMode 是自动推断字段配置时这类列的默认查询方式：文字「包含」、数字和布尔「=」、时间和日期区间；
// 不能查询的列返回空串。
func DefaultQueryMode(col GenColumn) string {
	modes := SupportedQueryModes(col)
	if len(modes) == 0 {
		return ""
	}
	if !slices.Contains(modes, consts.WhereModeLikeAll) {
		return modes[0]
	}
	return consts.WhereModeLikeAll

}

// QueryField 是搜索栏的一个查询条件：列表请求的参数（区间是起止两个参数，IN、NOT IN 是带条数上限的切片）、
// service 的查询条件和前端的控件都按它生成。数字和布尔参数是指针，没传时不加条件（能按 0、false 查询）。
type QueryField struct {
	Col   GenColumn
	Mode  string
	Kind  string
	Range bool // BETWEEN：起止两个参数，任一端可以不填
	List  bool // IN、NOT IN：切片参数

	GoName string // 单值、多值条件的参数
	GoType string
	Param  string
	Tag    string // 校验标签（含前导空格），没有规则时为空串

	FromGoName, ToGoName string // 区间的起止参数
	FromParam, ToParam   string
	BoundGoType          string
	BoundTag             string

	TsType   string // 前端参数类型（区间是每个起止参数的类型）
	Operator string // 单值条件的 SQL 运算符
	Value    string // 单值条件的参数表达式
}

// queryFieldOf 返回一个查询列的请求参数、校验和查询条件。调用前列和查询方式已经按 QueryModeSupported 校验过。
func queryFieldOf(data TplData, col GenColumn) QueryField {
	field := QueryField{Col: col, Mode: QueryModeOf(col), Kind: QueryKindOf(col), GoName: col.GoName, Param: col.TsName}
	// pid 保留给树的逐层加载。搜索父级时使用独立参数并返回平铺结果。
	if data.IsTree() && col.Name == data.TreePID().Name {
		field.GoName, field.Param = "TreeParentId", "treeParentId"
	}
	field.Range = field.Mode == consts.WhereModeBetween
	field.List = field.Mode == consts.WhereModeIn || field.Mode == consts.WhereModeNotIn || field.Mode == consts.WhereModeAny
	numberTs := "number"
	if col.GoType == "int64" || col.FormMode == consts.FormModeInputDecimal {
		numberTs = "string" // bigint 在前端按字符串传，与雪花 ID 一致
	}
	switch {
	case field.Range:
		field.FromGoName, field.ToGoName = col.GoName+"From", col.GoName+"To"
		field.FromParam, field.ToParam = col.TsName+"From", col.TsName+"To"
		switch field.Kind {
		case QueryKindNumber:
			field.BoundGoType, field.TsType = "*"+col.GoType, numberTs
			field.BoundTag = validationTag(queryRules(data, field))
		case QueryKindDate:
			field.BoundGoType, field.TsType = "string", "string"
			field.BoundTag = validationTag([]fieldRule{{rule: "date", key: queryTimeInvalidKey}})
		default:
			field.BoundGoType, field.TsType = "string", "string"
			field.BoundTag = validationTag([]fieldRule{{rule: fmt.Sprintf("max-length:%d", queryTimeBoundMaxLength), key: queryTimeInvalidKey}})
		}
	case field.List:
		field.Tag = validationTag(queryRules(data, field))
		if field.Mode == consts.WhereModeAny || field.Kind == QueryKindText || col.FormMode == consts.FormModeInputDecimal {
			field.GoType, field.TsType = "[]string", "string[]"
		} else if col.GoType == "int64" {
			// bigint 的 IN/NOT IN 只接收字符串，普通引用的多选也不会把 ID 转成 JS 数字。
			field.GoType, field.TsType = "[]int64", "string[]"
		} else {
			field.GoType, field.TsType = "[]"+col.GoType, "(number | string)[]"
		}
	default:
		field.Operator = field.Mode
		switch field.Kind {
		case QueryKindText:
			field.GoType, field.TsType = "string", "string"
			field.Tag = validationTag(queryRules(data, field))
			field.Value = "input." + col.GoName
			switch field.Mode {
			case consts.WhereModeLike:
				field.Operator, field.Value = "ILIKE", "pgmodel.LikePrefix(input."+col.GoName+")"
			case consts.WhereModeLikeAll:
				field.Operator, field.Value = "ILIKE", "pgmodel.LikeContains(input."+col.GoName+")"
			}
		case QueryKindBool:
			field.GoType, field.TsType, field.Value = "*bool", "boolean", "*input."+col.GoName
		default:
			field.GoType, field.TsType, field.Value = "*"+col.GoType, numberTs, "*input."+field.GoName
			field.Tag = validationTag(queryRules(data, field))
		}
	}
	return field
}

// queryFieldsOf 返回全部查询条件。
func queryFieldsOf(data TplData) []QueryField {
	fields := make([]QueryField, 0, len(data.QueryColumns))
	for _, col := range data.QueryColumns {
		fields = append(fields, queryFieldOf(data, col))
	}
	return fields
}

// HasQuery 报告是否有某类前端控件，页面按它导入组件和工具函数：dict 是绑定字典的单选，dictList 是绑定字典的多选，
// bool 是布尔下拉（是、否），time、date 是时间、日期区间。
func (data TplData) HasQuery(control string) bool {
	for _, field := range data.QueryFields {
		dict := field.Col.DictType != "" && field.Kind != QueryKindBool // 布尔列总用是、否两项，不按字典
		single := !field.Range && !field.List
		switch {
		case control == "dict" && dict && single,
			control == "dictList" && dict && field.List,
			control == "bool" && single && field.Kind == QueryKindBool,
			control == "time" && field.Range && field.Kind == QueryKindTime,
			control == "date" && field.Range && field.Kind == QueryKindDate:
			return true
		}
	}
	return false
}
