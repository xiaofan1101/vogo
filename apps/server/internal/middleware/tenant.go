package middleware

import (
	"fmt"
	"regexp"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
)

var schemaNamePattern = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)

// TenantResolver 租户解析中间件
func TenantResolver(r *ghttp.Request) {
	ctx := r.GetCtx()

	// 读取租户模式配置
	tenantMode, _ := g.Cfg().Get(ctx, "tenant.mode", "saas")

	var tenantId string

	if tenantMode.String() == "private" {
		// 私有化部署：使用固定租户 ID
		defaultTenantId, _ := g.Cfg().Get(ctx, "tenant.defaultTenantId", "default")
		tenantId = defaultTenantId.String()
	} else {
		// SaaS 模式：从 Header 解析
		tenantId = r.GetHeader("X-Tenant-Id")
		if tenantId == "" {
			// 尝试从上下文获取（AdminAuth 中间件可能已设置）
			if v := r.GetCtxVar(consts.CtxKeyTenantId); !v.IsEmpty() {
				tenantId = v.String()
			}
		}
		if tenantId == "" {
			defaultTenantId, _ := g.Cfg().Get(ctx, "tenant.defaultTenantId", "default")
			tenantId = defaultTenantId.String()
		}
	}

	// 将 tenantId 存入上下文
	r.SetCtxVar(consts.CtxKeyTenantId, tenantId)

	// 查询租户信息
	var tenant struct {
		SchemaMode string `json:"schema_mode"`
		SchemaName string `json:"schema_name"`
		Status     int    `json:"status"`
	}

	err := g.DB().Ctx(ctx).Raw(
		"SELECT schema_mode, schema_name, status FROM public.tenant WHERE id = ?", tenantId,
	).Scan(&tenant)
	if err != nil {
		r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户不存在"))
		return
	}

	// 检查租户状态
	// 超级管理员（default 租户）不受限制
	switch tenant.Status {
	case consts.TenantStatusEnabled:
		// 正常通过
	case consts.TenantStatusExpired: // 已过期（只读模式）
		if r.Method != "GET" && tenantId != "default" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户已过期，请续费后操作"))
			return
		}
	case consts.TenantStatusGrace: // 宽限期（同已过期，只读）
		if r.Method != "GET" && tenantId != "default" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户处于宽限期，请尽快续费"))
			return
		}
	default: // 停用
		if tenantId != "default" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户已禁用"))
			return
		}
	}

	// 设置数据库隔离
	if tenant.SchemaMode == "isolated" {
		// 校验 schema 名称安全性
		if !schemaNamePattern.MatchString(tenant.SchemaName) && tenant.SchemaName != "shared" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "无效的租户 schema"))
			return
		}
		_, err = g.DB().Ctx(ctx).Exec(ctx, fmt.Sprintf("SET search_path TO %s, public", tenant.SchemaName))
	} else {
		// shared 模式：设置 RLS 变量（事务级别）
		// SET LOCAL 不支持参数化查询，tenantId 来自数据库查询结果，安全可控
		_, err = g.DB().Ctx(ctx).Exec(ctx, fmt.Sprintf("SET LOCAL app.tenant_id = '%s'", tenantId))
	}

	if err != nil {
		g.Log().Errorf(ctx, "设置租户隔离失败: %v", err)
		r.SetError(gerror.NewCode(gcode.New(50001, "", nil), "系统内部错误"))
		return
	}

	// shared 模式设置 search_path
	if tenant.SchemaMode == "shared" || tenant.SchemaMode == "" {
		_, _ = g.DB().Ctx(ctx).Exec(ctx, "SET search_path TO shared, public")
	}

	r.Middleware.Next()
}
