package middleware

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
)

var schemaNamePattern = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)

type tenantIsolationInfo struct {
	SchemaMode string `json:"schema_mode"`
	SchemaName string `json:"schema_name"`
	Status     int    `json:"status"`
}

// TenantResolver 租户解析中间件
func TenantResolver(r *ghttp.Request) {
	ctx := r.GetCtx()

	// 读取租户模式配置
	tenantMode, _ := g.Cfg().Get(ctx, "tenant.mode", "saas")

	var tenantId string

	defaultTenantId, _ := g.Cfg().Get(ctx, "tenant.defaultTenantId", "default")
	tokenTenantId := ""
	if v := r.GetCtxVar(consts.CtxKeyTenantId); !v.IsEmpty() {
		tokenTenantId = v.String()
	}
	if tenantMode.String() == "private" {
		// 私有化部署：使用固定租户 ID
		tenantId = defaultTenantId.String()
	} else {
		var err error
		tenantId, err = resolveRequestTenantId(tenantMode.String(), tokenTenantId, r.GetHeader("X-Tenant-Id"), defaultTenantId.String())
		if err != nil {
			r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "租户标识与登录凭证不一致"))
			return
		}
	}

	// 将 tenantId 存入上下文
	r.SetCtxVar(consts.CtxKeyTenantId, tenantId)

	// 查询租户信息
	var tenant tenantIsolationInfo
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

	if _, err := resolveTenantSearchPath(tenant.SchemaMode, tenant.SchemaName); err != nil {
		r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "无效的租户 schema"))
		return
	}
	if !shouldUseTenantTransaction(r.Method, r.URL.Path) {
		// SSE 订阅不访问数据库，不能用长事务占住连接直到客户端断开。
		r.Middleware.Next()
		return
	}

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := applyTenantIsolation(ctx, tx, tenantId, tenant); err != nil {
			return err
		}
		r.SetCtx(ctx)
		r.Middleware.Next()
		return r.GetError()
	})
	if err != nil {
		if r.GetError() == nil {
			g.Log().Errorf(ctx, "设置租户隔离失败: %v", err)
			r.SetError(gerror.NewCode(gcode.New(50001, "", nil), "系统内部错误"))
		}
		return
	}
}

func shouldUseTenantTransaction(method, path string) bool {
	if strings.ToUpper(method) != "GET" {
		return true
	}
	switch normalizePermissionPath(path) {
	case "/admin/notice/inbox/stream", "/admin/job-center/executions/logs/stream":
		return false
	default:
		return true
	}
}

func applyTenantIsolation(ctx context.Context, tx gdb.TX, tenantId string, tenant tenantIsolationInfo) error {
	schemaName, err := resolveTenantSearchPath(tenant.SchemaMode, tenant.SchemaName)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantId); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, buildSearchPathSQL(schemaName))
	return err
}

func resolveTenantSearchPath(schemaMode, schemaName string) (string, error) {
	if schemaMode == "" || schemaMode == "shared" {
		return "shared", nil
	}
	if schemaMode != "isolated" {
		return "", fmt.Errorf("无效的租户 schema 模式")
	}
	if !schemaNamePattern.MatchString(schemaName) {
		return "", fmt.Errorf("无效的租户 schema")
	}
	return schemaName, nil
}

func buildSearchPathSQL(schemaName string) string {
	return fmt.Sprintf("SET LOCAL search_path TO %s, public", schemaName)
}

func resolveRequestTenantId(tenantMode, tokenTenantId, headerTenantId, defaultTenantId string) (string, error) {
	if tenantMode == "private" {
		return defaultTenantId, nil
	}
	if tokenTenantId != "" {
		if headerTenantId != "" && headerTenantId != tokenTenantId {
			return "", fmt.Errorf("租户标识与登录凭证不一致")
		}
		return tokenTenantId, nil
	}
	if headerTenantId != "" {
		return headerTenantId, nil
	}
	return defaultTenantId, nil
}
