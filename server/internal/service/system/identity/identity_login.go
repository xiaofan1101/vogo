package identity

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/snowflake"
)

func identityNonce() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// The caller never chooses an enterprise tenant. Resolve it from the trusted HTTP host.
func identityPublicContext(ctx context.Context) (context.Context, error) {
	config, err := tenantRuntimeSvc.PublicConfig(ctx, &model.TenantPublicConfigInput{Host: bizctx.Host(ctx)})
	if err != nil {
		return ctx, err
	}
	return bizctx.WithValues(ctx, bizctx.Values{TenantID: config.TenantId}), nil
}
func (s *Service) Providers(ctx context.Context) ([]model.IdentityPublicProvider, error) {
	ctx, err := identityPublicContext(ctx)
	if err != nil {
		return nil, err
	}
	out := []model.IdentityPublicProvider{}
	err = tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		return dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: bizctx.TenantID(ctx), Status: 1}).WhereNotIn("kind", []string{"moka", "beisen"}).Fields("id,name,kind").Order("id").Limit(50).Scan(&out)
	})
	return out, err
}
func publicIdentitySource(ctx context.Context, id int64) (context.Context, entity.AdminIdentitySource, directory.Config, error) {
	var source entity.AdminIdentitySource
	var cfg directory.Config
	ctx, err := identityPublicContext(ctx)
	if err != nil {
		return ctx, source, cfg, err
	}
	err = tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		var err error
		source, err = sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if source.Status != 1 || (directory.Config{Kind: source.Kind}).DataOnly() {
			return directory.ErrCredentials
		}
		cfg, err = sourceConfig(ctx, source)
		return err
	})
	return ctx, source, cfg, err
}
func (s *Service) Authorize(ctx context.Context, id int64) (string, string, error) {
	ctx, source, cfg, err := publicIdentitySource(ctx, id)
	if err != nil {
		return "", "", directory.ErrCredentials
	}
	if err := identityRedirectRate(ctx); err != nil {
		return "", "", err
	}
	// 回调地址只在保存时校验过，访问 IdP 之前按租户当前的域名和部署配置复查，失效时返回配置错误。
	if err := identitySourceCallbacksTrusted(ctx, source.TenantId, source.Id, cfg); err != nil {
		return "", "", err
	}
	state, err := identityNonce()
	if err != nil {
		return "", "", err
	}
	browser, err := identityNonce()
	if err != nil {
		return "", "", err
	}
	bounded, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	location, err := directory.Authorization(bounded, cfg, state, browser)
	if err != nil {
		return "", "", err
	}
	err = tenancy.WithTenantContext(ctx, source.TenantId, func(ctx context.Context, tx gdb.TX) error {
		current, err := sourceTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if current.Status != 1 || current.Version != source.Version {
			return directory.ErrCredentials
		}
		return pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Data(do.AdminIdentityTicket{Id: snowflake.GenID(), TenantId: source.TenantId, SourceId: id, SourceVersion: source.Version, StateHash: systemcredential.IdentityHash(state), BrowserHash: systemcredential.IdentityHash(browser), ExpiresAt: gtime.New(time.Now().Add(5 * time.Minute))}).Insert())
	})
	return location, browser, err
}
func (s *Service) Callback(ctx context.Context, state, code, browser string) (*model.LoginOutput, error) {
	if len(state) != 64 || len(browser) != 64 || code == "" || len(code) > 4096 {
		return nil, directory.ErrCredentials
	}
	ctx, err := identityPublicContext(ctx)
	if err != nil {
		return nil, directory.ErrCredentials
	}
	var ticket entity.AdminIdentityTicket
	err = tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		var err error
		ticket, err = consumeIdentityTicketTx(ctx, tx, state, browser)
		return err
	})
	if err != nil {
		return nil, directory.ErrCredentials
	}
	ctx, source, cfg, err := publicIdentitySource(ctx, ticket.SourceId)
	if err != nil || source.Version != ticket.SourceVersion {
		return nil, directory.ErrCredentials
	}
	// 票据已经作废；兑换授权码或取出 SAML 结果之前再复查回调地址，发起之后才转走的域名拿到票据也兑换不了。
	if err := identitySourceCallbacksTrusted(ctx, source.TenantId, source.Id, cfg); err != nil {
		return nil, err
	}
	if cfg.Kind == "saml" {
		if code != "saml" {
			return nil, directory.ErrCredentials
		}
		user, err := identitySAMLUser(ctx, ticket)
		if err != nil {
			return nil, directory.ErrCredentials
		}
		return completeIdentityLogin(ctx, source, cfg, user)
	}
	provider, err := directory.New(cfg)
	if err != nil {
		return nil, directory.ErrCredentials
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	user, err := directory.ExchangeAuthorization(bounded, provider, cfg, code, state, browser)
	if err != nil {
		return nil, directory.ErrCredentials
	}
	return completeIdentityLogin(ctx, source, cfg, user)
}

