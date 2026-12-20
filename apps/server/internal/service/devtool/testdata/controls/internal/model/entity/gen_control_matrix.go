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
	Id           int64       `json:"id"           orm:"id"            description:"主键"`
	TenantId     string      `json:"tenantId"     orm:"tenant_id"     description:"租户"`
	Name         string      `json:"name"         orm:"name"          description:"名称"`
	SmallValue   int         `json:"smallValue"   orm:"small_value"   description:"小整数"`
	Quantity     int         `json:"quantity"     orm:"quantity"      description:"数量"`
	BigValue     int64       `json:"bigValue"     orm:"big_value"     description:"大整数"`
	Price        float64     `json:"price"        orm:"price"         description:"单价"`
	Memo         string      `json:"memo"         orm:"memo"          description:"说明"`
	Body         string      `json:"body"         orm:"body"          description:"正文"`
	Icon         string      `json:"icon"         orm:"icon"          description:"图标"`
	Color        string      `json:"color"        orm:"color"         description:"颜色"`
	Enabled      bool        `json:"enabled"      orm:"enabled"       description:"启用"`
	Active       int         `json:"active"       orm:"active"        description:"生效"`
	Rating       int         `json:"rating"       orm:"rating"        description:"评分"`
	Day          *gtime.Time `json:"day"          orm:"day"           description:"日期"`
	StartedAt    *gtime.Time `json:"startedAt"    orm:"started_at"    description:"开始时间"`
	ZonedAt      *gtime.Time `json:"zonedAt"      orm:"zoned_at"      description:"时刻"`
	State        string      `json:"state"        orm:"state"         description:"状态"`
	Choice       int         `json:"choice"       orm:"choice"        description:"单选"`
	States       *gjson.Json `json:"states"       orm:"states"        description:"多选"`
	Choices      *gjson.Json `json:"choices"      orm:"choices"       description:"多选框"`
	UserId       int64       `json:"userId"       orm:"user_id"       description:"用户"`
	Users        *gjson.Json `json:"users"        orm:"users"         description:"用户组"`
	DeptId       int64       `json:"deptId"       orm:"dept_id"       description:"部门"`
	AreaId       int64       `json:"areaId"       orm:"area_id"       description:"路径"`
	Photo        int64       `json:"photo"        orm:"photo"         description:"照片"`
	Photos       *gjson.Json `json:"photos"       orm:"photos"        description:"相册"`
	FileId       int64       `json:"fileId"       orm:"file_id"       description:"文件"`
	Files        *gjson.Json `json:"files"        orm:"files"         description:"附件"`
	Payload      *gjson.Json `json:"payload"      orm:"payload"       description:"内容"`
	Phone        string      `json:"phone"        orm:"phone"         description:"手机"`
	Email        string      `json:"email"        orm:"email"         description:"邮箱"`
	Ip           string      `json:"ip"           orm:"ip"            description:"地址"`
	IdentityCard string      `json:"identityCard" orm:"identity_card" description:"证件"`
	Digits       string      `json:"digits"       orm:"digits"        description:"正整数"`
	Amount       string      `json:"amount"       orm:"amount"        description:"金额"`
	CreatedBy    int64       `json:"createdBy"    orm:"created_by"    description:"创建人"`
	UpdatedBy    int64       `json:"updatedBy"    orm:"updated_by"    description:"修改人"`
	DeletedBy    int64       `json:"deletedBy"    orm:"deleted_by"    description:"删除人"`
	CreatedAt    *gtime.Time `json:"createdAt"    orm:"created_at"    description:"创建时间"`
	UpdatedAt    *gtime.Time `json:"updatedAt"    orm:"updated_at"    description:"修改时间"`
	DeletedAt    *gtime.Time `json:"deletedAt"    orm:"deleted_at"    description:"删除时间"`
}
