package auth

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/captcha"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
	"vogo/internal/service/passwordreset"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/passwordcheck"
	"vogo/utility/snowflake"
)

// 后台找回密码按来源 IP 段的限额：账号级的 60 秒 / 24 小时限额之外，再挡住同一来源轮换用户名批量发送或猜测。
const (
	adminPasswordResetSendIPLimit  = 20
	adminPasswordResetResetIPLimit = 30
	adminPasswordResetIPWindow     = 10 * time.Minute
)

var passwordResetCodePattern = regexp.MustCompile(`^[0-9]{6}$`)

// AdminPasswordResetDeliver 投递验证码；测试替换为同步记录，生产在后台发送。
var AdminPasswordResetDeliver = passwordreset.Deliver

// adminPasswordResetAccount 是找回密码需要的后台用户字段。
type adminPasswordResetAccount struct {
	Id                int64       `json:"id"`
	Username          string      `json:"username"`
	LastLoginAt       *gtime.Time `json:"last_login_at"`
	LockedUntil       *gtime.Time `json:"locked_until"`
	Password          string      `json:"password"`
	Email             string      `json:"email"`
	Phone             string      `json:"phone"`
	Status            int         `json:"status"`
	LocalLoginEnabled bool        `json:"local_login_enabled"`
	IdentitySourceId  int64       `json:"identity_source_id"`
	ValidFrom         *gtime.Time `json:"valid_from"`
	ValidUntil        *gtime.Time `json:"valid_until"`
}

// eligible 判断账号能否找回密码：启用、在有效期内、允许本地密码登录且不归企业身份源管理。
func (a adminPasswordResetAccount) eligible(now time.Time) bool {
	return a.Id > 0 && a.LocalLoginEnabled && a.IdentitySourceId == 0 &&
		systemaccess.AccountEffectiveStatusAt(now, a.Status, a.ValidFrom, a.ValidUntil) == systemaccess.AccountEffectiveStatusActive
}

// receiver 返回该方式绑定的邮箱或手机号；未绑定时返回空串。
func (a adminPasswordResetAccount) receiver(channel string) string {
	if channel == passwordreset.ChannelEmail {
		return strings.TrimSpace(a.Email)
	}
	return strings.TrimSpace(a.Phone)
}

// AdminPasswordResetSubject 返回后台账号找回验证码的凭证，后台代发和撤销都用它，与本人申请的落在同一个凭证上。
func AdminPasswordResetSubject(tenant, username string) passwordreset.Subject {
	return adminPasswordResetSubject(tenant, username)
}

func adminPasswordResetSubject(tenant, username string) passwordreset.Subject {
	return passwordreset.Subject{Realm: passwordreset.RealmAdmin, TenantID: tenant, Account: strings.ToLower(username)}
}

// adminPasswordResetError 把验证码引擎的错误换成可以展示给用户的提示。
func adminPasswordResetError(err error) error {
	switch {
	case errors.Is(err, passwordreset.ErrTooFrequent):
		return inputerror.Invalid("common.too_frequent")
	case errors.Is(err, passwordreset.ErrInvalidCode):
		return inputerror.Invalid("auth.reset_code_invalid")
	case errors.Is(err, passwordreset.ErrUnavailable):
		return inputerror.Invalid("auth.reset_unavailable")
	}
	return err
}

// findAdminPasswordResetAccountTx 按租户和用户名（与登录一致，区分大小写）查找账号；lock 为 true 时锁定该行。
func findAdminPasswordResetAccountTx(ctx context.Context, tx gdb.TX, tenant, username string, lock bool) (adminPasswordResetAccount, error) {
	var account adminPasswordResetAccount
	query := dao.AdminUser.Ctx(ctx).TX(tx).
		Fields("id, username, password,last_login_at,locked_until,email, phone, status, local_login_enabled, identity_source_id, valid_from, valid_until").
		Where(do.AdminUser{TenantId: tenant, Username: username})
	if lock {
		query = query.LockUpdate()
	}
	if err := query.Scan(&account); err != nil && !pgmodel.IsNoRows(err) {
		return account, err
	}
	return account, nil
}

// findAdminPasswordResetAccount 在租户上下文里查找账号；租户不存在时当作账号不存在。
func findAdminPasswordResetAccount(ctx context.Context, tenant, username string) (adminPasswordResetAccount, error) {
	if _, err := tenancy.GetTenantScope(ctx, tenant); err != nil {
		return adminPasswordResetAccount{}, nil
	}
	var account adminPasswordResetAccount
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		account, err = findAdminPasswordResetAccountTx(ctx, tx, tenant, username, false)
		return err
	})
	return account, err
}