// Consumption commits before exchanging the code, so provider errors cannot make a ticket reusable.
func consumeIdentityTicketTx(ctx context.Context, tx gdb.TX, state, browser string) (entity.AdminIdentityTicket, error) {
	var ticket entity.AdminIdentityTicket
	if len(state) != 64 || len(browser) != 64 {
		return ticket, directory.ErrCredentials
	}
	if err := identityOptional(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: bizctx.TenantID(ctx), StateHash: systemcredential.IdentityHash(state), BrowserHash: systemcredential.IdentityHash(browser)}).WhereGT("expires_at", gtime.Now()).Fields("id,tenant_id,source_id,source_version,payload").LockUpdate().Scan(&ticket)); err != nil {
		return ticket, err
	}
	if ticket.Id == 0 {
		return ticket, directory.ErrCredentials
	}
	err := pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: bizctx.TenantID(ctx), Id: ticket.Id}).Delete())
	return ticket, err
}
func (s *Service) PasswordLogin(ctx context.Context, id int64, username, password string) (out *model.LoginOutput, err error) {
	ctx, source, cfg, err := publicIdentitySource(ctx, id)
	if err != nil || cfg.Kind != "ldap" {
		return nil, directory.ErrCredentials
	}
	provider, err := directory.New(cfg)
	if err != nil {
		return nil, directory.ErrCredentials
	}
	user, name, err := identityPasswordAuthenticate(ctx, source, provider, username, password)
	var unavailable *identityDirectoryUnavailableError
	if errors.As(err, &unavailable) {
		// 目录不可用、超时只留记录，不计入失败锁定，不能让输对密码的人被锁。
		g.Log().Warningf(ctx, "企业目录密码登录时目录不可用 source=%d error=%s", id, safelog.DiagnosticError(unavailable.cause))
		if recordErr := s.loginLogSvc.Record(ctx, source.TenantId, systemauditlog.UnresolvedLoginUserId, name, false, identityUnavailableKey); recordErr != nil {
			g.Log().Warningf(ctx, "写入登录日志失败 source=%d error=%s", id, safelog.DiagnosticError(recordErr))
		}
		return nil, directory.ErrUnavailable
	}
	if err != nil {
		return nil, err
	}
	// 后续的本地登录（Auth().Login）自己记录成功或失败，这里不再重复记录。
	return completeIdentityLogin(ctx, source, cfg, user)
}

// identityUnavailableKey 企业目录不可用导致登录失败时写入登录日志的说明，不计入失败锁定。
const identityUnavailableKey = "auth.identity_unavailable"

// identityDirectoryUnavailableError 询问企业目录时的非凭据错误（连接失败、超时等），不计入失败锁定。
type identityDirectoryUnavailableError struct{ cause error }

func (e *identityDirectoryUnavailableError) Error() string { return e.cause.Error() }
func (e *identityDirectoryUnavailableError) Unwrap() error { return e.cause }

