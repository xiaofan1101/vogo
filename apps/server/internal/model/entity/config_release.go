// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigRelease is the golang structure for table config_release.
type ConfigRelease struct {
	Id                 int64       `json:"id"                   orm:"id"                   description:""`
	TenantId           string      `json:"tenant_id"            orm:"tenant_id"            description:""`
	NamespaceId        int64       `json:"namespace_id"         orm:"namespace_id"         description:""`
	ReleaseKey         string      `json:"release_key"          orm:"release_key"          description:""`
	Version            int64       `json:"version"              orm:"version"              description:""`
	SourceDraftVersion int64       `json:"source_draft_version" orm:"source_draft_version" description:"创建发布时的草稿版本，用于避免回滚覆盖后续编辑"`
	Title              string      `json:"title"                orm:"title"                description:""`
	Comment            string      `json:"comment"              orm:"comment"              description:""`
	ReleaseType        string      `json:"release_type"         orm:"release_type"         description:"发布类型: normal/gray/rollback"`
	Snapshot           *gjson.Json `json:"snapshot"             orm:"snapshot"             description:""`
	Checksum           string      `json:"checksum"             orm:"checksum"             description:""`
	GrayRule           *gjson.Json `json:"gray_rule"            orm:"gray_rule"            description:""`
	Status             string      `json:"status"               orm:"status"               description:"状态: pending/published/rejected/stopped"`
	BaseReleaseId      int64       `json:"base_release_id"      orm:"base_release_id"      description:""`
	RequestedBy        int64       `json:"requested_by"         orm:"requested_by"         description:""`
	ReviewedBy         int64       `json:"reviewed_by"          orm:"reviewed_by"          description:""`
	ReviewComment      string      `json:"review_comment"       orm:"review_comment"       description:""`
	RequestedAt        *gtime.Time `json:"requested_at"         orm:"requested_at"         description:""`
	ReviewedAt         *gtime.Time `json:"reviewed_at"          orm:"reviewed_at"          description:""`
	PublishedAt        *gtime.Time `json:"published_at"         orm:"published_at"         description:""`
	CreatedAt          *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
	UpdatedAt          *gtime.Time `json:"updated_at"           orm:"updated_at"           description:""`
}
