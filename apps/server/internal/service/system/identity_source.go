package system

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/requestorigin"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sIdentitySource struct{}

var identitySourceService = &sIdentitySource{}

func IdentitySource() *sIdentitySource { return identitySourceService }

const IdentityConfigPurpose = "identity_source.settings"
const IdentitySnapshotPurpose = "identity_source.snapshot"

func identityError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}
func identityPermission(ctx context.Context, code string) error {
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 {
		return identityError("没有身份源管理权限")
	}
	allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"system:identity-source:" + code})
	if err != nil {
		return err
	}
	if !allowed {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "没有身份源管理权限")
	}
	return nil
}
func identityOptional(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func sourceTx(ctx context.Context, tx gdb.TX, id int64, lock bool) (entity.AdminIdentitySource, error) {
	var s entity.AdminIdentitySource
	q := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: bizctx.TenantID(ctx), Id: id})
	if lock {
		q = q.LockUpdate()
	}
	err := identityOptional(q.Fields("id,tenant_id,name,kind,status,version,settings,auto_create,sync_interval,stale_seconds,max_revoke_percent,root_dept_id,last_sync_at,last_error,next_sync_at").Scan(&s))
	if err == nil && s.Id == 0 {
		err = identityError("身份源不存在")
	}
	return s, err
}
func sourceConfig(ctx context.Context, s entity.AdminIdentitySource) (directory.Config, error) {
	var cfg directory.Config
	if s.Settings == nil {
		return cfg, identityError("身份源配置缺失")
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return cfg, err
	}
	raw, _, err := jobpayload.DecryptJSONObject(key, s.TenantId, s.Id, IdentityConfigPurpose, s.Settings.Map())
	if err != nil {
		return cfg, identityError("身份源配置解密失败")
	}
	bytes, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(bytes, &cfg)
	}
	cfg.Kind = s.Kind
	if err == nil {
		err = cfg.ValidateOrganization()
	}
	return cfg, err
}
func identityJSON(ctx context.Context, tenant string, id int64, purpose string, value any) (*gjson.Json, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err = json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	sealed, err := jobpayload.EncryptJSONObject(key, tenant, id, purpose, data)
	if err != nil {
		return nil, err
	}
	return gjson.New(sealed), nil
}

// inheritIdentitySecrets 未填写的密钥沿用已保存的值；密钥发往的地址变化后必须重新填写，
// 否则不知道密钥的管理员可以把它发往自己的服务器。应用密钥（含 LDAP 绑定密码）和目录密钥都按同一组地址判断。
func inheritIdentitySecrets(kind string, old, next directory.Config) (directory.Config, error) {
	authorityChanged := identitySecretAuthorityChanged(old, next)
	if next.Secret == "" && !(next.Federation != nil && next.Federation.TokenAuthMethod == "none" && kind != "saml") && old.Secret != "" {
		if authorityChanged {
			return next, identityError("修改服务地址后请重新填写应用密钥或绑定密码")
		}
		next.Secret = old.Secret
	}
	if next.DirectorySecret == "" && old.DirectorySecret != "" {
		if authorityChanged {
			return next, identityError("修改服务地址后请重新填写目录密钥")
		}
		next.DirectorySecret = old.DirectorySecret
	}
	return next, nil
}

// identitySecretAuthorityChanged 判断密钥会被发往的地址是否变化：授权服务、令牌地址、LDAP 地址和加密方式。
func identitySecretAuthorityChanged(old, next directory.Config) bool {
	tokenURL := func(config directory.Config) string {
		if config.Federation == nil {
			return ""
		}
		return config.Federation.TokenURL
	}
	return old.IssuerURL != next.IssuerURL || tokenURL(old) != tokenURL(next) ||
		old.LDAPURL != next.LDAPURL || old.TLSMode != next.TLSMode
}

// ensureIdentityMappingRolesGrantableTx 身份源映射的角色会在登录时授予账号，新增的映射按授予角色的规则检查。
// 映射授给该源所有匹配的账号，包括操作人数据范围外的账号，所以有角色要授出时操作人的数据范围必须是全部。
func ensureIdentityMappingRolesGrantableTx(ctx context.Context, tx gdb.TX, tenant string, sourceId int64, mappings []model.IdentityMapping, all bool) error {
	roles, err := identityMappingRolesToGrantTx(ctx, tx, sourceId, mappings, all)
	if err != nil || len(roles) == 0 {
		return err
	}
	scope, err := Role().CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope != DataScopeAll {
		return identityError("角色映射会授予该身份源所有匹配的账号，新增映射或重新授出角色需要全部数据范围")
	}
	return ensureRolesGrantableTx(ctx, tx, tenant, roles)
}

