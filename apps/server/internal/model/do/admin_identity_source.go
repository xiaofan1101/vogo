// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentitySource is the golang structure of table admin_identity_source for DAO operations like Where/Data.
type AdminIdentitySource struct {
	g.Meta           `orm:"table:admin_identity_source, do:true"`
	Id               any         //
	TenantId         any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	Name             any         // 显示名称
	Kind             any         // 身份源类型：目录适配器、仅人事同步 moka/beisen 或仅登录 oauth2/oidc/saml
	Status           any         // 业务状态，不等同本地后台账号启停状态
	Version          any         // 乐观配置版本；修改后旧身份验证失效
	Settings         *gjson.Json // 使用租户、来源 ID 与用途绑定的加密配置；禁止明文存储服务凭证
	AutoCreate       any         // 登录身份源允许准入且匹配角色后建号；人事数据源禁止建号
	SyncInterval     any         // 全量同步间隔秒数；登录身份源不大于状态有效期一半，人事数据源按配置执行
	StaleSeconds     any         // 目录身份验证结果最大有效秒数
	MaxRevokePercent any         // 自动同步允许的撤销比例，超过阈值需人工核对
	RootDeptId       any         // 来源独立根部门；0 表示尚未同步生成
	NextSyncAt       *gtime.Time // 下一次目录检查时间
	LastSyncAt       *gtime.Time // 最近成功应用完整快照的时间
	LastError        any         // 脱敏后的最近同步错误
	CreatedBy        any         // 同租户后台创建人；历史审计引用
	UpdatedBy        any         // 同租户后台最后修改人；历史审计引用
	CreatedAt        *gtime.Time // 创建时间
	UpdatedAt        *gtime.Time // 更新时间
}
