package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	auditlogservice "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
	systemguard "vogo/internal/service/system/guard"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type Service struct {
	loginLogSvc *auditlogservice.LoginLogService
}

func New() *Service {
	return &Service{
		loginLogSvc: auditlogservice.NewLoginLogService(),
	}
}

const IdentityConfigPurpose = "identity_source.settings"
const IdentitySnapshotPurpose = "identity_source.snapshot"

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.admin_identity_source", Column: "settings", JSON: true})
	envelope.RegisterField(envelope.Field{Table: "shared.admin_identity_sync_run", Column: "snapshot", JSON: true})
}

func identityPermission(ctx context.Context, code string) error {
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 {
		return inputerror.Invalid("identity.manage_forbidden")
	}
	allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"system:identity-source:" + code})
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, "identity.manage_forbidden")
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
		err = inputerror.Invalid("identity.source_not_found")
	}
	return s, err
}
func sourceConfig(ctx context.Context, s entity.AdminIdentitySource) (directory.Config, error) {
	var cfg directory.Config
	if s.Settings == nil {
		return cfg, inputerror.Invalid("identity.config_missing")
	}
	raw, err := envelope.DecryptJSONObject(ctx, s.TenantId, s.Id, IdentityConfigPurpose, s.Settings.Map())
	if err != nil {
		return cfg, inputerror.Invalid("identity.config_decrypt_failed")
	}
	bytes, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(bytes, &cfg)
	}
	cfg.Kind = s.Kind
	if err == nil {
		err = cfg.ValidateOrganization()
	}
	if err == nil {
		cfg.Network, err = identityNetwork(ctx)
	}
	return cfg, err
}