// identityPasswordAuthenticate 企业目录账号密码校验，企业密码登录和身份源连接测试共用：询问目录之前按规范化后的用户名限流、
// 检查失败锁定；目录找到账号条目后、校验密码之前，再按“身份源 + 条目稳定标识”限流、按条目登录名检查失败锁定。
// 限流和锁定拒绝的请求不记失败，否则锁定会被持续续上。只有目录明确判定账号或密码错误才记一条失败（计入失败锁定），
// 写入失败时返回错误，不能当作普通的凭据错误。返回的名字是写登录日志用的名字。
// 错误：directory.ErrCredentials 为凭据错误；*identityDirectoryUnavailableError 为目录不可用；其他（限流、锁定、写日志失败）原样返回。
func identityPasswordAuthenticate(ctx context.Context, source entity.AdminIdentitySource, provider directory.Provider, username, password string) (directory.User, string, error) {
	name, err := IdentityPasswordLoginGate(ctx, source.Id, username)
	if err != nil {
		return directory.User{}, name, err
	}
	var entry directory.User
	var gateErr error
	bounded, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	user, err := directory.AuthenticatePassword(bounded, provider, name, password, func(found directory.User) error {
		entry = found
		gateErr = identityEntryLoginGate(ctx, source.Id, name, found)
		return gateErr
	})
	if gateErr != nil {
		return directory.User{}, name, gateErr
	}
	if err == nil {
		return user, name, nil
	}
	recordName := identityFailureRecordName(name, entry)
	if !errors.Is(err, directory.ErrCredentials) {
		return directory.User{}, recordName, &identityDirectoryUnavailableError{cause: err}
	}
	if recordErr := loginLogSvc.Record(ctx, source.TenantId, systemauditlog.UnresolvedLoginUserId, recordName, false, systemauditlog.IdentityLoginFailureKey); recordErr != nil {
		return directory.User{}, recordName, gerror.Wrap(recordErr, "记录登录失败失败")
	}
	return directory.User{}, recordName, directory.ErrCredentials
}

// IdentityPasswordLoginGate 在询问企业目录之前限流并检查失败锁定：锁定期间不再校验密码，响应不能用来判断密码对错。
// 用户名先规范化（见 normalizeIdentityLoginName），按规范化后的名字计数、记日志并交给目录；无法规范化的名字不交给目录。
func IdentityPasswordLoginGate(ctx context.Context, sourceId int64, username string) (string, error) {
	name, ok := normalizeIdentityLoginName(username)
	if !ok {
		return "", directory.ErrCredentials
	}
	if err := identityLoginRate(ctx, sourceId, name); err != nil {
		return name, err
	}
	return name, identityFailureLockCheck(ctx, name)
}

// identityEntryLoginGate 目录按用户名找到账号条目之后、校验密码之前再检查一次：同一条目的各种写法共用按稳定标识计数的限流，
// 失败锁定按条目的登录名统计（凭据错误也记在这个名字上，见 identityFailureRecordName）。
func identityEntryLoginGate(ctx context.Context, sourceId int64, typed string, entry directory.User) error {
	if entry.ID != "" {
		if err := systemcredential.LoginRate(ctx, bizctx.TenantID(ctx), "identity-entry", systemcredential.AccountAtClientIP(ctx, strconv.FormatInt(sourceId, 10)+"#"+entry.ID), 0, identityLoginAccountLimit); err != nil {
			return err
		}
	}
	if name := identityFailureRecordName(typed, entry); name != typed {
		return identityFailureLockCheck(ctx, name)
	}
	return nil
}

// identityFailureLockCheck 检查这个 IP 是否因登录失败过多被暂停登录该名字。
func identityFailureLockCheck(ctx context.Context, name string) error {
	tenantId := bizctx.TenantID(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		locked, err := systemauditlog.LoginFailureLockedTx(ctx, tx, tenantId, name, bizctx.ClientIP(ctx), nil)
		if err != nil {
			return err
		}
		if locked {
			return inputerror.New(consts.CodeNoPermission, "auth.too_many_failures")
		}
		return nil
	})
}

