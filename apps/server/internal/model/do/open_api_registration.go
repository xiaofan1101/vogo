// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiRegistration is the golang structure of table open_api_registration for DAO operations like Where/Data.
type OpenApiRegistration struct {
	g.Meta              `orm:"table:open_api_registration, do:true"`
	Id                  any         //
	TenantId            any         //
	Code                any         //
	GroupId             any         // 同租户分组强关系，事务内校验并锁定分组；禁止删除仍有接口的分组
	Name                any         //
	NameEn              any         //
	Status              any         //
	AuthMode            any         //
	PublicKey           any         // 公开地址选择器，不是凭证；仅公开并启用时允许使用
	ConfigAppId         any         // 同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问
	ConfigEnvironmentId any         // 同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问
	NamespaceScopes     *gjson.Json // 配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配
	JobId               any         // 同租户任务权限引用；0 表示未配置，失效或失联拒绝执行
	Remark              any         //
	CreatedBy           any         // 操作人弱引用；允许系统值 0 或人员删除后失联
	UpdatedBy           any         // 最后操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
}