// PasswordResetOptions 返回租户可用的找回方式，只反映通道是否配置好；租户不存在时都不可用。
func (s *Service) PasswordResetOptions(ctx context.Context, tenantID string) model.PasswordResetOptionsOutput {
	tenant := bizctx.NormalizeTenantID(tenantID)
	if _, err := tenancy.GetTenantScope(ctx, tenant); err != nil {
		return model.PasswordResetOptionsOutput{}
	}
	options := passwordreset.ChannelOptions(ctx, tenant)
	return model.PasswordResetOptionsOutput{Email: options.Email, SMS: options.SMS}
}

// VerifyPasswordResetCaptcha 校验发送找回密码验证码前的图形验证码，测试可替换。
// 发送验证码总是要求图形验证码：每次发送都可能产生一封邮件或一条付费短信。
var VerifyPasswordResetCaptcha = captcha.Verify

// SendPasswordResetCode 是找回密码第一步。无论账号是否存在、是否停用、是否绑定该方式，返回都相同；
// 只有账号可以找回且绑定了该方式时才真正签发并投递验证码。
func (s *Service) SendPasswordResetCode(ctx context.Context, in model.AdminPasswordResetSendInput) (*model.PasswordResetSendOutput, error) {
	tenant := bizctx.NormalizeTenantID(in.TenantID)
	username := strings.TrimSpace(in.Username)
	if username == "" {
		return nil, inputerror.Invalid("auth.username_required")
	}
	if in.Channel != passwordreset.ChannelEmail && in.Channel != passwordreset.ChannelSMS {
		return nil, inputerror.Invalid("auth.reset_channel_invalid")
	}
	if err := VerifyPasswordResetCaptcha(ctx, in.CaptchaID, in.CaptchaAnswer); err != nil {
		return nil, err
	}
	if err := passwordreset.LimitIP(ctx, passwordreset.RealmAdmin, "send", adminPasswordResetSendIPLimit, adminPasswordResetIPWindow); err != nil {
		return nil, adminPasswordResetError(err)
	}
	subject := adminPasswordResetSubject(tenant, username)
	if err := passwordreset.Reserve(ctx, subject); err != nil {
		return nil, adminPasswordResetError(err)
	}
	result := &model.PasswordResetSendOutput{Message: passwordreset.SentMessage(ctx), RetryAfterSeconds: int(passwordreset.ResendInterval / time.Second)}
	account, err := findAdminPasswordResetAccount(ctx, tenant, username)
	if err != nil {
		return nil, err
	}
	receiver := account.receiver(in.Channel)
	if !account.eligible(time.Now()) || receiver == "" {
		return result, nil
	}
	code, err := passwordreset.Issue(ctx, subject, account.Id)
	if err != nil {
		return nil, adminPasswordResetError(err)
	}
	AdminPasswordResetDeliver(ctx, passwordreset.Delivery{Realm: passwordreset.RealmAdmin, TenantID: tenant, Channel: in.Channel, Receiver: receiver, Code: code})
	return result, nil
}

// ResetPasswordByCode 是找回密码第二步：核对验证码后设置新密码，解除登录锁定，并让该用户已有的全部会话失效。
func (s *Service) ResetPasswordByCode(ctx context.Context, in model.AdminPasswordResetInput) error {
	tenant := bizctx.NormalizeTenantID(in.TenantID)
	username := strings.TrimSpace(in.Username)
	if username == "" || !passwordResetCodePattern.MatchString(in.Code) {
		return inputerror.Invalid("auth.reset_code_invalid")
	}
	if err := passwordreset.LimitIP(ctx, passwordreset.RealmAdmin, "reset", adminPasswordResetResetIPLimit, adminPasswordResetIPWindow); err != nil {
		return adminPasswordResetError(err)
	}
	// 按目标租户的密码规则校验；规则不满足时不核对验证码，也不计输错次数。
	tenantCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant})
	if err := systemcredential.ValidatePassword(tenantCtx, in.NewPassword); err != nil {
		return err
	}
	subject := adminPasswordResetSubject(tenant, username)
	account, err := findAdminPasswordResetAccount(ctx, tenant, username)
	if err != nil {
		return err
	}
	// 账号不存在时没有签发过验证码，Verify 一定失败，返回与验证码错误相同的提示。
	if in.Invitation {
		subject = passwordreset.Invitation(tenant, account.Id, account.Email, false)
	}
	if err := passwordreset.Verify(ctx, subject, account.Id, in.Code); err != nil {
		return adminPasswordResetError(err)
	}
	release, err := systemcredential.LoginPasswordSlots.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	hash, err := systemcredential.HashPassword(in.NewPassword)
	if err != nil {
		return err
	}
	err = tenancy.WithTenantContext(tenantCtx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return applyAdminPasswordResetTx(ctx, tx, tenant, username, subject, in, hash)
	})
	if err != nil {
		return adminPasswordResetError(err)
	}
	systemsession.CleanupAdminSessionCache(ctx, tenant, account.Id)
	return nil
}