// ensureMappedSourceSaveScopeTx 启用中的身份源配置了角色映射时，连接、准入和组织配置决定哪些账号命中映射，
// 改动任何一项都可能把已有角色授给操作人数据范围外的账号，所以保存这类身份源要求全部数据范围。
// 保存为停用不会授出角色，之后重新启用另有检查。
func ensureMappedSourceSaveScopeTx(ctx context.Context, tx gdb.TX, mappings []model.IdentityMapping, status int) error {
	if len(mappings) == 0 || status != consts.StatusEnabled {
		return nil
	}
	scope, err := Role().CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope != DataScopeAll {
		return identityError("身份源配置了角色映射，会把角色授予所有匹配的账号，保存启用中的身份源需要全部数据范围")
	}
	return nil
}

// ensureIdentityMappingRemovalWithinActorTx 去掉身份源的映射后，成员下次登录或同步时就不再获得这些角色；
// 字段权限按最严格的角色生效，去掉限制性角色的映射等于放宽成员字段，按停用这些角色检查（写入前调用）。
// 同一角色仍由其他映射授予时不算去掉。保存为停用也要检查：重新启用只检查授出的角色，不会再看收回了什么。
func ensureIdentityMappingRemovalWithinActorTx(ctx context.Context, tx gdb.TX, tenant string, sourceId int64, mappings []model.IdentityMapping) error {
	previous, err := sourceMappingsTx(ctx, tx, sourceId)
	if err != nil {
		return err
	}
	kept := make(map[int64]bool, len(mappings))
	for _, mapping := range mappings {
		kept[mapping.RoleId] = true
	}
	removed := make([]int64, 0, len(previous))
	for _, mapping := range previous {
		if !kept[mapping.RoleId] {
			removed = append(removed, mapping.RoleId)
		}
	}
	return ensureRolesRetirementWithinActorTx(ctx, tx, tenant, removed)
}

// identityMappingRolesToGrantTx 返回这次保存会授出的角色：重新启用身份源或打开首次登录建号会让全部映射重新授出角色，
// 与重新启用角色一样整体计入；其余情况只计新增的映射。
func identityMappingRolesToGrantTx(ctx context.Context, tx gdb.TX, sourceId int64, mappings []model.IdentityMapping, all bool) ([]int64, error) {
	if !all {
		return addedIdentityMappingRolesTx(ctx, tx, sourceId, mappings)
	}
	roles := make([]int64, 0, len(mappings))
	for _, mapping := range mappings {
		roles = append(roles, mapping.RoleId)
	}
	return batchids.UniqueInt64s(roles), nil
}

// addedIdentityMappingRolesTx 返回这次保存新增映射的角色。授予单元是「外部组 + 角色」：
// 已有角色映射给新的组，等于把这个角色授予更多人，也算新增。
func addedIdentityMappingRolesTx(ctx context.Context, tx gdb.TX, sourceId int64, mappings []model.IdentityMapping) ([]int64, error) {
	previous, err := sourceMappingsTx(ctx, tx, sourceId)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]bool, len(previous))
	for _, mapping := range previous {
		existing[mapping.ExternalGroup+":"+StrconvIdentity(mapping.RoleId)] = true
	}
	added := []int64{}
	for _, mapping := range mappings {
		if !existing[mapping.ExternalGroup+":"+StrconvIdentity(mapping.RoleId)] {
			added = append(added, mapping.RoleId)
		}
	}
	return batchids.UniqueInt64s(added), nil
}