func completeIdentityLogin(ctx context.Context, source entity.AdminIdentitySource, cfg directory.Config, user directory.User) (*model.LoginOutput, error) {
	if cfg.DataOnly() || (directory.Config{Kind: source.Kind}).DataOnly() {
		return nil, directory.ErrCredentials
	}
	var username string
	var externalID int64
	maintenanceBlocked := false
	err := tenancy.WithTenantContext(ctx, source.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemorg.LockEmployeeDirectoryTx(ctx, tx); err != nil {
			return err
		}
		current, err := sourceTx(ctx, tx, source.Id, true)
		if err != nil {
			return err
		}
		if current.Status != 1 || current.Version != source.Version || !user.Eligible(cfg) {
			return directory.ErrCredentials
		}
		inMaintenance, err := tenancy.InMaintenanceTx(ctx, tx, source.TenantId)
		if err != nil {
			return err
		}
		var id int64
		if inMaintenance {
			// 维护期间数据只能看不能改：不按目录开户、改部门和角色，只让已经关联好的账号登录，没有关联账号的提示维护中。
			value, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).
				Where(do.AdminExternalIdentity{TenantId: source.TenantId, SourceId: source.Id, ExternalId: user.ID, Status: "active"}).
				Fields("user_id").Value()
			if err != nil {
				return err
			}
			if id = value.Int64(); id == 0 {
				maintenanceBlocked = true
				return nil
			}
		} else if id, err = applyDirectoryLoginTx(ctx, tx, current, cfg, user); err != nil {
			return err
		}
		if id == 0 {
			return nil
		}
		value, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: source.TenantId, Id: id}).Fields("username").Value()
		if err != nil {
			return err
		}
		username = value.String()
		value, err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: source.TenantId, SourceId: source.Id, UserId: id, Status: "active"}).Fields("id").Value()
		if err != nil {
			return err
		}
		externalID = value.Int64()
		return nil
	})
	if maintenanceBlocked {
		return nil, inputerror.New(consts.CodeNoPermission, "tenancy.tenant_in_maintenance")
	}
	if err != nil || externalID == 0 {
		return nil, directory.ErrCredentials
	}
	return authSvc.Login(ctx, model.LoginInput{Username: username, TenantID: source.TenantId, ExternalIdentityID: externalID})
}

// applyDirectoryLoginTx 按目录里的资料开户或更新账号、部门和身份源授予的角色，返回账号编号（没有对应账号时为 0）。
func applyDirectoryLoginTx(ctx context.Context, tx gdb.TX, current entity.AdminIdentitySource, cfg directory.Config, user directory.User) (int64, error) {
	_, orgs, err := identityRowsTx(ctx, tx, current)
	if err != nil {
		return 0, err
	}
	orgMap := map[string]int64{}
	for _, d := range orgs {
		if d.Status == "active" {
			orgMap[d.ExternalId] = d.DeptId
		}
	}
	mappings, err := sourceMappingsTx(ctx, tx, current.Id)
	if err != nil {
		return 0, err
	}
	return applyIdentityUserTx(ctx, tx, current, cfg, user, orgMap, mappings, current.AutoCreate)
}

