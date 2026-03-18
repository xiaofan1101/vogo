package consts

// 生成类型
const (
	GenTypeCrud = 10 // 增删改查列表
	GenTypeTree = 11 // 关系树列表
)

// 生成类型名称映射
var GenTypeNameMap = map[int]string{
	GenTypeCrud: "增删改查列表",
	GenTypeTree: "关系树列表",
}

// 生成模板
const GenTemplateDefault = 0

// 表单组件
const (
	FormModeInput          = "Input"
	FormModeInputNumber    = "InputNumber"
	FormModeInputTextarea  = "InputTextarea"
	FormModeInputEditor    = "InputEditor"
	FormModeDate           = "Date"
	FormModeDateRange      = "DateRange"
	FormModeTime           = "Time"
	FormModeTimeRange      = "TimeRange"
	FormModeRadio          = "Radio"
	FormModeCheckbox       = "Checkbox"
	FormModeSelect         = "Select"
	FormModeSelectMultiple = "SelectMultiple"
	FormModeTreeSelect     = "TreeSelect"
	FormModeCascader       = "Cascader"
	FormModeUploadImage    = "UploadImage"
	FormModeUploadImages   = "UploadImages"
	FormModeUploadFile     = "UploadFile"
	FormModeUploadFiles    = "UploadFiles"
	FormModeSwitch         = "Switch"
	FormModeRate           = "Rate"
	FormModePidTreeSelect  = "PidTreeSelect"
)

// 表单组件名称映射
var FormModeMap = map[string]string{
	FormModeInput:          "文本输入",
	FormModeInputNumber:    "数字输入",
	FormModeInputTextarea:  "文本域",
	FormModeInputEditor:    "富文本",
	FormModeDate:           "日期选择(Y-M-D)",
	FormModeDateRange:      "日期范围选择",
	FormModeTime:           "时间选择(Y-M-D H:i:s)",
	FormModeTimeRange:      "时间范围选择",
	FormModeRadio:          "单选按钮",
	FormModeCheckbox:       "复选按钮",
	FormModeSelect:         "单选下拉框",
	FormModeSelectMultiple: "多选下拉框",
	FormModeTreeSelect:     "树型选择",
	FormModeCascader:       "级联选择",
	FormModeUploadImage:    "单图上传",
	FormModeUploadImages:   "多图上传",
	FormModeUploadFile:     "单文件上传",
	FormModeUploadFiles:    "多文件上传",
	FormModeSwitch:         "开关",
	FormModeRate:           "评分",
	FormModePidTreeSelect:  "树型上级选择",
}

// 表单验证
const (
	FormRoleNone     = "none"
	FormRolePhone    = "phone"
	FormRoleEmail    = "email"
	FormRoleIp       = "ip"
	FormRoleIdCard   = "idCard"
	FormRoleNum      = "num"
	FormRoleAmount   = "amount"
	FormRolePassword = "password"
)

// 表单验证名称映射
var FormRoleMap = map[string]string{
	FormRoleNone:     "不验证",
	FormRolePhone:    "手机号",
	FormRoleEmail:    "邮箱",
	FormRoleIp:       "IP地址",
	FormRoleIdCard:   "身份证",
	FormRoleNum:      "非零正整数",
	FormRoleAmount:   "金额",
	FormRolePassword: "密码",
}

// 查询方式
const (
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
	"left":   "居左",
	"center": "居中",
	"right":  "居右",
}
