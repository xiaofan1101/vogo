package tenant

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
)

// TenantAdminPasswordResetCode 是平台重置租户管理员密码的按钮权限码，只授予平台角色，不进入租户套餐。
const TenantAdminPasswordResetCode = "tenant:admin-password:reset"

// tenantAdminCandidateRow 是候选用户查询结果。
type tenantAdminCandidateRow struct {
	Id                int64  `json:"id"`
	Username          string `json:"username"`
	RealName          string `json:"real_name"`
	Status            int    `json:"status"`
	LocalLoginEnabled bool   `json:"local_login_enabled"`
	IdentitySourceId  int64  `json:"identity_source_id"`
}

// ensureTenantAdminPasswordPermission 要求操作人是平台（默认租户）用户并持有重置租户管理员密码的权限码。
// 路由已经过平台和权限中间件，这里再校验一次，服务被其他入口调用时也不能绕过。
func ensureTenantAdminPasswordPermission(ctx context.Context) error {
	if bizctx.TenantID(ctx) != consts.DefaultTenantId || bizctx.UserID(ctx) <= 0 {
		return inputerror.New(consts.CodeNoPermission, "tenant.reset_password_platform_only")
	}
	return systemaccess.RequireAccessCode(ctx, TenantAdminPasswordResetCode, "tenant.reset_password_forbidden")
}

// normalizeResetTargetTenant 校验目标租户：不能是平台租户本身，平台用户的密码在用户管理里重置。
func normalizeResetTargetTenant(tenantID string) (string, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return "", inputerror.Invalid("tenant.tenant_required")
	}
	if err := tenantvalidation.RejectPlatformTenant(tenantID, "tenant.platform_tenant_cannot_reset_password"); err != nil {
		return "", err
	}
	return tenantID, nil
}

// tenantAdminCandidatesTx 列出租户里持有内置「租户管理员」角色的用户；一个也没有时，
// 改为列出该租户全部启用且可本地登录的用户，fallbackAll 为 true。
func tenantAdminCandidatesTx(ctx context.Context, tx gdb.TX, tenantID string) ([]tenantAdminCandidateRow, bool, error) {
	fields := "u.id, u.username, u.real_name, u.status, u.local_login_enabled, u.identity_source_id"
	var admins []tenantAdminCandidateRow
	if err := dao.AdminUser.Ctx(ctx).TX(tx).As("u").Distinct().Fields(fields).
		InnerJoin("admin_user_role ur", "ur.tenant_id=u.tenant_id AND ur.user_id=u.id AND ur.deleted_at IS NULL").
		InnerJoin("admin_role r", "r.tenant_id=ur.tenant_id AND r.id=ur.role_id AND r.deleted_at IS NULL").
		Where("u.tenant_id", tenantID).Where("r.is_builtin", true).Where("r.code", consts.RoleCodeTenantAdmin).
		Order("u.id").Scan(&admins); err != nil {
		return nil, false, err
	}
	if len(admins) > 0 {
		return admins, false, nil
	}
	var users []tenantAdminCandidateRow
	if err := dao.AdminUser.Ctx(ctx).TX(tx).As("u").Fields(fields).
		Where("u.tenant_id", tenantID).Where("u.status", consts.StatusEnabled).
		Where("u.local_login_enabled", true).Where("u.identity_source_id", 0).
		Order("u.id").Scan(&users); err != nil {
		return nil, false, err
	}
	return users, true, nil
}