func (s *Service) Accounts(ctx context.Context, q model.IdentityQuery) ([]model.IdentityAccount, int, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, 0, err
	}
	items := []model.IdentityAccount{}
	total := 0
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		source, err := sourceTx(ctx, tx, q.SourceId, false)
		if err != nil {
			return err
		}
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		fields, err := systemaccess.CurrentFieldPermissions(ctx)
		if err != nil {
			return err
		}
		names := identityAccountNamesFor(fields)
		hr := (directory.Config{Kind: source.Kind}).DataOnly()
		query := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: bizctx.TenantID(ctx), SourceId: q.SourceId})
		query = identityAccountsInScope(ctx, tx, query, scope, hr)
		query = names.whereKeyword(query, q.Keyword)
		if q.Status != "" {
			query = query.Where("status", q.Status)
		}
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		page, size := systemorg.IdentityPage(q)
		var rows []entity.AdminExternalIdentity
		if err = query.Fields("id,source_id,user_id,external_id,username,display_name,status,reason,verified_at,valid_until,snapshot,employee_id").OrderDesc("id").Page(page, size).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			// 原因存的是编码，按查看人的语言渲染。
			item := names.present(model.IdentityAccount{EmployeeId: row.EmployeeId, Id: row.Id, SourceId: row.SourceId, UserId: row.UserId, ExternalId: row.ExternalId, Username: row.Username, DisplayName: row.DisplayName, Status: row.Status, Reason: i18n.T(ctx, row.Reason, nil), VerifiedAt: row.VerifiedAt, ValidUntil: row.ValidUntil})
			if hr {
				if err = employeeFields(ctx, row, &item); err != nil {
					return err
				}
			}
			items = append(items, item)
		}
		if hr {
			items, err = presentEmployeeAccountsTx(ctx, tx, items, scope, fields)
		}
		return err
	})
	return items, total, err
}
func (s *Service) Bind(ctx context.Context, identityID, userID int64) error {
	if err := identityPermission(ctx, "bind"); err != nil {
		return err
	}
	tenant := bizctx.TenantID(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := systemorg.LockEmployeeDirectoryTx(ctx, tx); err != nil {
			return err
		}
		var row entity.AdminExternalIdentity
		if err := identityOptional(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: identityID}).Fields("id,source_id,user_id,status,employee_id").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return inputerror.Invalid("identity.record_not_found")
		}
		source, err := sourceTx(ctx, tx, row.SourceId, true)
		if err != nil {
			return err
		}
		if (directory.Config{Kind: source.Kind}).DataOnly() {
			return inputerror.Invalid("identity.hr_source_cannot_bind")
		}
		if source.Status != 1 {
			return inputerror.Invalid("identity.source_disabled")
		}
		if row.UserId > 0 && row.UserId != userID {
			return inputerror.Invalid("identity.already_linked")
		}
		if row.EmployeeId > 0 {
			n, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, EmployeeId: row.EmployeeId}).WhereNotNull("user_id").WhereNot("user_id", userID).Count()
			if err != nil {
				return err
			}
			if n > 0 {
				return inputerror.Invalid("identity.employee_has_account")
			}
		}
		var user entity.AdminUser
		if err := identityOptional(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("id,identity_source_id,username").LockUpdate().Scan(&user)); err != nil {
			return err
		}
		if user.Id == 0 || user.IdentitySourceId != 0 && user.IdentitySourceId != row.SourceId {
			return inputerror.Invalid("identity.account_unavailable")
		}
		if err := systemaccess.CheckUserDataScopeAccess(ctx, userID); err != nil {
			return err
		}
		// 绑定后用自己的企业身份就能登录这个账号，与重置密码一样要求目标权限不超出操作人。
		superRoleId, err := systemguard.LockPlatformSuperAdminRoleTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if _, err := systemguard.EnsureAccountManageableTx(ctx, tx, tenant, bizctx.UserID(ctx), superRoleId, userID); err != nil {
			return err
		}
		protected, err := dao.AdminRole.Ctx(ctx).TX(tx).As("r").InnerJoin("admin_user_role ur", "ur.role_id=r.id AND ur.tenant_id=r.tenant_id AND ur.deleted_at IS NULL").Where("r.tenant_id", tenant).Where("ur.user_id", userID).Where("r.is_builtin", true).Count()
		if err != nil {
			return err
		}
		if protected > 0 {
			return inputerror.Invalid("identity.builtin_admin_local_only")
		}
		if err := systemorg.BindEmployeeAccountTx(ctx, tx, row.EmployeeId, userID, false); err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Data(do.AdminUser{IdentitySourceId: row.SourceId, LocalLoginEnabled: false, PasswordChangeRequestId: 0, MustChangePassword: false}).Update()); err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: identityID}).Data(do.AdminExternalIdentity{UserId: userID, Status: "disabled", Reason: "identity.reason_pending_verification", SourceVersion: 0, ValidUntil: gtime.Now()}).Update()); err != nil {
			return err
		}
		return systemsession.BumpAdminSessionVersionTx(ctx, tx, tenant, userID)
	})
}
func (s *Service) Revoke(ctx context.Context, id int64) error {
	if err := identityPermission(ctx, "bind"); err != nil {
		return err
	}
	tenant := bizctx.TenantID(ctx)
	return protection.GrantChange(ctx, tenant, true, func(ctx context.Context, tx gdb.TX) error {
		var row entity.AdminExternalIdentity
		if err := identityOptional(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: id}).Fields("id,source_id,user_id").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return inputerror.Invalid("identity.record_not_found")
		}
		source, err := sourceTx(ctx, tx, row.SourceId, true)
		if err != nil {
			return err
		}
		if (directory.Config{Kind: source.Kind}).DataOnly() {
			return inputerror.Invalid("identity.hr_source_no_login")
		}
		// 和绑定一样，只能撤销自己可以管理的账号的绑定：账号在数据范围内，且权限不超出操作人。
		// 取得租户授权锁后，依次锁定身份记录、身份源和平台超级管理员角色。
		if row.UserId > 0 {
			if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, row.UserId); err != nil {
				return err
			}
			superRoleId, err := systemguard.LockPlatformSuperAdminRoleTx(ctx, tx, tenant)
			if err != nil {
				return err
			}
			if _, err := systemguard.EnsureAccountManageableTx(ctx, tx, tenant, bizctx.UserID(ctx), superRoleId, row.UserId); err != nil {
				return err
			}
		}
		return revokeIdentityTx(ctx, tx, tenant, row, "revoked", "identity.reason_revoked_by_admin")
	})
}
func (s *Service) Runs(ctx context.Context, q model.IdentityQuery) ([]model.IdentitySyncRun, int, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, 0, err
	}
	items := []model.IdentitySyncRun{}
	total := 0
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		query := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: bizctx.TenantID(ctx), SourceId: q.SourceId})
		var err error
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		page, size := systemorg.IdentityPage(q)
		if err = query.Fields("id,source_id,source_version,mode,status,error_message,created_at,finished_at,summary").OrderDesc("id").Page(page, size).Scan(&items); err != nil {
			return err
		}
		// 错误说明存的是编码（同步写 identity 领域的，备份恢复写 backup 领域的），按查看人的语言渲染。
		for i := range items {
			items[i].ErrorMessage = i18n.T(ctx, items[i].ErrorMessage, nil)
		}
		return nil
	})
	return items, total, err
}