// identityNetwork 读平台系统配置里身份源允许访问的内网地址：LDAP 服务器和内网 HTTP 地址。
func identityNetwork(ctx context.Context) (directory.Network, error) {
	keys := []string{systemconfig.IdentityLDAPAllowedAddrsKey, systemconfig.IdentityHTTPAllowedOriginsKey}
	values, err := configSvc.PlatformValues(ctx, keys)
	if err != nil {
		return directory.Network{}, err
	}
	return directory.Network{
		LDAPAddrs:   systemconfig.ConfigLines(values[systemconfig.IdentityLDAPAllowedAddrsKey]),
		HTTPOrigins: systemconfig.ConfigLines(values[systemconfig.IdentityHTTPAllowedOriginsKey]),
	}, nil
}
func identityJSON(ctx context.Context, tenant string, id int64, purpose string, value any) (*gjson.Json, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err = json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	sealed, err := envelope.EncryptJSONObject(ctx, tenant, id, purpose, data)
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
			return next, inputerror.Invalid("identity.secret_reentry_required")
		}
		next.Secret = old.Secret
	}
	if next.DirectorySecret == "" && old.DirectorySecret != "" {
		if authorityChanged {
			return next, inputerror.Invalid("identity.directory_secret_reentry_required")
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

// EnsureIdentityMappingRolesGrantableTx 身份源映射的角色会在登录时授予账号，新增的映射按授予角色的规则检查。
// 映射授给该源所有匹配的账号，包括操作人数据范围外的账号，所以有角色要授出时操作人的数据范围必须是全部。
func EnsureIdentityMappingRolesGrantableTx(ctx context.Context, tx gdb.TX, tenant string, sourceId int64, mappings []model.IdentityMapping, all bool) error {
	roles, err := identityMappingRolesToGrantTx(ctx, tx, sourceId, mappings, all)
	if err != nil || len(roles) == 0 {
		return err
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope != systemaccess.DataScopeAll {
		return inputerror.Invalid("identity.mapping_requires_full_scope")
	}
	return systemguard.EnsureRolesGrantableTx(ctx, tx, tenant, roles)
}

// ensureMappedSourceSaveScopeTx 启用中的身份源配置了角色映射时，连接、准入和组织配置决定哪些账号命中映射，
// 改动任何一项都可能把已有角色授给操作人数据范围外的账号，所以保存这类身份源要求全部数据范围。
// 保存为停用不会授出角色，之后重新启用另有检查。
func ensureMappedSourceSaveScopeTx(ctx context.Context, tx gdb.TX, mappings []model.IdentityMapping, status int) error {
	if len(mappings) == 0 || status != consts.StatusEnabled {
		return nil
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope != systemaccess.DataScopeAll {
		return inputerror.Invalid("identity.enabled_mapping_requires_full_scope")
	}
	return nil
}

// EnsureIdentityMappingRemovalWithinActorTx 去掉身份源的映射后，成员下次登录或同步时就不再获得这些角色；
// 字段权限按最严格的角色生效，去掉限制性角色的映射等于放宽成员字段，按停用这些角色检查（写入前调用）。
// 同一角色仍由其他映射授予时不算去掉。保存为停用也要检查：重新启用只检查授出的角色，不会再看收回了什么。
func EnsureIdentityMappingRemovalWithinActorTx(ctx context.Context, tx gdb.TX, tenant string, sourceId int64, mappings []model.IdentityMapping) error {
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
	return systemguard.EnsureRolesRetirementWithinActorTx(ctx, tx, tenant, removed)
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
		existing[mapping.ExternalGroup+":"+strconv.FormatInt(mapping.RoleId, 10)] = true
	}
	added := []int64{}
	for _, mapping := range mappings {
		if !existing[mapping.ExternalGroup+":"+strconv.FormatInt(mapping.RoleId, 10)] {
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
func (s *Service) List(ctx context.Context, q model.IdentityQuery) ([]model.IdentitySourceItem, int, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, 0, err
	}
	items := []model.IdentitySourceItem{}
	total := 0
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		query := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: bizctx.TenantID(ctx)})
		if q.Keyword != "" {
			query = query.Where("name ILIKE ?", pgmodel.LikeContains(q.Keyword))
		}
		var err error
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		var rows []entity.AdminIdentitySource
		page, size := systemorg.IdentityPage(q)
		if err = query.Fields("id,name,kind,status,version,auto_create,sync_interval,stale_seconds,max_revoke_percent,root_dept_id,last_sync_at,last_error").OrderDesc("id").Page(page, size).Scan(&rows); err != nil {
			return err
		}
		for _, r := range rows {
			items = append(items, identitySourceItem(ctx, r))
		}
		return nil
	})
	return items, total, err
}

// identitySourceItem 组装身份源列表、详情的一项。最近错误（last_error）存的是编码，按查看人的语言渲染。
func identitySourceItem(ctx context.Context, r entity.AdminIdentitySource) model.IdentitySourceItem {
	return model.IdentitySourceItem{IdentitySourceUpdateInput: model.IdentitySourceUpdateInput{Id: r.Id, IdentitySourceCreateInput: model.IdentitySourceCreateInput{Version: r.Version, Name: r.Name, Kind: r.Kind, Status: r.Status, AutoCreate: r.AutoCreate, SyncInterval: r.SyncInterval, StaleSeconds: r.StaleSeconds, MaxRevokePercent: r.MaxRevokePercent}}, RootDeptId: r.RootDeptId, LastSyncAt: r.LastSyncAt, LastError: i18n.T(ctx, r.LastError, nil)}
}
func (s *Service) Detail(ctx context.Context, id int64) (model.IdentitySourceItem, error) {
	var out model.IdentitySourceItem
	if err := identityPermission(ctx, "list"); err != nil {
		return out, err
	}
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		row, err := sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		cfg, err := sourceConfig(ctx, row)
		if err != nil {
			return err
		}
		out = identitySourceItem(ctx, row)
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
func (s *Service) Create(ctx context.Context, in model.IdentitySourceCreateInput) (int64, error) {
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
		return 0, inputerror.Invalid("identity.name_or_mappings_invalid")
	}
	if in.Status != 1 && in.Status != 2 {
		return 0, inputerror.Invalid("identity.source_status_invalid")
	}
	if in.SyncInterval < 300 || in.SyncInterval > 86400 || in.StaleSeconds < 60 || in.StaleSeconds > 3600 || in.MaxRevokePercent < 0 || in.MaxRevokePercent > 100 {
		return 0, inputerror.Invalid("identity.sync_settings_invalid")
	}
	tenant := bizctx.TenantID(ctx)
	id := int64(0)
	err := protection.GrantChange(ctx, tenant, false, func(ctx context.Context, tx gdb.TX) error {
		// 增删映射会改变成员经映射得到的角色，与移出成员、停用角色一样先取租户级授权锁，再读成员字段做放宽检查。

		if err := systemguard.LockTenantGrantTx(ctx, tx, tenant); err != nil {
			return err
		}

		var previous entity.AdminIdentitySource
		var previousOrganization *directory.OrganizationConfig

		id = snowflake.GenID()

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
			in.Config.AppID = "urn:vogo:saml:" + tenant + ":" + strconv.FormatInt(id, 10)
		}
		// 目录包的配置校验返回按编码创建的报错，原样返回，按请求语言渲染。
		if err := directory.PrepareSAML(&in.Config); err != nil {
			return err
		}
		if err := in.Config.Validate(); err != nil {
			return err
		}
		// 保存、发起登录、SAML 跳转共用同一份回调列表（identitySourceCallbacks），三处的校验口径不会分叉。
		for _, target := range identitySourceCallbacks(in.Config) {
			if err := identityCallbackTrustedTx(ctx, tx, tenant, target); err != nil {
				return err
			}
		}
		if in.AutoCreate && (len(in.Config.AllowedGroups) == 0 || len(in.Mappings) == 0) {
			return inputerror.Invalid("identity.auto_create_requires_scope")
		}
		if in.Config.DataOnly() && (in.AutoCreate || len(in.Mappings) > 0 || len(in.Config.AllowedGroups) > 0) {
			return inputerror.Invalid("identity.hr_source_no_accounts")
		}
		roles := []int64{}
		seen := map[string]bool{}
		for _, mapping := range in.Mappings {
			key := mapping.ExternalGroup + ":" + strconv.FormatInt(mapping.RoleId, 10)
			if mapping.ExternalGroup == "" || mapping.RoleId <= 0 || seen[key] {
				return inputerror.Invalid("identity.role_mappings_invalid")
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
			if err := systemguard.EnsureTenantRoleIdsAssignable(ctx, tenant, added); err != nil {
				return err
			}
			protected, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant}).WhereIn("id", roles).Where("is_builtin", true).Count()
			if err != nil {
				return err
			}
			if protected > 0 {
				return inputerror.Invalid("identity.builtin_admin_role_forbidden")
			}
		}
		if err := ensureMappedSourceSaveScopeTx(ctx, tx, in.Mappings, in.Status); err != nil {
			return err
		}
		regrantsAll := false
		if err := EnsureIdentityMappingRolesGrantableTx(ctx, tx, tenant, id, in.Mappings, regrantsAll); err != nil {
			return err
		}
		if err := EnsureIdentityMappingRemovalWithinActorTx(ctx, tx, tenant, id, in.Mappings); err != nil {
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

		values.Id = id
		values.TenantId = tenant
		values.CreatedBy = bizctx.UserID(ctx)
		err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(values).Insert())

		if err != nil {
			return err
		}
		for _, m := range in.Mappings {
			if err = pgmodel.RequireOne(dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: tenant, SourceId: id, ExternalGroup: m.ExternalGroup, RoleId: m.RoleId}).Insert()); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func (s *Service) Update(ctx context.Context, in model.IdentitySourceUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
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
		return 0, inputerror.Invalid("identity.name_or_mappings_invalid")
	}
	if in.Status != 1 && in.Status != 2 {
		return 0, inputerror.Invalid("identity.source_status_invalid")
	}
	if in.SyncInterval < 300 || in.SyncInterval > 86400 || in.StaleSeconds < 60 || in.StaleSeconds > 3600 || in.MaxRevokePercent < 0 || in.MaxRevokePercent > 100 {
		return 0, inputerror.Invalid("identity.sync_settings_invalid")
	}
	tenant := bizctx.TenantID(ctx)
	id := in.Id
	err := protection.GrantChange(ctx, tenant, true, func(ctx context.Context, tx gdb.TX) error {
		// 增删映射会改变成员经映射得到的角色，与移出成员、停用角色一样先取租户级授权锁，再读成员字段做放宽检查。

		var previous entity.AdminIdentitySource
		var previousOrganization *directory.OrganizationConfig

		var err error
		previous, err = sourceTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if previous.Version != in.Version || previous.Kind != in.Kind {
			return inputerror.Invalid("identity.kind_change_conflict")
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
				return inputerror.Invalid("identity.bound_change_requires_new_source")
			}
			// IdP 证书是 SAML 断言的信任根：换成自己的证书就能伪造任意已绑定账号的登录。
			// 证书到期轮换是正常运维，已有绑定时只允许内置管理员更换。
			if n > 0 {
				admin, err := systemguard.ActorIsBuiltinAdminTx(ctx, tx, tenant)
				if err != nil {
					return err
				}
				if !admin {
					return inputerror.New(consts.CodeNoPermission, "identity.idp_cert_change_forbidden")
				}
			}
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
			in.Config.AppID = "urn:vogo:saml:" + tenant + ":" + strconv.FormatInt(id, 10)
		}
		// 目录包的配置校验返回按编码创建的报错，原样返回，按请求语言渲染。
		if err := directory.PrepareSAML(&in.Config); err != nil {
			return err
		}
		if err := in.Config.Validate(); err != nil {
			return err
		}
		// 保存、发起登录、SAML 跳转共用同一份回调列表（identitySourceCallbacks），三处的校验口径不会分叉。
		for _, target := range identitySourceCallbacks(in.Config) {
			if err := identityCallbackTrustedTx(ctx, tx, tenant, target); err != nil {
				return err
			}
		}
		if in.AutoCreate && (len(in.Config.AllowedGroups) == 0 || len(in.Mappings) == 0) {
			return inputerror.Invalid("identity.auto_create_requires_scope")
		}
		if in.Config.DataOnly() && (in.AutoCreate || len(in.Mappings) > 0 || len(in.Config.AllowedGroups) > 0) {
			return inputerror.Invalid("identity.hr_source_no_accounts")
		}
		roles := []int64{}
		seen := map[string]bool{}
		for _, mapping := range in.Mappings {
			key := mapping.ExternalGroup + ":" + strconv.FormatInt(mapping.RoleId, 10)
			if mapping.ExternalGroup == "" || mapping.RoleId <= 0 || seen[key] {
				return inputerror.Invalid("identity.role_mappings_invalid")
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
			if err := systemguard.EnsureTenantRoleIdsAssignable(ctx, tenant, added); err != nil {
				return err
			}
			protected, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant}).WhereIn("id", roles).Where("is_builtin", true).Count()
			if err != nil {
				return err
			}
			if protected > 0 {
				return inputerror.Invalid("identity.builtin_admin_role_forbidden")
			}
		}
		if err := ensureMappedSourceSaveScopeTx(ctx, tx, in.Mappings, in.Status); err != nil {
			return err
		}
		regrantsAll := (previous.Status != consts.StatusEnabled && in.Status == consts.StatusEnabled || in.AutoCreate && !previous.AutoCreate)
		if err := EnsureIdentityMappingRolesGrantableTx(ctx, tx, tenant, id, in.Mappings, regrantsAll); err != nil {
			return err
		}
		if err := EnsureIdentityMappingRemovalWithinActorTx(ctx, tx, tenant, id, in.Mappings); err != nil {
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

		err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: id, Version: in.Version}).Data(values).Update())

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
			if err = pgmodel.RequireOne(dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: tenant, SourceId: id, ExternalGroup: m.ExternalGroup, RoleId: m.RoleId}).Insert()); err != nil {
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
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenant, user.Int64()); err != nil {
			return err
		}
	}
	_, err = dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, SourceId: id}).Delete()
	return err
}