// AdminCandidates 列出平台可以为其重置密码的租户用户。
func (s *sTenant) AdminCandidates(ctx context.Context, tenantID string) (*model.TenantAdminCandidatesOutput, error) {
	if err := ensureTenantAdminPasswordPermission(ctx); err != nil {
		return nil, err
	}
	tenantID, err := normalizeResetTargetTenant(tenantID)
	if err != nil {
		return nil, err
	}
	output := &model.TenantAdminCandidatesOutput{Items: []model.TenantAdminCandidate{}}
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		rows, fallbackAll, err := tenantAdminCandidatesTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		output.FallbackAll = fallbackAll
		for _, row := range rows {
			output.Items = append(output.Items, model.TenantAdminCandidate{UserID: row.Id, Username: row.Username,
				RealName: row.RealName, Status: row.Status, IsTenantAdmin: !fallbackAll})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

// ResetAdminPassword 为租户管理员生成临时密码：要求下次登录修改密码、解除登录锁定、清除二次验证、让该用户全部会话失效，
// 并给该用户发站内信。临时密码只在返回值里出现一次，不写日志和审计。
// 一并清除二次验证：来找平台重置密码的管理员常常连验证器也丢了，只换密码仍然登录不了；平台本来就能接管租户，
// 清除不扩大平台的权限。账号原来开启了二次验证时，返回值和站内信都会说明，提醒本人登录后重新开启。
func (s *sTenant) ResetAdminPassword(ctx context.Context, tenantID string, userID int64, clearIPAllowlist bool, operatorCode string) (*model.TenantAdminPasswordResetOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := ensureTenantAdminPasswordPermission(ctx); err != nil {
		return nil, err
	}
	tenantID, err := normalizeResetTargetTenant(tenantID)
	if err != nil {
		return nil, err
	}
	if userID <= 0 {
		return nil, inputerror.Invalid("tenant.reset_password_user_required")
	}
	checked, err := systemuser.CheckUserMfaReset(ctx, tenantID, userID, func(ctx context.Context, tx gdb.TX) error {
		_, err := resetTargetTx(ctx, tx, tenantID, userID, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := protection.VerifyOperatorCode(ctx, operatorCode); err != nil {
		return nil, err
	}
	// 临时密码按目标租户的密码规则生成，bcrypt 在租户的管理名额内、事务之外执行。
	targetCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID})
	password, err := systemcredential.GenerateTemporaryPassword(targetCtx)
	if err != nil {
		return nil, err
	}
	release, err := systemcredential.AcquireManagedPasswordSlot(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	hash, err := systemcredential.HashPassword(password)
	release()
	if err != nil {
		return nil, err
	}
	var target tenantAdminCandidateRow
	mfaCleared := false
	ipAllowlistCleared := false
	err = protection.Write(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		target, err = resetTargetTx(ctx, tx, tenantID, userID, true)
		if err != nil {
			return err
		}
		now := gtime.Now()
		if err := systemcredential.SetAdminPasswordTx(ctx, tx, tenantID, target.Id, "", hash, false,
			do.AdminUser{MustChangePassword: true, LockedUntil: now, LoginFailureResetAt: now}); err != nil {
			return err
		}
		if mfaCleared, err = systemuser.ResetUserMfaTx(ctx, tx, tenantID, target.Id, checked); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantID, target.Id); err != nil {
			return err
		}
		if clearIPAllowlist {
			if ipAllowlistCleared, err = systemconfig.Config().ClearAdminIPAllowlistTx(ctx, tx, tenantID); err != nil {
				return err
			}
		}
		return protection.NotifyPlatformResetTx(ctx, tx, tenantID, target.Id, platformPasswordResetNotice(mfaCleared, ipAllowlistCleared))
	})
	if err != nil {
		return nil, err
	}
	systemsession.CleanupAdminSessionCache(ctx, tenantID, target.Id)
	if mfaCleared {
		g.Log().Infof(ctx, "平台重置租户管理员密码时清除了二次验证 tenant=%s user=%d operator=%d", tenantID, target.Id, bizctx.UserID(ctx))
	}
	audit := map[string]any{"tenantId": tenantID, "userId": strconv.FormatInt(target.Id, 10), "username": target.Username, "mfaCleared": mfaCleared, "ipAllowlistCleared": ipAllowlistCleared}
	operlog.Record(ctx, "tenant", "reset-admin-password", tenantID, nil, audit)
	return &model.TenantAdminPasswordResetOutput{UserID: target.Id, Username: target.Username, TemporaryPassword: password, MfaCleared: mfaCleared, IPAllowlistCleared: ipAllowlistCleared}, nil
}

// resetTargetTx 预读前检查候选资格，写入时加锁复核：租户管理员，或租户没有管理员时的启用本地用户。
// 企业身份源账号的密码由身份源管理，不能在这里重置。
func resetTargetTx(ctx context.Context, tx gdb.TX, tenantID string, userID int64, lock bool) (tenantAdminCandidateRow, error) {
	var target tenantAdminCandidateRow
	query := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id, username, real_name, status, local_login_enabled, identity_source_id").
		Where(do.AdminUser{TenantId: tenantID, Id: userID})
	if lock {
		query = query.LockUpdate()
	}
	if err := query.Scan(&target); err != nil && !pgmodel.IsNoRows(err) {
		return target, err
	}
	if target.Id == 0 {
		return target, inputerror.Invalid("user.not_found")
	}
	candidates, _, err := tenantAdminCandidatesTx(ctx, tx, tenantID)
	if err != nil {
		return target, err
	}
	for _, candidate := range candidates {
		if candidate.Id != target.Id {
			continue
		}
		if !target.LocalLoginEnabled || target.IdentitySourceId != 0 {
			return target, inputerror.Invalid("tenant.reset_password_directory_account")
		}
		return target, nil
	}
	return target, inputerror.Invalid("tenant.reset_password_admin_only")
}