// Items 返回同步批次的逐项明细，按操作人的数据范围过滤（见 identitySyncItemsInScope）。
func (s *Service) Items(ctx context.Context, q model.IdentityQuery) ([]model.IdentitySyncItem, int, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, 0, err
	}
	items := []model.IdentitySyncItem{}
	total := 0
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		sourceId, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: q.RunId}).Fields("source_id").Value()
		if err != nil {
			return err
		}
		if sourceId.Int64() == 0 {
			return nil
		}
		source, err := sourceTx(ctx, tx, sourceId.Int64(), false)
		if err != nil {
			return err
		}
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncItem{TenantId: tenant, RunId: q.RunId})
		query = identitySyncItemsInScope(ctx, tx, query, scope, source)
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		page, size := systemorg.IdentityPage(q)
		var rows []identitySyncItemRow
		if err := query.Fields("id,object_type,external_id,name,action,reason,text_params").Order("object_type,id").Page(page, size).Scan(&rows); err != nil {
			return err
		}
		items = presentIdentitySyncItems(ctx, rows)
		// 人员明细的名称是目录账号的显示名，与账号姓名同一个值，按操作人对账号姓名的字段权限隐藏。
		fields, err := systemaccess.CurrentFieldPermissionsTx(ctx, tx, tenant, bizctx.UserID(ctx))
		if err != nil {
			return err
		}
		if !identityAccountNamesFor(fields).displayName {
			for i := range items {
				if items[i].ObjectType == "user" {
					items[i].Name = ""
				}
			}
		}
		return nil
	})
	return items, total, err
}

// 登录限流阈值：同一 IP 每分钟、同一账号每 5 分钟允许的尝试次数。本地密码登录的 IP 阈值放宽，
// 照顾同一出口 IP 下集中登录的办公网络。匿名登录的账号计数按“账号 + IP”分开，见 AccountAtClientIP。
const (
	identityLoginIPLimit      = 30
	identityLoginAccountLimit = 10
)

func identityLoginRate(ctx context.Context, source int64, username string) error {
	return systemcredential.LoginRate(ctx, bizctx.TenantID(ctx), "identity", systemcredential.AccountAtClientIP(ctx, strconv.FormatInt(source, 10)+":"+username), identityLoginIPLimit, identityLoginAccountLimit)
}

// identityRedirectRate 发起企业登录、接收 SAML 断言时还不知道是谁，只按 IP 限流，同一 IP 在各身份源共用一份额度，
// 换身份源拿不到新的额度。不另设按身份源的计数：按身份源共用一个计数会让任何人用少量请求封住整个租户的企业登录。
func identityRedirectRate(ctx context.Context) error {
	return systemcredential.LoginRate(ctx, bizctx.TenantID(ctx), "identity-redirect", "", identityLoginIPLimit, 0)
}

var tenantRuntimeSvc = tenantruntime.New()

var loginLogSvc = systemauditlog.NewLoginLogService()

var authSvc = systemauth.New()
