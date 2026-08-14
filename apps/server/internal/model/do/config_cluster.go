// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigCluster is the golang structure of table config_cluster for DAO operations like Where/Data.
type ConfigCluster struct {
	g.Meta        `orm:"table:config_cluster, do:true"`
	Id            any         //
	TenantId      any         //
	EnvironmentId any         //
	Code          any         //
	Name          any         //
	DataCenter    any         // 数据中心标识，空值表示默认数据中心
	Status        any         //
	Sort          any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
}
