// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigInstance is the golang structure for table config_instance.
type ConfigInstance struct {
	Id            int64       `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	AppId         int64       `json:"app_id"         orm:"app_id"         description:""`
	EnvironmentId int64       `json:"environment_id" orm:"environment_id" description:""`
	ClusterName   string      `json:"cluster_name"   orm:"cluster_name"   description:""`
	DataCenter    string      `json:"data_center"    orm:"data_center"    description:"实际命中集群的数据中心标识，回退到默认集群时为空"`
	NamespaceName string      `json:"namespace_name" orm:"namespace_name" description:""`
	KeyId         string      `json:"key_id"         orm:"key_id"         description:""`
	ClientIp      string      `json:"client_ip"      orm:"client_ip"      description:""`
	Labels        *gjson.Json `json:"labels"         orm:"labels"         description:""`
	ReleaseKey    string      `json:"release_key"    orm:"release_key"    description:""`
	LastSeenAt    *gtime.Time `json:"last_seen_at"   orm:"last_seen_at"   description:""`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
}
