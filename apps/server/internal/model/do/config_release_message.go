// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigReleaseMessage is the golang structure of table config_release_message for DAO operations like Where/Data.
type ConfigReleaseMessage struct {
	g.Meta        `orm:"table:config_release_message, do:true"`
	Id            any         //
	TenantId      any         //
	AppId         any         //
	EnvironmentId any         //
	ClusterId     any         //
	NamespaceId   any         //
	NamespaceName any         //
	ReleaseId     any         //
	CreatedAt     *gtime.Time //
}