func sourceMappingsTx(ctx context.Context, tx gdb.TX, id int64) ([]model.IdentityMapping, error) {
	var rows []struct {
		Id            int64
		ExternalGroup string `json:"external_group"`
		RoleId        int64  `json:"role_id"`
	}
	err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Where(do.AdminIdentityMapping{TenantId: bizctx.TenantID(ctx), SourceId: id}).Fields("id,external_group,role_id").OrderAsc("id").Limit(2000).Scan(&rows)
	out := make([]model.IdentityMapping, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.IdentityMapping{ID: r.Id, ExternalGroup: r.ExternalGroup, RoleId: r.RoleId})
	}
	return out, err
}
func (s *sIdentitySource) List(ctx context.Context, q model.IdentityQuery) ([]model.IdentitySourceItem, int, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, 0, err
	}
	items := []model.IdentitySourceItem{}
	total := 0
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		query := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: bizctx.TenantID(ctx)})
		if q.Keyword != "" {
			query = query.WhereLike("name", "%"+q.Keyword+"%")
		}
		var err error
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		var rows []entity.AdminIdentitySource
		page, size := identityPage(q)
		if err = query.Fields("id,name,kind,status,version,auto_create,sync_interval,stale_seconds,max_revoke_percent,root_dept_id,last_sync_at,last_error").OrderDesc("id").Page(page, size).Scan(&rows); err != nil {
			return err
		}
		for _, r := range rows {
			items = append(items, identitySourceItem(r))
		}
		return nil
	})
	return items, total, err
}
func identityPage(q model.IdentityQuery) (int, int) {
	page, size := q.Page, q.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}
