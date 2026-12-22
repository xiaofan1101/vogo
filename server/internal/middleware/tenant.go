package middleware

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
)

type tenantIsolationInfo struct {
	Id     string `json:"id"`
	Status int    `json:"status"`
	// InMaintenance 是租户在维护中，和租户状态在同一条查询里带出。
	InMaintenance bool `json:"in_maintenance"`
}

// TenantResolver 租户解析中间件
func TenantResolver(r *ghttp.Request) {
	ctx := r.GetCtx()

	// 读取租户模式配置
	tenantMode, _ := g.Cfg().Get(ctx, "tenant.mode", "saas")

	var tenantId string

	tokenTenantId := ""
	if v := r.GetCtxVar(consts.CtxKeyTenantId); !v.IsEmpty() {
		tokenTenantId = v.String()
	}
	if tenantMode.String() == "private" {
		// 私有化部署：固定使用平台租户
		tenantId = consts.DefaultTenantId
	} else {
		var err error
		tenantId, err = resolveRequestTenantId(tenantMode.String(), tokenTenantId, r.GetHeader("X-Tenant-Id"))
		if err != nil {
			r.SetError(inputerror.New(consts.CodeNoPermission, "tenancy.tenant_mismatch"))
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
	err := pgmodel.Public(ctx, dao.Tenant).
		// 多个参数的 Fields 只保留表里有的列，会丢掉 EXISTS 表达式，所以拼成一个字符串。
		Fields(tenantColumns.Id+","+tenantColumns.Status+","+tenancy.MaintenanceColumn("tenant.id")).
		Where(tenantColumns.Id, tenantId).
		WhereNull(tenantColumns.DeletedAt).
		Scan(&tenant)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		r.SetError(tenantResolverInternalError(ctx, "查询租户信息失败", err))
		return
	}
	if tenant.Id == "" {
		r.SetError(tenantAccessError("tenant.not_found"))
		return
	}

	// 检查租户状态
	// 超级管理员（default 租户）不受限制
	switch tenant.Status {
	case consts.TenantStatusEnabled:
		// 正常通过
	case consts.TenantStatusExpired: // 已过期（只读模式）
		if r.Method != "GET" && tenantId != "default" && !allowedWhileReadOnly(r.Method, r.URL.Path) {
			r.SetError(tenantAccessError("tenancy.tenant_expired"))
			return
		}
	default: // 停用
		if tenantId != "default" {
			r.SetError(tenantAccessError("tenancy.tenant_disabled"))
			return
		}
	}
	// 维护期间只能看、不能改：写请求一律拒绝，过期租户的只读白名单（续费、数据导出）也不放行。
	// 平台管理员操作这个租户时请求的租户是平台租户，不受影响。
	if err := tenancy.RejectMaintenanceWrite(ctx, tenant.InMaintenance); err != nil {
		r.SetError(err)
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
		// 写请求在这里拿维护写锁并重查维护状态：维护在上面读租户信息之后才开始时，这里按维护拒绝。
		ctx, err := tenancy.EnterTenantScopeTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		r.SetCtx(ctx)
		r.Middleware.Next()
		return r.GetError()
	})
	if err != nil {
		if r.GetError() == nil {
			r.SetError(requestTransactionError(ctx, err))
		}
		return
	}
}

// requestTransactionError 是请求事务在处理器之前失败时返回给调用方的报错：按编码创建的报错（租户维护中）原样返回，
// 其余是设置租户隔离失败，只在日志里记原因。
func requestTransactionError(ctx context.Context, err error) error {
	if _, ok := inputerror.Message(err); ok {
		return err
	}
	return tenantResolverInternalError(ctx, "设置租户隔离失败", err)
}

// readOnlyAllowedRoutes 是已过期（只读）租户仍可执行的写操作：申请续费和取消自己的续费申请，否则只读的租户无法自助续费；
// 创建数据导出，到期不续费的租户也能把自己的数据带走（下载是 GET，本来就不受只读限制）。
var readOnlyAllowedRoutes = map[string]bool{
	"POST /admin/subscription/renew":        true,
	"POST /admin/subscription/order/cancel": true,
	"POST /admin/data-export/create":        true,
}

func allowedWhileReadOnly(method, path string) bool {
	return readOnlyAllowedRoutes[strings.ToUpper(method)+" "+normalizePermissionPath(path)]
}

// tenantAccessError 创建租户不可访问的报错；key 是翻译表里的编码。
func tenantAccessError(key string) error {
	return inputerror.New(consts.CodeNoPermission, key)
}

func tenantResolverInternalError(ctx context.Context, operation string, cause error) error {
	g.Log().Errorf(ctx, "%s error=%s", operation, safelog.DiagnosticError(cause))
	return inputerror.New(consts.CodeDbError, "tenancy.resolve_failed")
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
		return false, gerror.New("无效的接口事务归属声明")
	}
}

// resolveRequestTenantId 按登录凭证和 X-Tenant-Id 请求头确定租户；都没有时用平台租户（consts.DefaultTenantId）。
func resolveRequestTenantId(tenantMode, tokenTenantId, headerTenantId string) (string, error) {
	if tenantMode == "private" {
		return consts.DefaultTenantId, nil
	}
	if tokenTenantId != "" {
		if headerTenantId != "" && headerTenantId != tokenTenantId {
			return "", gerror.New("租户标识与登录凭证不一致")
		}
		return tokenTenantId, nil
	}
	if headerTenantId != "" {
		return headerTenantId, nil
	}
	return consts.DefaultTenantId, nil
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