// SetStatus 在列表上启用或停用身份源，按版本拒绝过期修改；与保存配置一样换新版本并收回会话和授权。
func (s *Service) SetStatus(ctx context.Context, id, version int64, status int) error {
	if err := identityPermission(ctx, "manage"); err != nil {
		return err
	}
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.Invalid("identity.source_status_invalid")
	}
	tenant := bizctx.TenantID(ctx)
	return protection.GrantChange(ctx, tenant, status == consts.StatusDisabled, func(ctx context.Context, tx gdb.TX) error {
		source, err := sourceTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if source.Version != version {
			return inputerror.Invalid("identity.source_changed")
		}
		if source.Status == status {
			return nil
		}
		if status == consts.StatusEnabled {
			// 启用会按映射重新授出角色：和新建、保存配置一样先拿租户的授权锁，免得同时有人收回操作人授出这些角色所需的权限，
			// 这边读到的还是旧权限，身份源以操作人已经没有的权限启用。
			if err := systemguard.LockTenantGrantTx(ctx, tx, tenant); err != nil {
				return err
			}
			mappings, err := sourceMappingsTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := EnsureIdentityMappingRolesGrantableTx(ctx, tx, tenant, id, mappings, true); err != nil {
				return err
			}
		}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: id, Version: version}).
			Data(do.AdminIdentitySource{Status: status, Version: version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
		return revokeSourceSessionsAndGrantsTx(ctx, tx, tenant, id)
	})
}