func identitySourceItem(r entity.AdminIdentitySource) model.IdentitySourceItem {
	return model.IdentitySourceItem{IdentitySourceInput: model.IdentitySourceInput{Id: r.Id, Version: r.Version, Name: r.Name, Kind: r.Kind, Status: r.Status, AutoCreate: r.AutoCreate, SyncInterval: r.SyncInterval, StaleSeconds: r.StaleSeconds, MaxRevokePercent: r.MaxRevokePercent}, RootDeptId: r.RootDeptId, LastSyncAt: r.LastSyncAt, LastError: r.LastError}
}
func (s *sIdentitySource) Detail(ctx context.Context, id int64) (model.IdentitySourceItem, error) {
	var out model.IdentitySourceItem
	if err := identityPermission(ctx, "list"); err != nil {
		return out, err
	}
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		row, err := sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		cfg, err := sourceConfig(ctx, row)
		if err != nil {
			return err
		}
		out = identitySourceItem(row)
		out.HasSecret = cfg.Secret != ""
		out.HasDirectorySecret = cfg.DirectorySecret != ""
		cfg.Secret = ""
		cfg.DirectorySecret = ""
		out.Config = cfg
		out.Mappings, err = sourceMappingsTx(ctx, tx, id)
		if err != nil {
			return err
		}
		out.BoundUsers, err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: bizctx.TenantID(ctx), SourceId: id}).WhereNotNull("user_id").Count()
		return err
	})
	return out, err
}
func (s *sIdentitySource) Save(ctx context.Context, in model.IdentitySourceInput) (int64, error) {
	// Preparation may generate SP certificate material. Keep failed saves from
	// mutating the caller's nested configuration without its matching private key.
	if in.Config.Federation != nil {
		federation := *in.Config.Federation
		in.Config.Federation = &federation
	}
	if err := identityPermission(ctx, "manage"); err != nil {
		return 0, err
	}
	if err := identityPermission(ctx, "mapping"); err != nil {
		return 0, err
	}
	if strings.TrimSpace(in.Name) == "" || len([]rune(in.Name)) > 64 || len(in.Mappings) > 2000 {
		return 0, identityError("身份源名称或映射数量无效")
	}
	if in.Status != 1 && in.Status != 2 {
		return 0, identityError("身份源状态无效")
	}
	if in.SyncInterval < 300 || in.SyncInterval > 86400 || in.StaleSeconds < 60 || in.StaleSeconds > 3600 || in.MaxRevokePercent < 0 || in.MaxRevokePercent > 100 {
		return 0, identityError("同步间隔、状态有效期或撤销阈值无效")
	}
	tenant := bizctx.TenantID(ctx)
	id := in.Id
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var previous entity.AdminIdentitySource
		var previousOrganization *directory.OrganizationConfig
		if id > 0 {
			var err error
			previous, err = sourceTx(ctx, tx, id, true)
			if err != nil {
				return err
			}
			if previous.Version != in.Version || previous.Kind != in.Kind {
				return identityError("身份源版本已变化，类型不能直接修改")
			}
			old, err := sourceConfig(ctx, previous)
			if err != nil {
				return err
			}
			previousOrganization = old.Organization
			if in.Kind == "saml" && in.Config.Federation != nil && old.Federation != nil {
				if in.Config.AppID == "" {
					in.Config.AppID = old.AppID
				}
				if in.Config.Federation.SAML.Certificate == "" {
					in.Config.Federation.SAML.Certificate = old.Federation.SAML.Certificate
				}
			}
			in.Config, err = inheritIdentitySecrets(in.Kind, old, in.Config)
			if err != nil {
				return err
			}
			// Application or directory authority cannot be silently swapped underneath stable identity bindings.
			authorityChanged := old.AppID != in.Config.AppID || old.CorpID != in.Config.CorpID || old.LDAPURL != in.Config.LDAPURL || old.IDAttr != in.Config.IDAttr || old.IssuerURL != in.Config.IssuerURL || federationAuthorityChanged(old, in.Config)
			if authorityChanged || samlSigningCertChanged(old, in.Config) {
				n, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: id}).Count()
				if err != nil {
					return err
				}
				if n > 0 && authorityChanged {
					return identityError("已有身份绑定，变更目录或企业应用请创建新的身份源")
				}
				// IdP 证书是 SAML 断言的信任根：换成自己的证书就能伪造任意已绑定账号的登录。
				// 证书到期轮换是正常运维，已有绑定时只允许内置管理员更换。
				if n > 0 {
					admin, err := actorIsBuiltinAdminTx(ctx, tx, tenant)
					if err != nil {
						return err
					}
					if !admin {
						return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "已有身份绑定时，只有内置管理员可以更换 IdP 签名证书")
					}
				}
			}
		} else {
			id = utility.GenID()
		}
		in.Config.Kind = in.Kind
		if !sameOrganizationConfig(previousOrganization, in.Config.Organization) {
			if err := requireOrganizationManager(ctx, tx); err != nil {
				return err
			}
		}
		if err := validateOrganizationTx(ctx, tx, id, in.Config); err != nil {
			return err
		}
		if in.Kind == "saml" && in.Config.AppID == "" {
			in.Config.AppID = "urn:vogo:saml:" + tenant + ":" + StrconvIdentity(id)
		}
		if err := directory.PrepareSAML(&in.Config); err != nil {
			return identityError(err.Error())
		}
		if err := in.Config.Validate(); err != nil {
			return identityError(err.Error())
		}
		if in.Kind != "ldap" && !in.Config.DataOnly() {
			callbacks := []string{in.Config.RedirectURL}
			if in.Kind == "saml" {
				callbacks = append(callbacks, in.Config.Federation.SAML.ACSURL)
			}
			for _, target := range callbacks {
				callback, _ := url.Parse(target)
				if !requestorigin.IsTrustedOrigin(callback.Scheme+"://"+callback.Host, bizctx.Host(ctx), callback.Scheme, requestorigin.ConfiguredOrigins(ctx)) {
					return identityError("授权回调必须使用当前管理后台的域名和端口")
				}
				callbackTenant, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{Host: callback.Host})
				if err != nil || callbackTenant.TenantId != tenant {
					return identityError("授权回调入口不属于当前租户")
				}
			}
		}
		if in.AutoCreate && (len(in.Config.AllowedGroups) == 0 || len(in.Mappings) == 0) {
			return identityError("首次登录建号必须配置准入组或部门以及角色映射")
		}
		if in.Config.DataOnly() && (in.AutoCreate || len(in.Mappings) > 0 || len(in.Config.AllowedGroups) > 0) {
			return identityError("人事数据源仅同步组织和员工记录，不创建或授权后台账号")
		}
		roles := []int64{}
		seen := map[string]bool{}
		for _, mapping := range in.Mappings {
			key := mapping.ExternalGroup + ":" + StrconvIdentity(mapping.RoleId)
			if mapping.ExternalGroup == "" || mapping.RoleId <= 0 || seen[key] {
				return identityError("角色映射不能为空或重复")
			}
			seen[key] = true
			roles = append(roles, mapping.RoleId)
		}
		if len(roles) > 0 {
			// 已保存的映射可能指向之后被删除的角色，修改其他设置时不能因此保存失败；只校验这次新增的映射。
			added, err := addedIdentityMappingRolesTx(ctx, tx, id, in.Mappings)
			if err != nil {
				return err
			}
			if err := ensureTenantRoleIdsAssignable(ctx, tenant, added); err != nil {
				return err
			}
			protected, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant}).WhereIn("id", roles).Where("is_builtin", true).Count()
			if err != nil {
				return err
			}
			if protected > 0 {
				return identityError("身份源不能自动授予内置管理员角色")
			}
		}
		if err := ensureMappedSourceSaveScopeTx(ctx, tx, in.Mappings, in.Status); err != nil {
			return err
		}
		regrantsAll := id > 0 && (previous.Status != consts.StatusEnabled && in.Status == consts.StatusEnabled || in.AutoCreate && !previous.AutoCreate)
		if err := ensureIdentityMappingRolesGrantableTx(ctx, tx, tenant, id, in.Mappings, regrantsAll); err != nil {
			return err
		}
		if err := ensureIdentityMappingRemovalWithinActorTx(ctx, tx, tenant, id, in.Mappings); err != nil {
			return err
		}
		encrypted, err := identityJSON(ctx, tenant, id, IdentityConfigPurpose, in.Config)
		if err != nil {
			return err
		}
		values := do.AdminIdentitySource{Name: strings.TrimSpace(in.Name), Kind: in.Kind, Status: in.Status, Version: previous.Version + 1, Settings: encrypted, AutoCreate: in.AutoCreate, SyncInterval: in.SyncInterval, StaleSeconds: in.StaleSeconds, MaxRevokePercent: in.MaxRevokePercent, UpdatedBy: bizctx.UserID(ctx), NextSyncAt: gtime.Now()}
		if in.Config.LoginOnly() {
			values.NextSyncAt = nil
		}
		if in.Id == 0 {
			values.Id = id
			values.TenantId = tenant
			values.CreatedBy = bizctx.UserID(ctx)
			err = dbmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(values).Insert())
		} else {
			err = dbmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: id, Version: in.Version}).Data(values).Update())
		}
		if err != nil {
			return err
		}
		if err := revokeSourceSessionsAndGrantsTx(ctx, tx, tenant, id); err != nil {
			return err
		}
		if _, err = dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Where(do.AdminIdentityMapping{TenantId: tenant, SourceId: id}).Delete(); err != nil {
			return err
		}
		for _, m := range in.Mappings {
			if err = dbmodel.RequireOne(dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: utility.GenID(), TenantId: tenant, SourceId: id, ExternalGroup: m.ExternalGroup, RoleId: m.RoleId}).Insert()); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// revokeSourceSessionsAndGrantsTx 身份源配置或启停变化后，已签发的会话永久失效（之后同步再次校验身份也不恢复），
