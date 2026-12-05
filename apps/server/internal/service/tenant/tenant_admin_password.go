package tenant

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/internal/service/notification/inbox"
	systemservice "vogo/internal/service/system"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/tenancy"
	tenantvalidation "vogo/internal/tenancy/validation"
	"vogo/utility"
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
	return systemservice.RequireAccessCode(ctx, TenantAdminPasswordResetCode, "tenant.reset_password_forbidden")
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
func (s *sTenant) ResetAdminPassword(ctx context.Context, tenantID string, userID int64, clearIPAllowlist bool) (*model.TenantAdminPasswordResetOutput, error) {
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
	// 临时密码按目标租户的密码规则生成，bcrypt 在租户的管理名额内、事务之外执行。
	targetCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID})
	password, err := systemservice.GenerateTemporaryPassword(targetCtx)
	if err != nil {
		return nil, err
	}
	release, err := systemservice.AcquireManagedPasswordSlot(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	hash, err := systemservice.Auth().HashPassword(password)
	release()
	if err != nil {
		return nil, err
	}
	var target tenantAdminCandidateRow
	mfaCleared := false
	ipAllowlistCleared := false
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		target, err = lockResetTargetTx(ctx, tx, tenantID, userID)
		if err != nil {
			return err
		}
		now := gtime.Now()
		if err := systemservice.SetAdminPasswordTx(ctx, tx, tenantID, target.Id, "", hash, false,
			do.AdminUser{MustChangePassword: true, LockedUntil: now, LoginFailureResetAt: now}); err != nil {
			return err
		}
		if mfaCleared, err = systemservice.ResetUserMfaTx(ctx, tx, tenantID, target.Id); err != nil {
			return err
		}
		if err := systemservice.BumpAdminSessionVersionTx(ctx, tx, tenantID, target.Id); err != nil {
			return err
		}
		if clearIPAllowlist {
			if ipAllowlistCleared, err = systemconfig.Config().ClearAdminIPAllowlistTx(ctx, tx, tenantID); err != nil {
				return err
			}
		}
		if target.Status != consts.StatusEnabled {
			return nil
		}
		content := "平台管理员已重置您的登录密码，所有已登录的会话均已退出。请使用平台提供的临时密码登录，并按提示设置新密码。"
		if mfaCleared {
			content += "您账号的二次验证也已一并清除，登录后请重新开启。"
		}
		if ipAllowlistCleared {
			content += "本租户的后台登录 IP 白名单也已清空，现在不限制登录地址，请登录后按需重新设置。"
		}
		return inbox.RecordSystemTx(ctx, tx, tenantID, "system", "platform-password-reset:"+strconv.FormatInt(utility.GenID(), 10), target.Id,
			"登录密码已被平台重置", content)
	})
	if err != nil {
		return nil, err
	}
	systemservice.CleanupAdminSessionCache(ctx, tenantID, target.Id)
	if mfaCleared {
		g.Log().Infof(ctx, "平台重置租户管理员密码时清除了二次验证 tenant=%s user=%d operator=%d", tenantID, target.Id, bizctx.UserID(ctx))
	}
	audit := map[string]any{"tenantId": tenantID, "userId": strconv.FormatInt(target.Id, 10), "username": target.Username, "mfaCleared": mfaCleared, "ipAllowlistCleared": ipAllowlistCleared}
	if err := systemservice.Audit().RecordPlatform(ctx, "tenant", "reset-admin-password", tenantID, nil, audit); err != nil {
		g.Log().Errorf(ctx, "写入重置租户管理员密码审计失败 tenant=%s userId=%d error=%s", tenantID, target.Id, safelog.DiagnosticError(err))
	}
	return &model.TenantAdminPasswordResetOutput{UserID: target.Id, Username: target.Username, TemporaryPassword: password, MfaCleared: mfaCleared, IPAllowlistCleared: ipAllowlistCleared}, nil
}

// lockResetTargetTx 锁定目标用户并确认其仍在候选范围内：租户管理员，或租户没有管理员时的启用本地用户。
// 企业身份源账号的密码由身份源管理，不能在这里重置。
func lockResetTargetTx(ctx context.Context, tx gdb.TX, tenantID string, userID int64) (tenantAdminCandidateRow, error) {
	var target tenantAdminCandidateRow
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id, username, real_name, status, local_login_enabled, identity_source_id").
		Where(do.AdminUser{TenantId: tenantID, Id: userID}).LockUpdate().Scan(&target); err != nil && !dbmodel.IsNoRows(err) {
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
