// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// GenControlMatrix is the golang structure for table gen_control_matrix.
type GenControlMatrix struct {
	Id           int64       `json:"id"            orm:"id"            description:"主键"`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:"租户"`
	Name         string      `json:"name"          orm:"name"          description:"名称"`
	SmallValue   int         `json:"small_value"   orm:"small_value"   description:"小整数"`
	Quantity     int         `json:"quantity"      orm:"quantity"      description:"数量"`
	BigValue     int64       `json:"big_value"     orm:"big_value"     description:"大整数"`
	Price        float64     `json:"price"         orm:"price"         description:"单价"`
	Memo         string      `json:"memo"          orm:"memo"          description:"说明"`
	Body         string      `json:"body"          orm:"body"          description:"正文"`
	Icon         string      `json:"icon"          orm:"icon"          description:"图标"`
	Color        string      `json:"color"         orm:"color"         description:"颜色"`
	Enabled      bool        `json:"enabled"       orm:"enabled"       description:"启用"`
	Active       int         `json:"active"        orm:"active"        description:"生效"`
	Rating       int         `json:"rating"        orm:"rating"        description:"评分"`
	Day          *gtime.Time `json:"day"           orm:"day"           description:"日期"`
	StartedAt    *gtime.Time `json:"started_at"    orm:"started_at"    description:"开始时间"`
	ZonedAt      *gtime.Time `json:"zoned_at"      orm:"zoned_at"      description:"时刻"`
	State        string      `json:"state"         orm:"state"         description:"状态"`
	Choice       int         `json:"choice"        orm:"choice"        description:"单选"`
	States       *gjson.Json `json:"states"        orm:"states"        description:"多选"`
	Choices      *gjson.Json `json:"choices"       orm:"choices"       description:"多选框"`
	UserId       int64       `json:"user_id"       orm:"user_id"       description:"用户"`
	Users        *gjson.Json `json:"users"         orm:"users"         description:"用户组"`
	DeptId       int64       `json:"dept_id"       orm:"dept_id"       description:"部门"`
	AreaId       int64       `json:"area_id"       orm:"area_id"       description:"路径"`
	Photo        int64       `json:"photo"         orm:"photo"         description:"照片"`
	Photos       *gjson.Json `json:"photos"        orm:"photos"        description:"相册"`
	FileId       int64       `json:"file_id"       orm:"file_id"       description:"文件"`
	Files        *gjson.Json `json:"files"         orm:"files"         description:"附件"`
	Payload      *gjson.Json `json:"payload"       orm:"payload"       description:"内容"`
	Phone        string      `json:"phone"         orm:"phone"         description:"手机"`
	Email        string      `json:"email"         orm:"email"         description:"邮箱"`
	Ip           string      `json:"ip"            orm:"ip"            description:"地址"`
	IdentityCard string      `json:"identity_card" orm:"identity_card" description:"证件"`
	Digits       string      `json:"digits"        orm:"digits"        description:"正整数"`
	Amount       string      `json:"amount"        orm:"amount"        description:"金额"`
	Order        string      `json:"order"         orm:"order"         description:"顺序说明"`
	Keyword      string      `json:"keyword"       orm:"keyword"       description:"短备注"`
	SmallSwitch  int         `json:"small_switch"  orm:"small_switch"  description:"小整数开关"`
	Version      int         `json:"version"       orm:"version"       description:"版本评分"`
	SmallState   int         `json:"small_state"   orm:"small_state"   description:"小整数状态"`
	IntState     int         `json:"int_state"     orm:"int_state"     description:"整数状态"`
	TextChoice   string      `json:"text_choice"   orm:"text_choice"   description:"文本单选"`
	SmallChoice  int         `json:"small_choice"  orm:"small_choice"  description:"小整数单选"`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:"创建人"`
	UpdatedBy    int64       `json:"updated_by"    orm:"updated_by"    description:"修改人"`
	DeletedBy    int64       `json:"deleted_by"    orm:"deleted_by"    description:"删除人"`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:"创建时间"`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:"修改时间"`
	DeletedAt    *gtime.Time `json:"deleted_at"    orm:"deleted_at"    description:"删除时间"`
}
