// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigNamespaceLink is the golang structure for table config_namespace_link.
type ConfigNamespaceLink struct {
	Id                int64       `json:"id"                  orm:"id"                  description:""`
	TenantId          string      `json:"tenant_id"           orm:"tenant_id"           description:""`
	TargetClusterId   int64       `json:"target_cluster_id"   orm:"target_cluster_id"   description:""`
	SourceNamespaceId int64       `json:"source_namespace_id" orm:"source_namespace_id" description:""`
	NamespaceName     string      `json:"namespace_name"      orm:"namespace_name"      description:""`
	Status            int         `json:"status"              orm:"status"              description:""`
	CreatedBy         int64       `json:"created_by"          orm:"created_by"          description:""`
	UpdatedBy         int64       `json:"updated_by"          orm:"updated_by"          description:""`
	DeletedBy         int64       `json:"deleted_by"          orm:"deleted_by"          description:""`
	CreatedAt         *gtime.Time `json:"created_at"          orm:"created_at"          description:""`
	UpdatedAt         *gtime.Time `json:"updated_at"          orm:"updated_at"          description:""`
	DeletedAt         *gtime.Time `json:"deleted_at"          orm:"deleted_at"          description:""`
}
