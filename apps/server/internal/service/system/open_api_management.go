package system

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/tenancy"
	"vogo/utility"
)

type sOpenAPIManagement struct{}

var openAPIManagement = &sOpenAPIManagement{}

func OpenAPIManagement() *sOpenAPIManagement { return openAPIManagement }

func requireManagedAPIPermission(ctx context.Context, code string) error {
	allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
	if err != nil {
		return err
	}
	if !allowed {
		return managedAPIDenied()
	}
	return nil
}
func ownAPITx(ctx context.Context, fn func(context.Context, gdb.TX) error) error {
	if bizctx.TenantID(ctx) == "" {
		return managedAPIDenied()
	}
	return tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), fn)
}
func apiAffected(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return managedAPIInvalid("记录不存在或已被修改")
	}
	return nil
}
func apiJSONStrings(value *gjson.Json) []string {
	out := []string{}
	if value != nil {
		_ = value.Scan(&out)
	}
	return out
}
func apiScope(app, env, job int64, scopes *gjson.Json) model.OpenAPIScope {
	return model.OpenAPIScope{ConfigAppId: app, ConfigEnvironmentId: env, JobId: job, NamespaceScopes: apiJSONStrings(scopes)}
}
func sameAPIScope(a, b model.OpenAPIScope) bool {
	return a.ConfigAppId == b.ConfigAppId && a.ConfigEnvironmentId == b.ConfigEnvironmentId && a.JobId == b.JobId && slices.Equal(a.NamespaceScopes, b.NamespaceScopes)
}
func apiTime(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Format("c")
}