// 目录授予的角色收回，由下次同步按新配置重新授予。
func revokeSourceSessionsAndGrantsTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	bound, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: id}).WhereNotNull("user_id").Fields("user_id").Order("user_id").Limit(directory.MaxObjects + 1).Array()
	if err != nil {
		return err
	}
	if len(bound) > directory.MaxObjects {
		return directory.ErrIncomplete
	}
	for _, user := range bound {
		if err := BumpAdminSessionVersionTx(ctx, tx, tenant, user.Int64()); err != nil {
			return err
		}
	}
	_, err = dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, SourceId: id}).Delete()
	return err
}

// SetStatus 在列表上启用或停用身份源，按版本拒绝过期修改；与保存配置一样换新版本并收回会话和授权。
func (s *sIdentitySource) SetStatus(ctx context.Context, id, version int64, status int) error {
	if err := identityPermission(ctx, "manage"); err != nil {
		return err
	}
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return identityError("身份源状态无效")
	}
	tenant := bizctx.TenantID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		source, err := sourceTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if source.Version != version {
			return identityError("身份源已被修改，请刷新后重试")
		}
		if source.Status == status {
			return nil
		}
		if status == consts.StatusEnabled {
			mappings, err := sourceMappingsTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := ensureIdentityMappingRolesGrantableTx(ctx, tx, tenant, id, mappings, true); err != nil {
				return err
			}
		}
		if err := dbmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: id, Version: version}).
			Data(do.AdminIdentitySource{Status: status, Version: version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
		return revokeSourceSessionsAndGrantsTx(ctx, tx, tenant, id)
	})
}

func (s *sIdentitySource) Test(ctx context.Context, id int64, username, password string) (string, error) {
	if err := identityPermission(ctx, "test"); err != nil {
		return "", err
	}
	var source entity.AdminIdentitySource
	var cfg directory.Config
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		var err error
		source, err = sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		cfg, err = sourceConfig(ctx, source)
		return err
	})
	if err != nil {
		return "", err
	}
	provider, err := directory.New(cfg)
	if err != nil {
		return "", identityError(err.Error())
	}
	bounded, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if cfg.LoginOnly() {
		if err := directory.TestFederationConnection(bounded, cfg); err != nil {
			return "", identityError(err.Error())
		}
		if cfg.Kind == "oidc" {
			return "协议配置与发现文档验证通过；请通过实际登录验证授权及字段映射", nil
		}
		return "协议配置校验通过；请通过实际登录验证授权及字段映射", nil
	}
	if username != "" || password != "" {
		if err := identityTestAuthenticate(ctx, source, provider, username, password); err != nil {
			return "", err
		}
		return "连接与读取验证通过", nil
	}
	if _, err = provider.Snapshot(bounded); err != nil {
		return "", identityError(err.Error())
	}
	return "连接与读取验证通过", nil
}

