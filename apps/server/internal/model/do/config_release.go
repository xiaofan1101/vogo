// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigRelease is the golang structure of table config_release for DAO operations like Where/Data.
type ConfigRelease struct {
	g.Meta             `orm:"table:config_release, do:true"`
	Id                 any         //
	TenantId           any         //
	NamespaceId        any         //
	ReleaseKey         any         //
	Version            any         //
	Title              any         //
	Comment            any         //
	ReleaseType        any         //
	Snapshot           *gjson.Json //
	Checksum           any         //
	GrayRule           *gjson.Json //
	Status             any         //
	BaseReleaseId      any         //
	RequestedBy        any         //
	ReviewedBy         any         //
	ReviewComment      any         //
	RequestedAt        *gtime.Time //
	ReviewedAt         *gtime.Time //
	PublishedAt        *gtime.Time //
	CreatedAt          *gtime.Time //
	UpdatedAt          *gtime.Time //
	SourceDraftVersion any         // 创建发布时的草稿版本，用于避免回滚覆盖后续编辑
}