func (s *sOpenAPIManagement) Groups(ctx context.Context) ([]model.OpenAPIGroupItem, error) {
	items := []model.OpenAPIGroupItem{}
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		return dao.OpenApiGroup.Ctx(ctx).TX(tx).As("g").
			LeftJoin("open_api_registration r", "r.tenant_id=g.tenant_id AND r.group_id=g.id").
			Fields("g.id,g.code,g.name,g.name_en,g.status,g.sort,g.remark,COUNT(r.id) AS api_count").
			Where("g.tenant_id", bizctx.TenantID(ctx)).Group("g.id").Order("g.sort,g.id").Limit(500).Scan(&items)
	})
	return items, err
}
func (s *sOpenAPIManagement) SaveGroup(ctx context.Context, in model.OpenAPIGroupInput) (int64, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:group:manage"); err != nil {
		return 0, err
	}
	if !regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`).MatchString(in.Code) || strings.TrimSpace(in.Name) == "" || (in.Status != 1 && in.Status != 2) {
		return 0, managedAPIInvalid("分组编码、名称或状态无效")
	}
	id := in.Id
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		data := do.OpenApiGroup{Code: in.Code, Name: strings.TrimSpace(in.Name), NameEn: strings.TrimSpace(in.NameEn), Status: in.Status, Sort: in.Sort, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}
		duplicate, err := dao.OpenApiGroup.Ctx(ctx).TX(tx).Where(do.OpenApiGroup{TenantId: bizctx.TenantID(ctx), Code: in.Code}).WhereNot("id", id).Count()
		if err != nil {
			return err
		}
		if duplicate > 0 {
			return managedAPIInvalid("分组编码已存在")
		}
		if id > 0 {
			previous, err := lockAPIGroup(ctx, tx, id)
			if err != nil {
				return err
			}
			// 重新启用分组会让组内已启用的公开接口恢复对外，按单独发布公开接口的规则逐个检查。
			if previous.Status != 1 && in.Status == 1 {
				var publicAPIs []entity.OpenApiRegistration
				if err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: bizctx.TenantID(ctx), GroupId: id, AuthMode: "public", Status: 1}).Fields("code,job_id").Scan(&publicAPIs); err != nil && !dbmodel.IsNoRows(err) {
					return err
				}
				if len(publicAPIs) > 0 {
					if err := requireManagedAPIPermission(ctx, "open-api:api:publish"); err != nil {
						return err
					}
				}
				for _, api := range publicAPIs {
					if err := ensurePublicOpenAPIGrantable(ctx, api.Code); err != nil {
						return err
					}
					if err := authorizeOpenAPIJobScopeTx(ctx, tx, bizctx.TenantID(ctx), model.OpenAPIScope{JobId: api.JobId}, true); err != nil {
						return err
					}
				}
			}
			return apiAffected(dao.OpenApiGroup.Ctx(ctx).TX(tx).Where(do.OpenApiGroup{TenantId: bizctx.TenantID(ctx), Id: id}).Data(data).Update())
		}
		n, err := dao.OpenApiGroup.Ctx(ctx).TX(tx).Where(do.OpenApiGroup{TenantId: bizctx.TenantID(ctx)}).Count()
		if err != nil {
			return err
		}
		if n >= 500 {
			return managedAPIInvalid("分组数量已达上限")
		}
		id = utility.GenID()
		data.Id = id
		data.TenantId = bizctx.TenantID(ctx)
		data.CreatedBy = bizctx.UserID(ctx)
		_, err = dao.OpenApiGroup.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return id, err
}
func lockAPIGroup(ctx context.Context, tx gdb.TX, id int64) (entity.OpenApiGroup, error) {
	var group entity.OpenApiGroup
	err := dao.OpenApiGroup.Ctx(ctx).TX(tx).Fields("id,code,name,name_en,status").Where(do.OpenApiGroup{TenantId: bizctx.TenantID(ctx), Id: id}).LockUpdate().Scan(&group)
	if err != nil && !dbmodel.IsNoRows(err) {
		return group, err
	}
	if group.Id == 0 {
		return group, managedAPIInvalid("API 分组不存在或不属于当前租户")
	}
	return group, nil
}
func (s *sOpenAPIManagement) DeleteGroup(ctx context.Context, id int64) error {
	if err := requireManagedAPIPermission(ctx, "open-api:group:manage"); err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := lockAPIGroup(ctx, tx, id); err != nil {
			return err
		}
		n, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: bizctx.TenantID(ctx), GroupId: id}).Count()
		if err != nil {
			return err
		}
		if n > 0 {
			return managedAPIInvalid("分组仍包含接口，请先移动或注销接口")
		}
		return apiAffected(dao.OpenApiGroup.Ctx(ctx).TX(tx).Where(do.OpenApiGroup{TenantId: bizctx.TenantID(ctx), Id: id}).Delete())
	})
}

const apiRegistrationFields = "id,tenant_id,code,group_id,name,name_en,status,auth_mode,public_key,config_app_id,config_environment_id,namespace_scopes,job_id,remark"

func registeredAPIsTx(ctx context.Context, tx gdb.TX, tenant string) ([]model.OpenAPIRegistrationItem, error) {
	rows := []entity.OpenApiRegistration{}
	if err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Fields(apiRegistrationFields).Where(do.OpenApiRegistration{TenantId: tenant}).Limit(2000).Scan(&rows); err != nil {
		return nil, err
	}
	groups := []entity.OpenApiGroup{}
	if err := dao.OpenApiGroup.Ctx(ctx).TX(tx).Fields("id,code,name,name_en,status").Where(do.OpenApiGroup{TenantId: tenant}).Limit(500).Scan(&groups); err != nil {
		return nil, err
	}
	byCode := map[string]entity.OpenApiRegistration{}
	byGroup := map[int64]entity.OpenApiGroup{}
	for _, row := range rows {
		byCode[row.Code] = row
	}
	for _, group := range groups {
		byGroup[group.Id] = group
	}
	out := make([]model.OpenAPIRegistrationItem, 0, len(openAPICatalog))
	for _, spec := range openAPICatalog {
		row := byCode[spec.Code]
		group := byGroup[row.GroupId]
		item := model.OpenAPIRegistrationItem{OpenAPIPermission: spec, Id: row.Id, GroupId: row.GroupId, GroupName: group.Name, GroupStatus: group.Status, Status: row.Status, AuthMode: row.AuthMode, PublicKey: row.PublicKey, Remark: row.Remark, OpenAPIScope: apiScope(row.ConfigAppId, row.ConfigEnvironmentId, row.JobId, row.NamespaceScopes)}
		item.Service = ""
		item.ServiceName = ""
		item.ServiceNameEn = ""
		item.Registered = row.Id > 0
		item.Enabled = row.Status == 1 && group.Status == 1
		item.Credential = "api"
		if row.Id > 0 {
			item.Name = row.Name
			item.NameEn = row.NameEn
			item.Service = group.Code
			item.ServiceName = group.Name
			item.ServiceNameEn = group.NameEn
		}
		out = append(out, item)
	}
	return out, nil
}
func (s *sOpenAPIManagement) APIs(ctx context.Context) ([]model.OpenAPIRegistrationItem, error) {
	var out []model.OpenAPIRegistrationItem
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		var err error
		out, err = registeredAPIsTx(ctx, tx, bizctx.TenantID(ctx))
		return err
	})
	return out, err
}

func (s *sOpenAPIManagement) SaveAPI(ctx context.Context, in model.OpenAPIRegistrationInput) (int64, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:api:manage"); err != nil {
		return 0, err
	}
	if err := validateOpenAPIPermissions([]string{in.Code}); err != nil {
		return 0, err
	}
	if in.AuthMode != "token" && in.AuthMode != "public" {
		return 0, managedAPIInvalid("授权方式无效")
	}
	if in.Status != 1 && in.Status != 2 || strings.TrimSpace(in.Name) == "" {
		return 0, managedAPIInvalid("接口名称或状态无效")
	}
	if in.AuthMode == "public" {
		if err := requireManagedAPIPermission(ctx, "open-api:api:publish"); err != nil {
			return 0, err
		}
		// 启用的公开接口任何人都能调用，等同于交出这项业务能力；停用不受限。
		if in.Status == 1 {
			if err := ensurePublicOpenAPIGrantable(ctx, in.Code); err != nil {
				return 0, err
			}
		}
	}
	id := in.Id
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		if _, err := lockAPIGroup(ctx, tx, in.GroupId); err != nil {
			return err
		}
		var existing entity.OpenApiRegistration
		if id > 0 {
			if err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Fields(apiRegistrationFields).Where(do.OpenApiRegistration{TenantId: tenant, Id: id}).LockUpdate().Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if existing.Id == 0 || existing.Code != in.Code {
				return managedAPIInvalid("注册记录不存在或接口代码已变更")
			}
			// Editing an existing public publication also requires the publication permission.
			if existing.AuthMode == "public" {
				if err := requireManagedAPIPermission(ctx, "open-api:api:publish"); err != nil {
					return err
				}
			}
		}
		scope := model.OpenAPIScope{NamespaceScopes: []string{}}
		if in.AuthMode == "public" {
			scope = in.OpenAPIScope
			// Existing publications can still be suspended after their scope is revoked.
			if !(id > 0 && in.Status == 2 && sameAPIScope(scope, apiScope(existing.ConfigAppId, existing.ConfigEnvironmentId, existing.JobId, existing.NamespaceScopes))) {
				if err := validateAPIScopeTx(ctx, tx, tenant, scope, in.Code, true, true); err != nil {
					return err
				}
				// 启用的公开接口任何人都能调用：发布人必须能触发该任务，且脚本或命令任务不能公开；停用不受限。
				if in.Status == 1 {
					if err := authorizeOpenAPIJobScopeTx(ctx, tx, tenant, scope, true); err != nil {
						return err
					}
				}
			}
		}
		data := do.OpenApiRegistration{GroupId: in.GroupId, Name: strings.TrimSpace(in.Name), NameEn: strings.TrimSpace(in.NameEn), Status: in.Status, AuthMode: in.AuthMode, ConfigAppId: scope.ConfigAppId, ConfigEnvironmentId: scope.ConfigEnvironmentId, NamespaceScopes: gjson.New(scope.NamespaceScopes), JobId: scope.JobId, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if id > 0 {
			return apiAffected(dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: tenant, Id: id}).Data(data).Update())
		}
		key, err := NewManagedAPIPublicKey(ctx)
		if err != nil {
			return err
		}
		id = utility.GenID()
		data.Id = id
		data.TenantId = tenant
		data.Code = in.Code
		data.PublicKey = key
		data.CreatedBy = bizctx.UserID(ctx)
		if _, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
			return err
		}
		_, err = ManagedAPILocatorTX(ctx, tx).Data(do.OpenApiAccessLocator{KeyId: key, Kind: "public", TenantId: tenant, RecordId: id}).Insert()
		return err
	})
	return id, err
}
func (s *sOpenAPIManagement) DeleteAPI(ctx context.Context, id int64) error {
	if err := requireManagedAPIPermission(ctx, "open-api:api:manage"); err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		if err := apiAffected(dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: tenant, Id: id}).Delete()); err != nil {
			return err
		}
		_, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, RecordId: id, Kind: "public"}).Delete()
		return err
	})
}

const apiTokenFields = "id,tenant_id,name,token_key,role_id,status,expires_at,last_used_at,config_app_id,config_environment_id,namespace_scopes,job_id,remark,created_at"

func (s *sOpenAPIManagement) Tokens(ctx context.Context, page, size int, keyword string) ([]model.OpenAPITokenItem, int, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	out := []model.OpenAPITokenItem{}
	total := 0
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		query := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: bizctx.TenantID(ctx)})
		if k := strings.TrimSpace(keyword); k != "" {
			query = query.WhereLike("name", "%"+k+"%")
		}
		var err error
		total, err = query.Clone().Count()
		if err != nil {
			return err
		}
		rows := []entity.OpenApiToken{}
		if err = query.Fields(apiTokenFields).Order("created_at DESC,id DESC").Page(page, size).Scan(&rows); err != nil {
			return err
		}
		roleIds := []int64{}
		for _, r := range rows {
			roleIds = append(roleIds, r.RoleId)
		}
		names := map[int64]string{}
		if len(roleIds) > 0 {
			var roles []entity.AdminRole
			if err = dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,name").Where(do.AdminRole{TenantId: bizctx.TenantID(ctx)}).WhereIn("id", roleIds).Limit(100).Scan(&roles); err != nil {
				return err
			}
			for _, r := range roles {
				names[r.Id] = r.Name
			}
		}
		for _, r := range rows {
			out = append(out, model.OpenAPITokenItem{Id: r.Id, Name: r.Name, TokenKey: r.TokenKey, RoleId: r.RoleId, RoleName: names[r.RoleId], Status: r.Status, ExpiresAt: apiTime(r.ExpiresAt), LastUsedAt: apiTime(r.LastUsedAt), CreatedAt: apiTime(r.CreatedAt), Remark: r.Remark, OpenAPIScope: apiScope(r.ConfigAppId, r.ConfigEnvironmentId, r.JobId, r.NamespaceScopes)})
		}
		return nil
	})
	return out, total, err
}
func apiTokenExpiry(value string) (*gtime.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, managedAPIInvalid("有效期必须包含日期、时间和时区")
	}
	return gtime.NewFromTime(t), nil
}

// sameTokenExpiry 前端按秒提交时间，比较时忽略秒以下的差别。
func sameTokenExpiry(stored, submitted *gtime.Time) bool {
	return stored != nil && submitted != nil && stored.Time.Truncate(time.Second).Equal(submitted.Time.Truncate(time.Second))
}

func (s *sOpenAPIManagement) SaveToken(ctx context.Context, in model.OpenAPITokenInput) (int64, string, error) {
	if in.NamespaceScopes == nil {
		in.NamespaceScopes = []string{}
	}
	if err := requireManagedAPIPermission(ctx, "open-api:token:manage"); err != nil {
		return 0, "", err
	}
	if strings.TrimSpace(in.Name) == "" || in.RoleId <= 0 || (in.Status != 1 && in.Status != 2) {
		return 0, "", managedAPIInvalid("Token 名称、角色或状态无效")
	}
	expiry, err := apiTokenExpiry(in.ExpiresAt)
	if err != nil {
		return 0, "", err
	}
	id := in.Id
	plain := ""
	err = ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		var existing entity.OpenApiToken
		if id > 0 {
			if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(apiTokenFields).Where(do.OpenApiToken{TenantId: tenant, Id: id}).LockUpdate().Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if existing.Id == 0 {
				return managedAPIInvalid("Token 不存在或不属于当前租户")
			}
		}
		if expiry != nil && !expiry.After(gtime.Now()) && (id == 0 || !sameTokenExpiry(existing.ExpiresAt, expiry)) {
			return managedAPIInvalid("过期时间必须晚于当前时间")
		}
		unchangedRevocation := id > 0 && in.Status == 2 && in.RoleId == existing.RoleId && sameAPIScope(in.OpenAPIScope, apiScope(existing.ConfigAppId, existing.ConfigEnvironmentId, existing.JobId, existing.NamespaceScopes))
		var role openAPIRoleState
		if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").Where(do.AdminRole{TenantId: tenant, Id: in.RoleId}).LockUpdate().Scan(&role); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if !unchangedRevocation && (role.Id == 0 || RoleEffectiveStatusAt(time.Now(), role.Status, role.ValidFrom, role.ValidUntil) != AccountEffectiveStatusActive) {
			return managedAPIInvalid("请选择本租户的有效角色")
		}
		// 需要按操作人的业务权限检查的情形：保存后仍启用（等同于交出 Token 的能力）；新建（明文会交给操作人，
		// 别人启用后就能用）；改了角色或范围（启用的人看到的是改过的授权）。只停用或改名称、备注不检查，权限不够的人也能撤销。
		grantChanged := id == 0 || in.RoleId != existing.RoleId ||
			!sameAPIScope(in.OpenAPIScope, apiScope(existing.ConfigAppId, existing.ConfigEnvironmentId, existing.JobId, existing.NamespaceScopes))
		checkGrant := in.Status == 1 || grantChanged
		if !unchangedRevocation {
			if err := validateAPIScopeTx(ctx, tx, tenant, in.OpenAPIScope, "", false, true); err != nil {
				return err
			}
			// 绑定任务的 Token 等同于交出触发该任务的能力，按后台触发同一套规则检查。
			if checkGrant {
				if err := authorizeOpenAPIJobScopeTx(ctx, tx, tenant, in.OpenAPIScope, false); err != nil {
					return err
				}
			}
		}
		if checkGrant {
			if err := ensureOpenAPITokenGrantable(ctx, role, in.OpenAPIScope); err != nil {
				return err
			}
		}
		data := do.OpenApiToken{Name: strings.TrimSpace(in.Name), RoleId: in.RoleId, Status: in.Status, ExpiresAt: expiry, ConfigAppId: in.ConfigAppId, ConfigEnvironmentId: in.ConfigEnvironmentId, NamespaceScopes: gjson.New(in.NamespaceScopes), JobId: in.JobId, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if id > 0 {
			if err := apiAffected(dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant, Id: id}).Data(data).Update()); err != nil {
				return err
			}
			if expiry == nil {
				_, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant, Id: id}).Data(struct {
					ExpiresAt any `orm:"expires_at"`
				}{gdb.Raw("NULL")}).Update()
				return err
			}
			return nil
		}
		token, key, hash, err := NewManagedAPIToken(ctx)
		if err != nil {
			return err
		}
		id = utility.GenID()
		data.Id = id
		data.TenantId = tenant
		data.TokenKey = key
		data.SecretHash = hash
		data.CreatedBy = bizctx.UserID(ctx)
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
			return err
		}
		if _, err := ManagedAPILocatorTX(ctx, tx).Data(do.OpenApiAccessLocator{KeyId: key, Kind: "token", TenantId: tenant, RecordId: id}).Insert(); err != nil {
			return err
		}
		plain = token
		return nil
	})
	if err != nil {
		return 0, "", err
	}
	return id, plain, nil
}
func (s *sOpenAPIManagement) RotateToken(ctx context.Context, id int64) (string, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:token:manage"); err != nil {
		return "", err
	}
	token, key, hash, err := NewManagedAPIToken(ctx)
	if err != nil {
		return "", err
	}
	err = ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		// 轮换会把新明文交给操作人；Token 停用时也要检查，否则别人启用后这份明文就能用。
		var existing entity.OpenApiToken
		if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(apiTokenFields).Where(do.OpenApiToken{TenantId: tenant, Id: id}).LockUpdate().Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if existing.Id == 0 {
			return managedAPIInvalid("Token 不存在或不属于当前租户")
		}
		var role openAPIRoleState
		if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").Where(do.AdminRole{TenantId: tenant, Id: existing.RoleId}).Scan(&role); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		existingScope := apiScope(existing.ConfigAppId, existing.ConfigEnvironmentId, existing.JobId, existing.NamespaceScopes)
		if err := ensureOpenAPITokenGrantable(ctx, role, existingScope); err != nil {
			return err
		}
		if err := authorizeOpenAPIJobScopeTx(ctx, tx, tenant, existingScope, false); err != nil {
			return err
		}
		if err := apiAffected(dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant, Id: id}).Data(do.OpenApiToken{TokenKey: key, SecretHash: hash, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
		// A locator identifies a specific token generation. Replace it atomically
		// with the token rotation; the previous locator cannot survive a commit.
		if err := apiAffected(ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, RecordId: id, Kind: "token"}).Delete()); err != nil {
			return err
		}
		_, err := ManagedAPILocatorTX(ctx, tx).Data(do.OpenApiAccessLocator{KeyId: key, TenantId: tenant, RecordId: id, Kind: "token"}).Insert()
		return err
	})
	if err != nil {
		return "", err
	}
	return token, nil
}
func (s *sOpenAPIManagement) DeleteToken(ctx context.Context, id int64) error {
	if err := requireManagedAPIPermission(ctx, "open-api:token:manage"); err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		if err := apiAffected(dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant, Id: id}).Delete()); err != nil {
			return err
		}
		_, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, RecordId: id, Kind: "token"}).Delete()
		return err
	})
}

// Options are bounded and tenant-scoped; a caller cannot supply a table name.
func (s *sOpenAPIManagement) Options(ctx context.Context, kind, keyword string, parent int64) ([]model.OpenAPIOption, error) {
	out := []model.OpenAPIOption{}
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		var q *gdb.Model
		switch kind {
		case "role":
			q = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant, Status: 1})
		case "app":
			q = dao.ConfigApp.Ctx(ctx).TX(tx).Where(do.ConfigApp{TenantId: tenant, Status: 1})
		case "environment":
			q = dao.ConfigEnvironment.Ctx(ctx).TX(tx).Where(do.ConfigEnvironment{TenantId: tenant, AppId: parent, Status: 1})
		case "job":
			// 只列出操作人能触发的任务，过滤规则由任务中心提供。
			if openAPIJobAuthorizer == nil {
				return managedAPIInvalid("任务中心未就绪，不能选择任务")
			}
			var err error
			out, err = openAPIJobAuthorizer.JobTriggerOptionsTx(ctx, tx, tenant, keyword, 100)
			return err
		case "namespace":
			q = dao.ConfigNamespace.Ctx(ctx).TX(tx).As("n").InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").Where("n.tenant_id", tenant).Where("c.environment_id", parent).Where("n.status", 1)
			if keyword != "" {
				q = q.WhereLike("n.name", "%"+keyword+"%")
			}
			return q.Fields("n.name AS id,n.name").Group("n.name").Order("n.name").Limit(100).Scan(&out)
		default:
			return managedAPIInvalid("选项类型无效")
		}
		if keyword != "" {
			q = q.WhereLike("name", "%"+keyword+"%")
		}
		return q.Fields("id,name").Order("id").Limit(100).Scan(&out)
	})
	return out, err
}

func validateAPIScopeTx(ctx context.Context, tx gdb.TX, tenant string, scope model.OpenAPIScope, code string, public, lock bool) error {
	needConfig := strings.HasPrefix(code, "openapi:config:")
	needJob := code == OpenAPIJobTrigger
	if needConfig && scope.ConfigAppId <= 0 || needJob && scope.JobId <= 0 {
		return managedAPIInvalid("请指定接口允许访问的业务范围")
	}
	if scope.ConfigAppId > 0 || scope.ConfigEnvironmentId > 0 {
		if scope.ConfigAppId <= 0 || scope.ConfigEnvironmentId <= 0 || len(scope.NamespaceScopes) == 0 || len(scope.NamespaceScopes) > 100 {
			return managedAPIInvalid("请完整选择配置应用、环境和命名空间")
		}
		var app, env struct{ Id int64 }
		aq := dao.ConfigApp.Ctx(ctx).TX(tx).Fields("id").Where(do.ConfigApp{TenantId: tenant, Id: scope.ConfigAppId, Status: 1})
		eq := dao.ConfigEnvironment.Ctx(ctx).TX(tx).Fields("id").Where(do.ConfigEnvironment{TenantId: tenant, Id: scope.ConfigEnvironmentId, AppId: scope.ConfigAppId, Status: 1})
		if lock {
			aq = aq.LockUpdate()
			eq = eq.LockUpdate()
		}
		if err := aq.Scan(&app); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if err := eq.Scan(&env); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if app.Id == 0 || env.Id == 0 {
			return managedAPIInvalid("配置应用或环境不存在、已停用或不属于当前租户")
		}
		for _, name := range scope.NamespaceScopes {
			if name == "" || len(name) > 128 || strings.TrimSpace(name) != name || public && name == "*" {
				return managedAPIInvalid("命名空间范围无效；公开接口必须明确指定命名空间")
			}
		}
		// Existing namespace/link resolution enforces its state and ownership at call time.
	} else if len(scope.NamespaceScopes) > 0 {
		return managedAPIInvalid("命名空间必须绑定应用和环境")
	}
	if scope.JobId > 0 {
		var job struct{ Id int64 }
		q := dao.JobDefinition.Ctx(ctx).TX(tx).Fields("id").Where(do.JobDefinition{TenantId: tenant, Id: scope.JobId, Status: "enabled", ApiTriggerEnabled: true})
		if lock {
			q = q.LockUpdate()
		}
		if err := q.Scan(&job); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if job.Id == 0 {
			return managedAPIInvalid("任务不存在、已停用或不属于当前租户")
		}
	}
	return nil
}

// Registered role directory includes disabled records for revocation and review.
func managedRoleAPIsTx(ctx context.Context, tx gdb.TX, tenant string) ([]model.OpenAPIPermission, error) {
	rows, err := registeredAPIsTx(ctx, tx, tenant)
	if err != nil {
		return nil, err
	}
	out := []model.OpenAPIPermission{}
	for _, row := range rows {
		if row.Id > 0 {
			out = append(out, row.OpenAPIPermission)
		}
	}
	return out, nil
}
func validateNewManagedAPIGrants(ctx context.Context, tx gdb.TX, before *model.RolePermissionSnapshot, values []string) error {
	old := []string{}
	if before != nil {
		old = before.Role.APIPermissions
	}
	rows, err := managedRoleAPIsTx(ctx, tx, bizctx.TenantID(ctx))
	if err != nil {
		return err
	}
	added := []string{}
	for _, code := range values {
		if slices.Contains(old, code) {
			continue
		}
		if !slices.ContainsFunc(rows, func(r model.OpenAPIPermission) bool { return r.Code == code && r.Enabled }) {
			return managedAPIInvalid("请先在 API 管理中注册、分组并启用接口，再授予调用权限")
		}
		added = append(added, code)
	}
	// 绑定这个角色的 Token 会立即得到新加的能力，按授出业务权限检查。
	return ensureOpenAPICodesGrantable(ctx, added)
}
