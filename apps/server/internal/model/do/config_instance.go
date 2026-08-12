// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigInstance is the golang structure of table config_instance for DAO operations like Where/Data.
type ConfigInstance struct {
	g.Meta        `orm:"table:config_instance, do:true"`
	Id            any         //
	TenantId      any         //
	AppId         any         //
	EnvironmentId any         //
	ClusterName   any         //
	NamespaceName any         //
	KeyId         any         //
	ClientIp      any         //
	Labels        *gjson.Json //
	ReleaseKey    any         //
	LastSeenAt    *gtime.Time //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DataCenter    any         // 客户端请求的数据中心标识
}
