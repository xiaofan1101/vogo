package middleware

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/security/safelog"
	"vogo/internal/tenancy"
)

var schemaNamePattern = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)

type tenantIsolationInfo struct {
	Id         string `json:"id"`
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
	syncBusinessContext(r, bizctx.Values{TenantID: tenantId})
	ctx = r.GetCtx()

	// 查询租户信息
	var tenant tenantIsolationInfo
	tenantColumns := dao.Tenant.Columns()
	err := dbmodel.Public(ctx, dao.Tenant).
		Fields(tenantColumns.Id, tenantColumns.SchemaMode, tenantColumns.SchemaName, tenantColumns.Status).
		Where(tenantColumns.Id, tenantId).
		WhereNull(tenantColumns.DeletedAt).
		Scan(&tenant)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		r.SetError(tenantResolverInternalError(ctx, "查询租户信息失败", err))
		return
	}
	if tenant.Id == "" {
		r.SetError(tenantAccessError("租户不存在"))
		return
	}

	// 检查租户状态
	// 超级管理员（default 租户）不受限制
	switch tenant.Status {
	case consts.TenantStatusEnabled:
		// 正常通过
	case consts.TenantStatusExpired: // 已过期（只读模式）
		if r.Method != "GET" && tenantId != "default" {
			r.SetError(tenantAccessError("租户已过期，请续费后操作"))
			return
		}
	case consts.TenantStatusGrace: // 宽限期（同已过期，只读）
		if r.Method != "GET" && tenantId != "default" {
			r.SetError(tenantAccessError("租户处于宽限期，请尽快续费"))
			return
		}
	default: // 停用
		if tenantId != "default" {
			r.SetError(tenantAccessError("租户已禁用"))
			return
		}
	}

	if _, err := resolveTenantSearchPath(tenant.SchemaMode, tenant.SchemaName); err != nil {
		r.SetError(tenantResolverInternalError(ctx, "解析租户 schema 失败", err))
		return
	}
	useRequestTransaction, err := tenantRequestTransaction(r)
	if err != nil {
		r.SetError(tenantResolverInternalError(ctx, "解析接口事务归属失败", err))
		return
	}
	if !useRequestTransaction {
		// 长连接、长 I/O 及提交后执行外部副作用的路由由下游开启有界事务，避免请求事务覆盖整个处理过程。
		r.Middleware.Next()
		return
	}

	err = runInRequestTransaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := applyTenantIsolation(ctx, tx, tenantId, tenant); err != nil {
			return err
		}
		r.SetCtx(ctx)
		r.Middleware.Next()
		return r.GetError()
	})
	if err != nil {
		if r.GetError() == nil {
			r.SetError(tenantResolverInternalError(ctx, "设置租户隔离失败", err))
		}
		return
	}
}

func tenantAccessError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), message)
}

func tenantResolverInternalError(ctx context.Context, operation string, cause error) error {
	g.Log().Errorf(ctx, "%s error=%s", operation, safelog.DiagnosticError(cause))
	return gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "租户解析失败")
}

// tenantRequestTransaction reads the ownership declared on the bound API.
// External side effects and long-lived requests must declare transaction:"service";
// their service must own every bounded tenant transaction and reject ambient ones.
func tenantRequestTransaction(r *ghttp.Request) (bool, error) {
	policy := ""
	if handler := r.GetServeHandler(); handler != nil {
		policy = handler.GetMetaTag("transaction")
	}
	switch policy {
	case "", "request":
		return true, nil
	case "service":
		return false, nil
	default:
		return false, fmt.Errorf("无效的接口事务归属声明")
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
	if _, err = tx.ExecContext(ctx, buildSearchPathSQL(schemaName)); err != nil {
		return err
	}
	return tenancy.ApplyStatementTimeoutTx(ctx, tx)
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

// runInRequestTransaction 在请求事务里处理请求；事务提交成功后执行请求中登记的提交后动作（tenancy.AfterCommit），
// 动作使用不带事务的上下文。
func runInRequestTransaction(ctx context.Context, handle func(context.Context, gdb.TX) error) error {
	ctx, runAfterCommit := tenancy.WithAfterCommitHooks(ctx)
	if err := g.DB().Transaction(ctx, handle); err != nil {
		return err
	}
	runAfterCommit(ctx)
	return nil
}
