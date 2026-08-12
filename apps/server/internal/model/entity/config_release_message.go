// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigReleaseMessage is the golang structure for table config_release_message.
type ConfigReleaseMessage struct {
	Id            int64       `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	AppId         int64       `json:"app_id"         orm:"app_id"         description:""`
	EnvironmentId int64       `json:"environment_id" orm:"environment_id" description:""`
	ClusterId     int64       `json:"cluster_id"     orm:"cluster_id"     description:""`
	NamespaceId   int64       `json:"namespace_id"   orm:"namespace_id"   description:""`
	NamespaceName string      `json:"namespace_name" orm:"namespace_name" description:""`
	ReleaseId     int64       `json:"release_id"     orm:"release_id"     description:""`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:""`
}
