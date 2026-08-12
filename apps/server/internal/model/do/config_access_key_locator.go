// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigAccessKeyLocator is the golang structure of table config_access_key_locator for DAO operations like Where/Data.
type ConfigAccessKeyLocator struct {
	g.Meta        `orm:"table:config_access_key_locator, do:true"`
	KeyId         any         //
	TenantId      any         //
	AppId         any         //
	EnvironmentId any         //
	Status        any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
}
