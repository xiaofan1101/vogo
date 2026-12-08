package config

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/inputerror"
	"vogo/utility/snowflake"
)

const (
	// BrandSystemNameKey 是登录页和官网显示的系统名称，租户没设置时使用平台的名称。
	BrandSystemNameKey = "brand.systemName"
	SiteTemplateKey    = "site.template"
	// MemberSMSLoginKey 是会员短信登录配置的内部键（JSON），由会员认证服务读写，不在配置定义里；租户备份恢复不回滚它。
	MemberSMSLoginKey   = "member.smsLogin"
	DefaultSiteTemplate = "clean"
)

// SiteTemplates 是官网可选模板，顺序与后台展示一致。
var SiteTemplates = []string{"clean", "gradient", "midnight"}

// runtimeValueValidators 按配置 key 校验写入值；未登记的 key 不做值校验。
var runtimeValueValidators = map[string]func(string) error{
	SiteTemplateKey: func(value string) error {
		if !slices.Contains(SiteTemplates, value) {
			return inputerror.Invalid("config.site_template_invalid")
		}
		return nil
	},
	"system.timezone": func(value string) error {
		if _, err := time.LoadLocation(value); err != nil {
			return inputerror.Invalid("config.stored_timezone_invalid")
		}
		return nil
	},
}

// ValidateRuntimeValue 校验运行配置写入值，所有 sys_config 写入路径都必须调用。
func ValidateRuntimeValue(key, value string) error {
	if validate, ok := runtimeValueValidators[key]; ok {
		return validate(value)
	}
	return nil
}

// NormalizeSiteTemplate 返回合法模板，非法或缺失时回退默认模板。
func NormalizeSiteTemplate(value string) string {
	value = strings.TrimSpace(value)
	if slices.Contains(SiteTemplates, value) {
		return value
	}
	return DefaultSiteTemplate
}

type UpsertRuntimeValueInput struct {
	TenantId string
	Key      string
	Value    string
	Name     string
	Group    string
	Remark   string
	// Type 为空时按 string 保存；Sort 是配置在分组内的顺序。
	Type   string
	Sort   int
	UserId int64
}

// SiteTemplateConfig 是官网模板这条运行配置的元数据，与初始化 SQL 中的种子行一致。官网模板不在系统参数页维护，
// 只由官网设置保存，保存时沿用这些元数据，只改模板值。
var SiteTemplateConfig = UpsertRuntimeValueInput{
	Key: SiteTemplateKey, Name: "官网模板", Group: "basic", Remark: "官网使用的模板：clean / gradient / midnight", Sort: 2,
}

// UpsertForTenantTx 在租户事务内按 (tenant_id, key) 写入运行配置。
func (s *sConfig) UpsertForTenantTx(ctx context.Context, tx gdb.TX, in UpsertRuntimeValueInput) error {
	if err := ValidateRuntimeValue(in.Key, in.Value); err != nil {
		return err
	}
	kind := in.Type
	if kind == "" {
		kind = string(KindString)
	}
	now := time.Now()
	// sys_config 使用 deleted_at IS NULL 的部分唯一索引，GoFrame Save/Replace 无法表达该冲突目标，保留参数化 ON CONFLICT。
	_, err := tx.Exec(`
		INSERT INTO sys_config
			(id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, created_at, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $10, 1, $11, $7, $8, $9, $8, $9)
		ON CONFLICT (tenant_id, key) WHERE deleted_at IS NULL
		DO UPDATE SET value = EXCLUDED.value,
		              group_name = EXCLUDED.group_name,
		              name = EXCLUDED.name,
		              type = EXCLUDED.type,
		              sort = EXCLUDED.sort,
		              status = EXCLUDED.status,
		              updated_by = EXCLUDED.updated_by,
		              updated_at = EXCLUDED.updated_at
	`, snowflake.GenID(), in.TenantId, in.Group, in.Name, in.Key, in.Value, in.Remark, in.UserId, now, kind, in.Sort)
	return err
}
