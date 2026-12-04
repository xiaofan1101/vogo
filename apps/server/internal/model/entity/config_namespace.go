// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigNamespace is the golang structure for table config_namespace.
type ConfigNamespace struct {
	Id                   int64       `json:"id"                      orm:"id"                      description:""`
	TenantId             string      `json:"tenant_id"               orm:"tenant_id"               description:""`
	AppId                int64       `json:"app_id"                  orm:"app_id"                  description:""`
	ClusterId            int64       `json:"cluster_id"              orm:"cluster_id"              description:""`
	Name                 string      `json:"name"                    orm:"name"                    description:""`
	Format               string      `json:"format"                  orm:"format"                  description:""`
	IsPublic             bool        `json:"is_public"               orm:"is_public"               description:"是否允许同租户其他应用关联"`
	CurrentReleaseId     int64       `json:"current_release_id"      orm:"current_release_id"      description:""`
	CurrentGrayReleaseId int64       `json:"current_gray_release_id" orm:"current_gray_release_id" description:""`
	DraftVersion         int64       `json:"draft_version"           orm:"draft_version"           description:""`
	NotificationId       int64       `json:"notification_id"         orm:"notification_id"         description:"发布通知 ID：发布、回滚、审批通过、停止灰度时换新值，长轮询客户端看到变化就重新拉取配置；0 表示还没有发布"`
	Status               int         `json:"status"                  orm:"status"                  description:""`
	Remark               string      `json:"remark"                  orm:"remark"                  description:""`
	CreatedBy            int64       `json:"created_by"              orm:"created_by"              description:""`
	UpdatedBy            int64       `json:"updated_by"              orm:"updated_by"              description:""`
	DeletedBy            int64       `json:"deleted_by"              orm:"deleted_by"              description:""`
	CreatedAt            *gtime.Time `json:"created_at"              orm:"created_at"              description:""`
	UpdatedAt            *gtime.Time `json:"updated_at"              orm:"updated_at"              description:""`
	DeletedAt            *gtime.Time `json:"deleted_at"              orm:"deleted_at"              description:""`
}
