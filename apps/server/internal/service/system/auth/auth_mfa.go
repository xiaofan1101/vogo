package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemcredential "vogo/internal/service/system/credential"
)

const (
	// LoginMfaTicketTTL 是登录第二步票据的有效期：第一步认证通过后 5 分钟内要完成二次验证。
	LoginMfaTicketTTL = 5 * time.Minute
	// LoginMfaMaxAttempts 是一张票据最多可以尝试的次数，用完即作废，需要重新登录。
	LoginMfaMaxAttempts = 5

	LoginMfaTicketBytes     = 32
	loginMfaTicketKeyPrefix = "vogo:admin:mfa:ticket:"

	LoginMfaRecoveryKey = "auth.login_succeeded_recovery_code"
)

// loginMfaIssueScript 保存票据：只存票据的哈希作为键，值是票据绑定的租户、账号、外部身份 ID（本地为 0）和已尝试次数。
const loginMfaIssueScript = `redis.call('HSET',KEYS[1],'t',ARGV[1],'u',ARGV[2],'n',ARGV[3],'e',ARGV[5],'a',0);redis.call('EXPIRE',KEYS[1],ARGV[4]);return 1`

// loginMfaClaimScript 领取一次尝试：票据不存在返回空；尝试次数超过上限时删除票据并返回空。
const loginMfaClaimScript = `local v=redis.call('HMGET',KEYS[1],'t','u','n','e');if not v[1] then return false end;local a=redis.call('HINCRBY',KEYS[1],'a',1);if a>tonumber(ARGV[1]) then redis.call('DEL',KEYS[1]);return false end;return {v[1],v[2],v[3],tostring(a),v[4]}`

// loginMfaClaim 是票据绑定的账号和本次是第几次尝试。
type loginMfaClaim struct {
	key                string
	tenantId           string
	userId             int64
	username           string
	attempts           int
	externalIdentityID int64
}

func loginMfaTicketInvalidError() error {
	return inputerror.New(consts.CodeMfaTicketInvalid, "auth.mfa_ticket_expired")
}

func loginMfaCodeError() error {
	return inputerror.New(consts.CodePasswordWrong, systemauditlog.LoginMfaFailureKey)
}

func LoginMfaTicketKey(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return loginMfaTicketKeyPrefix + hex.EncodeToString(sum[:])
}

// startLoginMfa 第一步认证和账号状态检查通过、账号开启了二次验证时签发第二步票据：32 字节随机数，Redis 只存哈希，5 分钟有效。
func startLoginMfa(ctx context.Context, user adminLoginAccount, externalIdentityID int64) (*model.LoginOutput, error) {
	raw := make([]byte, LoginMfaTicketBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, gerror.Wrap(err, "generate login MFA ticket")
	}
	ticket := base64.RawURLEncoding.EncodeToString(raw)
	if _, err := g.Redis().Do(ctx, "EVAL", loginMfaIssueScript, 1, LoginMfaTicketKey(ticket),
		user.TenantId, strconv.FormatInt(user.Id, 10), user.Username, int(LoginMfaTicketTTL/time.Second), strconv.FormatInt(externalIdentityID, 10)); err != nil {
		g.Log().Warningf(ctx, "保存二次验证票据失败 error=%s", safelog.DiagnosticError(err))
		return nil, inputerror.Invalid("auth.login_unavailable")
	}
	return &model.LoginOutput{TenantID: user.TenantId, Username: user.Username, UserID: user.Id, MfaRequired: true, MfaTicket: ticket}, nil
}

// claimLoginMfaTicket 领取一次尝试机会；票据格式不对、不存在、过期或次数用完都按失效处理。
func claimLoginMfaTicket(ctx context.Context, ticket string) (loginMfaClaim, error) {
	ticket = strings.TrimSpace(ticket)
	if decoded, err := base64.RawURLEncoding.DecodeString(ticket); err != nil || len(decoded) != LoginMfaTicketBytes {
		return loginMfaClaim{}, loginMfaTicketInvalidError()
	}
	key := LoginMfaTicketKey(ticket)
	value, err := g.Redis().Do(ctx, "EVAL", loginMfaClaimScript, 1, key, LoginMfaMaxAttempts)
	if err != nil {
		g.Log().Warningf(ctx, "读取二次验证票据失败 error=%s", safelog.DiagnosticError(err))
		return loginMfaClaim{}, inputerror.Invalid("auth.login_unavailable")
	}
	fields := value.Strings()
	if value.IsNil() || len(fields) != 5 {
		return loginMfaClaim{}, loginMfaTicketInvalidError()
	}
	userId, idErr := strconv.ParseInt(fields[1], 10, 64)
	attempts, attemptErr := strconv.Atoi(fields[3])
	externalID, extErr := strconv.ParseInt(fields[4], 10, 64)
	if extErr != nil || externalID < 0 || idErr != nil || attemptErr != nil || fields[0] == "" || userId <= 0 {
		return loginMfaClaim{}, loginMfaTicketInvalidError()
	}
	return loginMfaClaim{key: key, tenantId: fields[0], userId: userId, username: fields[2], attempts: attempts, externalIdentityID: externalID}, nil
}