// applyAdminPasswordResetTx 在锁住用户行后复核账号、写入新密码并消费验证码。验证码在新密码通过校验并写入后才消费，
// 并发提交同一验证码只有一个能成功。
func applyAdminPasswordResetTx(ctx context.Context, tx gdb.TX, tenant, username string, subject passwordreset.Subject, in model.AdminPasswordResetInput, hash string) error {
	account, err := findAdminPasswordResetAccountTx(ctx, tx, tenant, username, true)
	if err != nil {
		return err
	}
	if !account.eligible(time.Now()) {
		return passwordreset.ErrInvalidCode
	}
	var verified *gtime.Time
	if in.Invitation {
		if account.LastLoginAt != nil || account.Password == "" || account.Email == "" || subject.Target != account.Email || account.LockedUntil != nil && account.LockedUntil.After(gtime.Now()) {
			return passwordreset.ErrInvalidCode
		}
		verified = gtime.Now()
	}
	if passwordcheck.Matches(account.Password, in.NewPassword) {
		return inputerror.Invalid("auth.new_password_same")
	}
	// 不清除手动锁定：锁定由管理员解除，与会员找回密码一致。
	if err := systemcredential.SetAdminPasswordTx(ctx, tx, tenant, account.Id, in.NewPassword, hash, true,
		do.AdminUser{EmailVerifiedAt: verified, PasswordChangeRequestId: 0, MustChangePassword: false, LoginFailureResetAt: gtime.Now(), UpdatedBy: account.Id}); err != nil {
		return err
	}
	// 新密码通过历史密码检查、写入之后才消费验证码：消费在 Redis 里，事务回滚撤不回来；先消费的话，
	// 新密码和用过的重复时验证码白白作废，用户换个密码也提交不了。验证码在事务前已经用 Verify 核对过。
	if err := passwordreset.Consume(ctx, subject, account.Id, in.Code); err != nil {
		return err
	}
	if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenant, account.Id); err != nil {
		return err
	}
	if err := recordAdminPasswordResetAuditTx(ctx, tx, tenant, account); err != nil {
		return err
	}
	return inbox.RecordSystemTx(ctx, tx, tenant, "system", inbox.PasswordResetPrefix+strconv.FormatInt(snowflake.GenID(), 10), account.Id,
		inbox.SystemText{TitleKey: "inbox.password_reset_title", ContentKey: "inbox.password_reset_content"})
}

// recordAdminPasswordResetAuditTx 写一条操作日志：记录谁、从哪里找回了密码，不记录验证码和密码。
func recordAdminPasswordResetAuditTx(ctx context.Context, tx gdb.TX, tenant string, account adminPasswordResetAccount) error {
	detail, err := json.Marshal(map[string]any{"traceId": bizctx.Current(ctx).TraceID, "userId": account.Id, "username": account.Username})
	if err != nil {
		return err
	}
	title, titleParams := systemauditlog.OperationLogTitle("auth", "forgot-password")
	_, err = dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: snowflake.GenID(), TenantId: tenant, UserId: account.Id, Username: account.Username,
		Title: title, TextParams: systemauditlog.OperationLogTitleParams(titleParams), Method: "POST", Url: "/admin/auth/forgot-password/reset", Ip: bizctx.ClientIP(ctx),
		UserAgent: bizctx.Current(ctx).UserAgent, RequestBody: string(detail), Status: 1, FinishedAt: gtime.Now()}).Insert()
	if err != nil {
		g.Log().Errorf(ctx, "写入找回密码操作日志失败 tenant=%s userId=%d", tenant, account.Id)
		return err
	}
	logforward.MarkNew(ctx, tenant, logforward.Operation)
	return nil
}