// identityTestAuthenticate 带账号密码的测试同样在核对目录密码：与企业密码登录共用限流和失败锁定，
// 凭据错误记一条失败登录日志计入失败锁定，管理员不能借测试接口无限次猜密码。只有询问目录受超时限制。
func identityTestAuthenticate(ctx context.Context, source entity.AdminIdentitySource, provider directory.Provider, username, password string) error {
	username, err := identityPasswordLoginGate(ctx, source.Id, username)
	if err != nil {
		return err
	}
	bounded, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, err = provider.Authenticate(bounded, username, password)
	if err == nil {
		return nil
	}
	if errors.Is(err, directory.ErrCredentials) {
		// 失败记录是失败锁定的计数依据，写入失败时不能当作普通的凭据错误返回。
		if recordErr := LoginLog().Record(ctx, source.TenantId, username, false, identityLoginFailureMessage); recordErr != nil {
			return gerror.Wrap(recordErr, "记录登录失败失败")
		}
	}
	return identityError(err.Error())
}

// ValidateAdminIdentityTx is also called by refresh, AccountGuard and long-running exports.
// A local account remains independent from enterprise directory availability.
func ValidateAdminIdentityTx(ctx context.Context, tx gdb.TX, tenant string, userID, sourceID int64) error {
	if sourceID == 0 {
		return nil
	}
	count, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).As("ei").InnerJoin("admin_identity_source es", "es.id=ei.source_id AND es.tenant_id=ei.tenant_id").
		Where("ei.tenant_id", tenant).Where("ei.user_id", userID).Where("ei.source_id", sourceID).Where("ei.status", "active").Where("es.status", 1).Where("ei.source_version=es.version AND ei.valid_until>NOW()").Count()
	if err != nil {
		return err
	}
	if count != 1 {
		return AuthSessionExpiredError()
	}
	return nil
}

func StrconvIdentity(id int64) string { return strconv.FormatInt(id, 10) }

// Directory credentials are managed at their source; ordinary password endpoints cannot create a fallback.
func ensureLocalCredentialTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	var row entity.AdminUser
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: id}).Fields("id,identity_source_id,local_login_enabled").LockUpdate().Scan(&row); err != nil {
		return err
	}
	if row.Id == 0 || row.IdentitySourceId != 0 || !row.LocalLoginEnabled {
		return identityError("企业账号密码由身份源管理")
	}
	return nil
}

// Directory-owned profile fields cannot be overwritten through ordinary user/profile endpoints.
func ensureDirectoryProfileTx(ctx context.Context, tx gdb.TX, tenant string, userID int64, name, email, phone string, dept *int64) error {
	var row entity.AdminUser
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("id,identity_source_id,real_name,email,phone,dept_id").LockUpdate().Scan(&row); err != nil {
		return err
	}
	if row.IdentitySourceId != 0 && (row.RealName != name || row.Email != email || row.Phone != phone || dept != nil && row.DeptId != *dept) {
		return identityError("姓名、邮箱、手机号和部门由企业身份源维护，请在来源平台修改后同步")
	}
	return nil
}

// Built-in administrators must remain local even when roles are assigned after binding.
func ensureDirectoryRolesTx(ctx context.Context, tx gdb.TX, tenant string, userID int64, roleIDs []int64) error {
	if len(roleIDs) == 0 {
		return nil
	}
	var row entity.AdminUser
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("identity_source_id").LockUpdate().Scan(&row); err != nil {
		return err
	}
	if row.IdentitySourceId == 0 {
		return nil
	}
	count, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant}).WhereIn("id", roleIDs).Where("is_builtin", true).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return identityError("企业账号不能授予内置管理员角色，请使用本地管理员账号")
	}
	return nil
}

func RevokeUserIdentitiesTx(ctx context.Context, tx gdb.TX, tenant string, id int64, purge bool) error {
	if _, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, UserId: id}).Delete(); err != nil {
		return err
	}
	values := do.AdminExternalIdentity{Status: "revoked", Reason: "本地账号已删除", ValidUntil: gtime.Now()}
	if purge {
		values.UserId = gdb.Raw("NULL")
	}
	_, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, UserId: id}).Data(values).Update()
	return err
}