func (s *Service) Test(ctx context.Context, id int64, username, password string) (string, error) {
	if err := identityPermission(ctx, "test"); err != nil {
		return "", err
	}
	var source entity.AdminIdentitySource
	var cfg directory.Config
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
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
	// 目录包的报错（配置无效、连不上、读取不完整等）都是按编码创建的，原样返回给管理员，按请求语言渲染。
	provider, err := directory.New(cfg)
	if err != nil {
		return "", err
	}
	bounded, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if cfg.LoginOnly() {
		if err := directory.TestFederationConnection(bounded, cfg); err != nil {
			return "", err
		}
		if cfg.Kind == "oidc" {
			return i18n.T(ctx, "identity.test_oidc_passed", nil), nil
		}
		return i18n.T(ctx, "identity.test_federation_passed", nil), nil
	}
	if username != "" || password != "" {
		if err := identityTestAuthenticate(ctx, source, provider, username, password); err != nil {
			return "", err
		}
		return i18n.T(ctx, "identity.test_directory_passed", nil), nil
	}
	if _, err = provider.Snapshot(bounded); err != nil {
		return "", err
	}
	return i18n.T(ctx, "identity.test_directory_passed", nil), nil
}

// identityTestAuthenticate 带账号密码的测试同样在核对目录密码：与企业密码登录共用限流、失败锁定和失败记录
// （见 identityPasswordAuthenticate），管理员不能借测试接口无限次猜密码。凭据错误和目录不可用把目录给的说明返回给管理员：
// 目录包的报错都是按编码创建的，目录不可用时取出被包住的原始报错返回。
func identityTestAuthenticate(ctx context.Context, source entity.AdminIdentitySource, provider directory.Provider, username, password string) error {
	_, _, err := identityPasswordAuthenticate(ctx, source, provider, username, password)
	var unavailable *identityDirectoryUnavailableError
	if errors.As(err, &unavailable) {
		return unavailable.cause
	}
	return err
}

var configSvc = systemconfig.New()
