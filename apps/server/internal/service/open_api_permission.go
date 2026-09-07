package service

import (
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

const (
	OpenAPIConfigRead      = "openapi:config:read"
	OpenAPIConfigRaw       = "openapi:config:raw"
	OpenAPIConfigSubscribe = "openapi:config:subscribe"
	OpenAPIJobTrigger      = "openapi:job:trigger"
)

var openAPICatalog = []model.OpenAPIPermission{
	{Code: OpenAPIConfigRead, Service: "config", Name: "读取发布配置", NameEn: "Read published configuration", Method: "GET", Path: "/api/v1/configs/{appId}/{cluster}/{namespace}", Kind: "read", Credential: "config"},
	{Code: OpenAPIConfigRaw, Service: "config", Name: "读取原始格式配置", NameEn: "Read raw configuration", Method: "GET", Path: "/api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}", Kind: "read", Credential: "config"},
	{Code: OpenAPIConfigSubscribe, Service: "config", Name: "订阅配置变更", NameEn: "Subscribe to configuration changes", Method: "GET", Path: "/api/v1/notifications/v2", Kind: "subscribe", Credential: "config"},
	{Code: OpenAPIJobTrigger, Service: "job", Name: "外部触发任务", NameEn: "Trigger a job", Method: "POST", Path: "/api/v1/job/trigger", Kind: "execute", Credential: "job"},
}

type openAPIRoleState struct {
	Id          int64
	Status      int
	ValidFrom   *gtime.Time
	ValidUntil  *gtime.Time
	Permissions []string `orm:"api_permissions"`
}

func validateOpenAPIPermissions(values []string) error {
	for _, code := range values {
		if !slices.ContainsFunc(openAPICatalog, func(item model.OpenAPIPermission) bool { return item.Code == code }) {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "开放 API 权限未登记或不允许通配授权")
		}
	}
	return nil
}

func openAPIRoleAllows(role openAPIRoleState, code string, now time.Time) bool {
	return role.Id > 0 && RoleEffectiveStatusAt(now, role.Status, role.ValidFrom, role.ValidUntil) == AccountEffectiveStatusActive && slices.Contains(role.Permissions, code)
}

func openAPIPermissionDenied() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "接入凭证的角色未授权该开放 API 或角色已失效")
}

// CheckOpenAPIRoleTx is called in the credential/resource transaction for every
// external operation (including each long-poll iteration). No role cache or
// credential creator's admin session is used. Zero is legacy compatibility only.
func CheckOpenAPIRoleTx(ctx context.Context, tx gdb.TX, tenantID string, roleID int64, code string) error {
	if err := validateOpenAPIPermissions([]string{code}); err != nil {
		return err
	}
	if roleID < 0 || tenantID == "" {
		return openAPIPermissionDenied()
	}
	// Long polls and pre-authenticated trigger identities must observe tenant
	// suspension/deletion as well as role and credential revocation.
	var tenant struct {
		Id     string
		Status int
	}
	if err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,status").Where(do.Tenant{Id: tenantID}).Scan(&tenant); err != nil && !isNoRowsError(err) {
		return err
	}
	if tenant.Id == "" || tenant.Status == consts.TenantStatusDisabled {
		return openAPIPermissionDenied()
	}
	if roleID == 0 {
		return nil
	}
	var role openAPIRoleState
	err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").
		Where(do.AdminRole{Id: roleID, TenantId: tenantID}).Scan(&role)
	if err != nil && !isNoRowsError(err) {
		return err
	}
	if !openAPIRoleAllows(role, code, time.Now()) {
		return openAPIPermissionDenied()
	}
	return nil
}

// EnsureOpenAPIRoleBindingTx validates a new/replacement binding, never a legacy
// exemption. The role is a revocable permission reference: missing/deleted roles
// invalidate existing credentials instead of making them unbound legacy clients.
func EnsureOpenAPIRoleBindingTx(ctx context.Context, tx gdb.TX, tenantID string, roleID int64) error {
	if roleID <= 0 || tenantID != bizctx.TenantID(ctx) {
		return openAPIPermissionDenied()
	}
	allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"system:role:edit"})
	if err != nil {
		return err
	}
	if !allowed {
		return openAPIPermissionDenied()
	}
	var role openAPIRoleState
	err = dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").
		Where(do.AdminRole{Id: roleID, TenantId: tenantID}).LockUpdate().Scan(&role)
	if err != nil && !isNoRowsError(err) {
		return err
	}
	if role.Id == 0 || RoleEffectiveStatusAt(time.Now(), role.Status, role.ValidFrom, role.ValidUntil) != AccountEffectiveStatusActive {
		return openAPIPermissionDenied()
	}
	return nil
}