// VerifyLoginMfa 是登录第二步：凭第一步的票据和 6 位动态码或一个恢复码签发令牌。
// 票据最多尝试 LoginMfaMaxAttempts 次、成功即作废；动态码错误写入登录日志并计入账号 + IP 的登录失败锁定。
func (s *Service) VerifyLoginMfa(ctx context.Context, in model.LoginMfaInput) (res *model.LoginOutput, err error) {
	if err = systemcredential.LoginRate(ctx, "", "mfa", "", systemcredential.LocalLoginIPLimit, 0); err != nil {
		return nil, err
	}
	claim, err := claimLoginMfaTicket(ctx, in.Ticket)
	if err != nil {
		return nil, err
	}
	codeFailed, usedRecovery, auditRecorded := false, false, false
	defer func() {
		if auditRecorded {
			return
		}
		msg := "auth.login_succeeded"
		if err != nil {
			msg = adminLoginAuditKey(err)
		} else if usedRecovery {
			msg = LoginMfaRecoveryKey
		}
		if logErr := s.loginLogSvc.Record(ctx, claim.tenantId, claim.userId, claim.username, err == nil, msg); logErr != nil {
			g.Log().Warningf(ctx, "写入登录日志失败 error=%s", safelog.DiagnosticError(logErr))
		}
	}()

	err = tenancy.Service().WithTenantContext(ctx, claim.tenantId, func(ctx context.Context, tx gdb.TX) error {
		user, state, err := loadLoginMfaAccountTx(ctx, tx, claim)
		if err != nil {
			return err
		}
		failureLocked, err := systemauditlog.LoginFailureLockedTx(ctx, tx, claim.tenantId, user.Username, bizctx.ClientIP(ctx), user.FailureResetAt)
		if err != nil {
			return err
		}
		if failureLocked {
			return inputerror.New(consts.CodeNoPermission, "auth.too_many_failures")
		}
		// 签发令牌前重查账号、票据对应的外部身份绑定和身份源状态。
		if err := checkAdminLoginAccountTx(ctx, tx, claim.tenantId, user, claim.externalIdentityID); err != nil {
			return err
		}
		recovery, ok, err := systemcredential.VerifyAccountMfaCodeTx(ctx, tx, state, in.Code, true)
		if err != nil {
			return err
		}
		if !ok {
			codeFailed = true
			return loginMfaCodeError()
		}
		usedRecovery = recovery
		// 票据在提交前删除，删除失败（并发请求已用掉）时回滚，同一张票据只能换一次令牌。
		deleted, err := g.Redis().Do(ctx, "DEL", claim.key)
		if err != nil {
			g.Log().Warningf(ctx, "作废二次验证票据失败 error=%s", safelog.DiagnosticError(err))
			return inputerror.Invalid("auth.login_unavailable")
		}
		if deleted.Int() != 1 {
			return loginMfaTicketInvalidError()
		}
		res, err = s.issueAdminLoginTx(ctx, tx, user)
		return err
	})
	if codeFailed {
		auditRecorded = true
		return nil, recordLoginMfaFailure(ctx, claim)
	}
	if err != nil {
		return nil, err
	}
	if usedRecovery {
		g.Log().Infof(ctx, "后台账号使用恢复码完成登录 tenant=%s user=%d", claim.tenantId, claim.userId)
	}
	if err = saveAdminLoginSession(ctx, res); err != nil {
		return nil, err
	}
	return res, nil
}

// recordLoginMfaFailure 记录一次动态码错误并返回给前端的错误。失败记录是登录失败锁定的计数依据，写入失败时不能当作普通的验证码错误返回。
// 这张票据的次数用完时立即作废，前端回到登录入口。
func recordLoginMfaFailure(ctx context.Context, claim loginMfaClaim) error {
	g.Log().Warningf(ctx, "后台登录二次验证失败 tenant=%s user=%d ip=%s attempt=%d", claim.tenantId, claim.userId, bizctx.ClientIP(ctx), claim.attempts)
	if err := loginLogSvc.Record(ctx, claim.tenantId, claim.userId, claim.username, false, systemauditlog.LoginMfaFailureKey); err != nil {
		return gerror.Wrap(err, "记录登录失败失败")
	}
	if claim.attempts < LoginMfaMaxAttempts {
		return loginMfaCodeError()
	}
	if _, err := g.Redis().Do(ctx, "DEL", claim.key); err != nil {
		g.Log().Warningf(ctx, "作废二次验证票据失败 error=%s", safelog.DiagnosticError(err))
	}
	return inputerror.New(consts.CodeMfaTicketInvalid, "auth.mfa_too_many_failures")
}

// loadLoginMfaAccountTx 锁定票据绑定的账号；账号已删除、改名或二次验证已被关闭、重置时票据失效。
func loadLoginMfaAccountTx(ctx context.Context, tx gdb.TX, claim loginMfaClaim) (adminLoginAccount, systemcredential.AccountMfaState, error) {
	var user adminLoginAccount
	err := dao.AdminUser.Ctx(ctx).TX(tx).Fields(adminLoginAccountFields).
		Where(do.AdminUser{TenantId: claim.tenantId, Id: claim.userId}).LockUpdate().Scan(&user)
	if err != nil && !pgmodel.IsNoRows(err) {
		return user, systemcredential.AccountMfaState{}, err
	}
	if user.Id == 0 || user.Username != claim.username || user.MfaEnabledAt == nil {
		return user, systemcredential.AccountMfaState{}, loginMfaTicketInvalidError()
	}
	state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, claim.tenantId, claim.userId)
	if err != nil {
		return user, state, err
	}
	if !state.Enabled() {
		return user, state, loginMfaTicketInvalidError()
	}
	return user, state, nil
}

var loginLogSvc = systemauditlog.NewLoginLogService()
