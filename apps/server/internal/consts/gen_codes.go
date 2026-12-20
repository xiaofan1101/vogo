package consts

// 生成类型
const (
	GenTypeCrud = 10 // 增删改查列表
	GenTypeTree = 11 // 关系树列表
)

// 生成类型名称的翻译编码（按请求语言翻译后作为选项名称）
var GenTypeNameMap = map[int]string{
	GenTypeCrud: "devtool.gen_types.crud",
	GenTypeTree: "devtool.gen_types.tree",
}

// 表单组件
const (
	FormModeJson              = "Json"
	FormModeColor             = "Color"
	FormModeIcon              = "Icon"
	FormModeReferenceMultiple = "ReferenceMultiple"
	FormModeReference         = "Reference"
	FormModeInputDecimal      = "InputDecimal"
	FormModeDateTime          = "DateTime"
	FormModeInput             = "Input"
	FormModeInputNumber       = "InputNumber"
	FormModeInputTextarea     = "InputTextarea"
	FormModeInputEditor       = "InputEditor"
	FormModeDate              = "Date"
	FormModeRadio             = "Radio"
	FormModeCheckbox          = "Checkbox"
	FormModeSelect            = "Select"
	FormModeSelectMultiple    = "SelectMultiple"
	FormModeTreeSelect        = "TreeSelect"
	FormModeCascader          = "Cascader"
	FormModeUploadImage       = "UploadImage"
	FormModeUploadImages      = "UploadImages"
	FormModeUploadFile        = "UploadFile"
	FormModeUploadFiles       = "UploadFiles"
	FormModeSwitch            = "Switch"
	FormModeRate              = "Rate"
	FormModePidTreeSelect     = "PidTreeSelect"
)

// 表单组件名称的翻译编码
var FormModeMap = map[string]string{
	FormModeJson:              "devtool.form_modes.json",
	FormModeColor:             "devtool.form_modes.color",
	FormModeIcon:              "devtool.form_modes.icon",
	FormModeReferenceMultiple: "devtool.form_modes.reference_multiple",
	FormModeReference:         "devtool.form_modes.reference",
	FormModeInputDecimal:      "devtool.form_modes.input_decimal",
	FormModeDateTime:          "devtool.form_modes.date_time",
	FormModeInput:             "devtool.form_modes.input",
	FormModeInputNumber:       "devtool.form_modes.input_number",
	FormModeInputTextarea:     "devtool.form_modes.textarea",
	FormModeInputEditor:       "devtool.form_modes.editor",
	FormModeDate:              "devtool.form_modes.date",
	FormModeRadio:             "devtool.form_modes.radio",
	FormModeCheckbox:          "devtool.form_modes.checkbox",
	FormModeSelect:            "devtool.form_modes.select",
	FormModeSelectMultiple:    "devtool.form_modes.select_multiple",
	FormModeTreeSelect:        "devtool.form_modes.tree_select",
	FormModeCascader:          "devtool.form_modes.cascader",
	FormModeUploadImage:       "devtool.form_modes.upload_image",
	FormModeUploadImages:      "devtool.form_modes.upload_images",
	FormModeUploadFile:        "devtool.form_modes.upload_file",
	FormModeUploadFiles:       "devtool.form_modes.upload_files",
	FormModeSwitch:            "devtool.form_modes.switch",
	FormModeRate:              "devtool.form_modes.rate",
	FormModePidTreeSelect:     "devtool.form_modes.parent_tree_select",
}

// 表单验证
const (
	FormRoleNone   = "none"
	FormRolePhone  = "phone"
	FormRoleEmail  = "email"
	FormRoleIp     = "ip"
	FormRoleIdCard = "idCard"
	FormRoleNum    = "num"
	FormRoleAmount = "amount"
)

// 表单验证名称映射
var FormRoleMap = map[string]string{
	FormRoleNone:   "devtool.form_roles.none",
	FormRolePhone:  "devtool.form_roles.phone",
	FormRoleEmail:  "devtool.form_roles.email",
	FormRoleIp:     "devtool.form_roles.ip",
	FormRoleIdCard: "devtool.form_roles.id_card",
	FormRoleNum:    "devtool.form_roles.positive_integer",
	FormRoleAmount: "devtool.form_roles.amount",
}

// 查询方式
const (
	WhereModeAny     = "?|"
	WhereModeEq      = "="
	WhereModeNeq     = "!="
	WhereModeGt      = ">"
	WhereModeGte     = ">="
	WhereModeLt      = "<"
	WhereModeLte     = "<="
	WhereModeIn      = "IN"
	WhereModeNotIn   = "NOT IN"
	WhereModeBetween = "BETWEEN"
	WhereModeLike    = "LIKE"
	WhereModeLikeAll = "LIKE %...%"
)

// 查询方式名称映射
var WhereModeMap = map[string]string{
	WhereModeAny:     "?|",
	WhereModeEq:      "=",
	WhereModeNeq:     "!=",
	WhereModeGt:      ">",
	WhereModeGte:     ">=",
	WhereModeLt:      "<",
	WhereModeLte:     "<=",
	WhereModeIn:      "IN",
	WhereModeNotIn:   "NOT IN",
	WhereModeBetween: "BETWEEN",
	WhereModeLike:    "LIKE",
	WhereModeLikeAll: "LIKE %...%",
}

// 表格对齐方式
var TableAlignMap = map[string]string{
	"left":   "devtool.table_aligns.left",
	"center": "devtool.table_aligns.center",
	"right":  "devtool.table_aligns.right",
}
