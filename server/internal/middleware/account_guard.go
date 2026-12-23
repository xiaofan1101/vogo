package middleware

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
)

// AccountGuard 校验账号当前可用状态，并在需要时限制需要修改密码或绑定二次验证的账号访问业务接口。
func AccountGuard(r *ghttp.Request) {
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	if tenantId == "" || userId == 0 {
		r.Middleware.Next()
		return
	}

	var row struct {
		Id                      int64       `json:"id"`
		Status                  int         `json:"status"`
		ValidFrom               *gtime.Time `json:"valid_from"`
		ValidUntil              *gtime.Time `json:"valid_until"`
		PasswordChangeRequestID int64       `json:"password_change_request_id"`
		MustChangePassword      bool        `json:"must_change_password"`
		IdentitySourceId        int64       `json:"identity_source_id"`
		LocalLoginEnabled       bool        `json:"local_login_enabled"`
		MfaRequired             bool        `json:"mfa_required"`
		MfaEnabledAt            *gtime.Time `json:"mfa_enabled_at"`
		PasswordChangedAt       *gtime.Time `json:"password_changed_at"`
		SessionVersion          int64       `json:"session_version"`
	}
	mfaSetupRequired := false
	passwordExpired := false
	ipAllowed := true
	if err := tenancy.WithTenantContext(r.GetCtx(), tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, status, identity_source_id, local_login_enabled, valid_from, valid_until, must_change_password, password_change_request_id, mfa_required, mfa_enabled_at, password_changed_at, COALESCE((SELECT version FROM auth_session_version WHERE tenant_id = admin_user.tenant_id AND principal_type = 'admin' AND principal_id = admin_user.id), 0) AS session_version").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			Scan(&row); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		ipAllowed = systemauth.AdminIPAllowedTx(ctx, tx, tenantId, bizctx.ClientIP(ctx))
		if row.Id != 0 && !isMfaSetupExemptRoute(r.Method, r.URL.Path) {
			mfaSetupRequired = systemcredential.AccountMfaSetupRequiredTx(ctx, tx, tenantId, row.MfaEnabledAt, row.MfaRequired)
		}
		if row.Id != 0 && !row.MustChangePassword && !isForcePasswordChangeExemptRoute(r.Method, r.URL.Path) {
			passwordExpired = systemcredential.AdminPasswordExpiredTx(ctx, tx, tenantId, row.PasswordChangedAt, row.LocalLoginEnabled, row.IdentitySourceId)
		}
		return systemsession.ValidateAdminIdentityTx(ctx, tx, tenantId, userId, row.IdentitySourceId)
	}); err != nil {
		// 数据库出错不等于账号失效：回 401 会让前端清掉登录状态，数据库抖动一次就把在线的人全部退出。
		if !inputerror.IsClientError(err) {
			r.SetError(err)
			return
		}
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "access.account_inactive"))
		return
	}
	if row.Id == 0 {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.session_expired"))
		return
	}
	// 后台登录 IP 白名单对每个请求都生效：令牌被带到名单外的网络也不能用，回到登录页后在允许的网络下重新登录。
	if !ipAllowed {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, systemauth.AdminIPNotAllowedKey))
		return
	}
	if !systemsession.SessionVersionsMatch(row.SessionVersion, r.GetCtxVar(consts.CtxKeySessionVersion).Int64()) {
		// 只清理这个过期会话自己的标记；版本更新后重新登录的会话仍然有效。
		if cleanupErr := onlineSvc.RemoveStaleSession(r.GetCtx(), tenantId, userId, r.GetCtxVar(consts.CtxKeySessionId).String()); cleanupErr != nil {
			g.Log().Warningf(r.GetCtx(), "清理过期账号会话失败 error=%s", safelog.DiagnosticError(cleanupErr))
		}
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.session_expired"))
		return
	}
	accountStatus := systemaccess.AccountEffectiveStatusAt(time.Now(), row.Status, row.ValidFrom, row.ValidUntil)
	if accountStatus != systemaccess.AccountEffectiveStatusActive {
		if removeErr := onlineSvc.CleanupSession(r.GetCtx(), tenantId, userId); removeErr != nil {
			g.Log().Warningf(r.GetCtx(), "清理失效账号会话失败 error=%s", safelog.DiagnosticError(removeErr))
		}
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, systemaccess.AccountEffectiveStatusKey(accountStatus)))
		return
	}
	if isForcePasswordChangeExemptRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}
	if bizctx.Current(r.GetCtx()).RequiresPasswordChange(row.PasswordChangeRequestID) {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.password_change_requested"))
		return
	}
	if row.MustChangePassword {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.initial_password_change_required"))
		return
	}
	// 本地密码超过有效天数：与首次改密相同，只能使用修改密码需要的接口。
	if passwordExpired {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.password_expired"))
		return
	}
	// 租户要求后台账号开启二次验证而账号尚未绑定：令牌照常签发，但只能使用绑定二次验证需要的接口。
	if mfaSetupRequired {
		r.SetError(mfaSetupRequiredError())
		return
	}
	r.Middleware.Next()
}

// mfaSetupRequiredError 是尚未绑定二次验证的账号访问其他接口时的错误；专用错误码让前端转到绑定页，
// 包括会话中途才被要求绑定的情况（例如刚在系统配置里打开「要求后台账号开启二次验证」）。
func mfaSetupRequiredError() error {
	return inputerror.New(consts.CodeMfaSetupRequired, "access.mfa_setup_required")
}

// isMfaSetupExemptRoute 是尚未绑定二次验证时仍可使用的接口：修改密码阶段可用的接口，加上查看、开始绑定和确认二次验证。
func isMfaSetupExemptRoute(method, path string) bool {
	if isForcePasswordChangeExemptRoute(method, path) {
		return true
	}
	switch strings.ToUpper(method) + " " + normalizePermissionPath(path) {
	case "GET /admin/user/mfa", "POST /admin/user/mfa/setup", "POST /admin/user/mfa/enable":
		return true
	default:
		return false
	}
}

func isForcePasswordChangeExemptRoute(method, path string) bool {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	switch key {
	case "POST /admin/auth/logout",
		"POST /admin/auth/unlock",
		"GET /admin/auth/codes",
		"GET /admin/auth/field-access",
		"GET /admin/user/info",
		"GET /admin/user/profile",
		"GET /admin/user/preferences",
		"POST /admin/user/change-password",
		"GET /admin/menu/all":
		return true
	default:
		return false
	}
}

var onlineSvc = systemsession.New()
