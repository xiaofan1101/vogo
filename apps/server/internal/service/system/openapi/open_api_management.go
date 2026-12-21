package openapi

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

type Service struct{}

func New() *Service { return &Service{} }

func requireManagedAPIPermission(ctx context.Context, code string) error {
	allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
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
	return tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), fn)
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
		return managedAPIInvalid("openapi.record_changed")
	}
	return nil
}
func apiScope(job int64) model.OpenAPIScope {
	return model.OpenAPIScope{JobId: job}
}

const apiRegistrationFields = "id,tenant_id,code,name,name_en,status,auth_mode,public_key,job_id,remark"

func registeredAPIsTx(ctx context.Context, tx gdb.TX, tenant string) ([]model.OpenAPIRegistrationItem, error) {
	rows := []entity.OpenApiRegistration{}
	if err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Fields(apiRegistrationFields).Where(do.OpenApiRegistration{TenantId: tenant}).Limit(2000).Scan(&rows); err != nil {
		return nil, err
	}
	byCode := map[string]entity.OpenApiRegistration{}
	for _, row := range rows {
		byCode[row.Code] = row
	}
	out := make([]model.OpenAPIRegistrationItem, 0, len(openAPICatalog))
	for _, spec := range openAPICatalog {
		row := byCode[spec.Code]
		// 接口按代码目录里的业务分类。
		item := model.OpenAPIRegistrationItem{OpenAPIPermission: spec, Id: row.Id, Status: row.Status, AuthMode: row.AuthMode, PublicKey: row.PublicKey, Remark: row.Remark, OpenAPIScope: apiScope(row.JobId)}
		item.Registered = row.Id > 0
		item.Enabled = row.Status == 1
		item.Credential = "api"
		item.ServiceName = i18n.T(ctx, openAPIServiceNameKey(spec.Service), nil)
		nameKey := openAPIDefaultNameKey(spec.Code)
		item.NameZh, item.NameEn = i18n.Text(i18n.ZhCN, nameKey, nil), i18n.Text(i18n.EnUS, nameKey, nil)
		if row.Id > 0 {
			item.NameZh, item.NameEn = row.Name, row.NameEn
		}
		item.Name = i18n.Pick(ctx, item.NameZh, item.NameEn)
		out = append(out, item)
	}
	return out, nil
}
func (s *Service) APIs(ctx context.Context) ([]model.OpenAPIRegistrationItem, error) {
	var out []model.OpenAPIRegistrationItem
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		var err error
		out, err = registeredAPIsTx(ctx, tx, bizctx.TenantID(ctx))
		return err
	})
	return out, err
}

func (s *Service) CreateAPI(ctx context.Context, in model.OpenAPIRegistrationCreateInput) (int64, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:api:manage"); err != nil {
		return 0, err
	}
	if err := ValidateOpenAPIPermissions([]string{in.Code}); err != nil {
		return 0, err
	}
	if in.AuthMode != "token" && in.AuthMode != "public" {
		return 0, managedAPIInvalid("openapi.auth_mode_invalid")
	}
	if in.Status != 1 && in.Status != 2 || strings.TrimSpace(in.Name) == "" {
		return 0, managedAPIInvalid("openapi.name_or_status_invalid")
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
	id := int64(0)
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)

		scope := model.OpenAPIScope{}
		if in.AuthMode == "public" {
			scope = in.OpenAPIScope

			if err := validateAPIScopeTx(ctx, tx, tenant, scope, in.Code, true); err != nil {
				return err
			}
			// 启用的公开接口任何人都能调用：发布人必须能触发该任务，且脚本或命令任务不能公开；停用不受限。
			if in.Status == 1 {
				if err := authorizeOpenAPIJobScopeTx(ctx, tx, tenant, scope, true); err != nil {
					return err
				}
			}
		}
		data := do.OpenApiRegistration{Name: strings.TrimSpace(in.Name), NameEn: strings.TrimSpace(in.NameEn), Status: in.Status, AuthMode: in.AuthMode, JobId: scope.JobId, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

		key, err := NewManagedAPIPublicKey(ctx)
		if err != nil {
			return err
		}
		id = snowflake.GenID()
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

func (s *Service) UpdateAPI(ctx context.Context, in model.OpenAPIRegistrationUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err := requireManagedAPIPermission(ctx, "open-api:api:manage"); err != nil {
		return 0, err
	}
	if err := ValidateOpenAPIPermissions([]string{in.Code}); err != nil {
		return 0, err
	}
	if in.AuthMode != "token" && in.AuthMode != "public" {
		return 0, managedAPIInvalid("openapi.auth_mode_invalid")
	}
	if in.Status != 1 && in.Status != 2 || strings.TrimSpace(in.Name) == "" {
		return 0, managedAPIInvalid("openapi.name_or_status_invalid")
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
		var existing entity.OpenApiRegistration

		if err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Fields(apiRegistrationFields).Where(do.OpenApiRegistration{TenantId: tenant, Id: id}).LockUpdate().Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if existing.Id == 0 || existing.Code != in.Code {
			return managedAPIInvalid("openapi.registration_changed")
		}
		// Editing an existing public publication also requires the publication permission.
		if existing.AuthMode == "public" {
			if err := requireManagedAPIPermission(ctx, "open-api:api:publish"); err != nil {
				return err
			}
		}

		scope := model.OpenAPIScope{}
		if in.AuthMode == "public" {
			scope = in.OpenAPIScope
			// Existing publications can still be suspended after their scope is revoked.
			if !(in.Status == 2 && scope == apiScope(existing.JobId)) {
				if err := validateAPIScopeTx(ctx, tx, tenant, scope, in.Code, true); err != nil {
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
		data := do.OpenApiRegistration{Name: strings.TrimSpace(in.Name), NameEn: strings.TrimSpace(in.NameEn), Status: in.Status, AuthMode: in.AuthMode, JobId: scope.JobId, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

		return apiAffected(dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: tenant, Id: id}).Data(data).Update())
	})
	return id, err
}

// DeleteAPI 注销一批接口并撤销公开地址，任一条已不存在时整批不变。
func (s *Service) DeleteAPI(ctx context.Context, ids []int64) error {
	if err := requireManagedAPIPermission(ctx, "open-api:api:manage"); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		records := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: tenant}).WhereIn("id", ids)
		// 先锁定核对整批，全部存在才删除，避免外层事务里留下删了一半的结果。
		found, err := records.Clone().Fields("id").LockUpdate().Array()
		if err != nil {
			return err
		}
		if len(found) != len(ids) {
			return managedAPIInvalid("openapi.record_changed")
		}
		result, err := records.Delete()
		if err := pgmodel.RequireAffected(result, err, len(ids), "openapi.record_changed"); err != nil {
			return err
		}
		_, err = ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, Kind: "public"}).WhereIn("record_id", ids).Delete()
		return err
	})
}

const apiTokenFields = "id,tenant_id,name,token_key,role_id,status,expires_at,last_used_at,job_id,remark,created_at"

func (s *Service) Tokens(ctx context.Context, page, size int, keyword string) ([]model.OpenAPITokenItem, int, error) {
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
			query = query.WhereLike("name", pgmodel.LikeContains(k))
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
			out = append(out, model.OpenAPITokenItem{Id: r.Id, Name: r.Name, TokenKey: r.TokenKey, RoleId: r.RoleId, RoleName: names[r.RoleId], Status: r.Status, ExpiresAt: viewtime.Format(r.ExpiresAt), LastUsedAt: viewtime.Format(r.LastUsedAt), CreatedAt: viewtime.Format(r.CreatedAt), Remark: r.Remark, OpenAPIScope: apiScope(r.JobId)})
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
		return nil, managedAPIInvalid("openapi.expires_at_format")
	}
	return gtime.NewFromTime(t), nil
}

// sameTokenExpiry 前端按秒提交时间，比较时忽略秒以下的差别。
func sameTokenExpiry(stored, submitted *gtime.Time) bool {
	return stored != nil && submitted != nil && stored.Time.Truncate(time.Second).Equal(submitted.Time.Truncate(time.Second))
}

func (s *Service) CreateToken(ctx context.Context, in model.OpenAPITokenCreateInput) (int64, string, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:token:manage"); err != nil {
		return 0, "", err
	}
	if strings.TrimSpace(in.Name) == "" || in.RoleId <= 0 || (in.Status != 1 && in.Status != 2) {
		return 0, "", managedAPIInvalid("openapi.token_fields_invalid")
	}
	expiry, err := apiTokenExpiry(in.ExpiresAt)
	if err != nil {
		return 0, "", err
	}
	id := int64(0)
	plain := ""
	err = ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)

		if expiry != nil && !expiry.After(gtime.Now()) {
			return managedAPIInvalid("openapi.expires_at_past")
		}
		var role openAPIRoleState
		if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").Where(do.AdminRole{TenantId: tenant, Id: in.RoleId}).LockUpdate().Scan(&role); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if role.Id == 0 || systemaccess.RoleEffectiveStatusAt(time.Now(), role.Status, role.ValidFrom, role.ValidUntil) != systemaccess.AccountEffectiveStatusActive {
			return managedAPIInvalid("openapi.role_required")
		}
		// 新建一律按操作人的业务权限检查：明文会交给操作人，别人启用后就能用（修改时的放宽见 UpdateToken）。
		if err := validateAPIScopeTx(ctx, tx, tenant, in.OpenAPIScope, "", true); err != nil {
			return err
		}
		// 绑定任务的 Token 等同于交出触发该任务的能力，按后台触发同一套规则检查。
		if err := authorizeOpenAPIJobScopeTx(ctx, tx, tenant, in.OpenAPIScope, false); err != nil {
			return err
		}
		if err := ensureOpenAPITokenGrantable(ctx, role, in.OpenAPIScope); err != nil {
			return err
		}
		data := do.OpenApiToken{Name: strings.TrimSpace(in.Name), RoleId: in.RoleId, Status: in.Status, ExpiresAt: expiry, JobId: in.JobId, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

		token, key, hash, err := NewManagedAPIToken(ctx)
		if err != nil {
			return err
		}
		id = snowflake.GenID()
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

func (s *Service) UpdateToken(ctx context.Context, in model.OpenAPITokenUpdateInput) (int64, string, error) {
	if in.Id <= 0 {
		return 0, "", inputerror.Invalid("common.id_required")
	}
	if err := requireManagedAPIPermission(ctx, "open-api:token:manage"); err != nil {
		return 0, "", err
	}
	if strings.TrimSpace(in.Name) == "" || in.RoleId <= 0 || (in.Status != 1 && in.Status != 2) {
		return 0, "", managedAPIInvalid("openapi.token_fields_invalid")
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

		if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(apiTokenFields).Where(do.OpenApiToken{TenantId: tenant, Id: id}).LockUpdate().Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if existing.Id == 0 {
			return managedAPIInvalid("openapi.token_not_found")
		}

		if expiry != nil && !expiry.After(gtime.Now()) && (!sameTokenExpiry(existing.ExpiresAt, expiry)) {
			return managedAPIInvalid("openapi.expires_at_past")
		}
		unchangedRevocation := in.Status == 2 && in.RoleId == existing.RoleId && in.OpenAPIScope == apiScope(existing.JobId)
		var role openAPIRoleState
		if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").Where(do.AdminRole{TenantId: tenant, Id: in.RoleId}).LockUpdate().Scan(&role); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if !unchangedRevocation && (role.Id == 0 || systemaccess.RoleEffectiveStatusAt(time.Now(), role.Status, role.ValidFrom, role.ValidUntil) != systemaccess.AccountEffectiveStatusActive) {
			return managedAPIInvalid("openapi.role_required")
		}
		// 需要按操作人的业务权限检查的情形：保存后仍启用（等同于交出 Token 的能力）；新建（明文会交给操作人，
		// 别人启用后就能用）；改了角色或范围（启用的人看到的是改过的授权）。只停用或改名称、备注不检查，权限不够的人也能撤销。
		grantChanged := in.RoleId != existing.RoleId || in.OpenAPIScope != apiScope(existing.JobId)
		checkGrant := in.Status == 1 || grantChanged
		if !unchangedRevocation {
			if err := validateAPIScopeTx(ctx, tx, tenant, in.OpenAPIScope, "", true); err != nil {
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
		data := do.OpenApiToken{Name: strings.TrimSpace(in.Name), RoleId: in.RoleId, Status: in.Status, ExpiresAt: expiry, JobId: in.JobId, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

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
	})
	if err != nil {
		return 0, "", err
	}
	return id, plain, nil
}
func (s *Service) RotateToken(ctx context.Context, id int64) (string, error) {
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
		if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(apiTokenFields).Where(do.OpenApiToken{TenantId: tenant, Id: id}).LockUpdate().Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if existing.Id == 0 {
			return managedAPIInvalid("openapi.token_not_found")
		}
		var role openAPIRoleState
		if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").Where(do.AdminRole{TenantId: tenant, Id: existing.RoleId}).Scan(&role); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		existingScope := apiScope(existing.JobId)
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

// DeleteToken 撤销并删除一批 Token，任一条已不存在时整批不变。
func (s *Service) DeleteToken(ctx context.Context, ids []int64) error {
	if err := requireManagedAPIPermission(ctx, "open-api:token:manage"); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		records := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: tenant}).WhereIn("id", ids)
		// 先锁定核对整批，全部存在才删除，避免外层事务里留下删了一半的结果。
		found, err := records.Clone().Fields("id").LockUpdate().Array()
		if err != nil {
			return err
		}
		if len(found) != len(ids) {
			return managedAPIInvalid("openapi.record_changed")
		}
		result, err := records.Delete()
		if err := pgmodel.RequireAffected(result, err, len(ids), "openapi.record_changed"); err != nil {
			return err
		}
		_, err = ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, Kind: "token"}).WhereIn("record_id", ids).Delete()
		return err
	})
}

// Options are bounded and tenant-scoped; a caller cannot supply a table name.
func (s *Service) Options(ctx context.Context, kind, keyword string) ([]model.OpenAPIOption, error) {
	out := []model.OpenAPIOption{}
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		var q *gdb.Model
		switch kind {
		case "role":
			q = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant, Status: 1})
		case "job":
			// 只列出操作人能触发的任务，过滤规则由任务中心提供。
			if openAPIJobAuthorizer == nil {
				return managedAPIInvalid("openapi.job_center_not_ready_choose")
			}
			var err error
			out, err = openAPIJobAuthorizer.JobTriggerOptionsTx(ctx, tx, tenant, keyword, 100)
			return err
		default:
			return managedAPIInvalid("openapi.option_kind_invalid")
		}
		if keyword != "" {
			q = q.WhereLike("name", pgmodel.LikeContains(keyword))
		}
		return q.Fields("id,name").Order("id").Limit(100).Scan(&out)
	})
	return out, err
}

func validateAPIScopeTx(ctx context.Context, tx gdb.TX, tenant string, scope model.OpenAPIScope, code string, lock bool) error {
	if code == OpenAPIJobTrigger && scope.JobId <= 0 {
		return managedAPIInvalid("openapi.scope_required")
	}
	if scope.JobId > 0 {
		var job struct{ Id int64 }
		q := dao.JobDefinition.Ctx(ctx).TX(tx).Fields("id").Where(do.JobDefinition{TenantId: tenant, Id: scope.JobId, Status: "enabled", ApiTriggerEnabled: true})
		if lock {
			q = q.LockUpdate()
		}
		if err := q.Scan(&job); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if job.Id == 0 {
			return managedAPIInvalid("openapi.job_unavailable")
		}
	}
	return nil
}

// Registered role directory includes disabled records for revocation and review.
func ManagedRoleAPIsTx(ctx context.Context, tx gdb.TX, tenant string) ([]model.OpenAPIPermission, error) {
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
func ValidateNewManagedAPIGrants(ctx context.Context, tx gdb.TX, before *model.RolePermissionSnapshot, values []string) error {
	old := []string{}
	if before != nil {
		old = before.Role.APIPermissions
	}
	rows, err := ManagedRoleAPIsTx(ctx, tx, bizctx.TenantID(ctx))
	if err != nil {
		return err
	}
	added := []string{}
	for _, code := range values {
		if slices.Contains(old, code) {
			continue
		}
		if !slices.ContainsFunc(rows, func(r model.OpenAPIPermission) bool { return r.Code == code && r.Enabled }) {
			return managedAPIInvalid("openapi.register_before_grant")
		}
		added = append(added, code)
	}
	// 绑定这个角色的 Token 会立即得到新加的能力，按授出业务权限检查。
	return EnsureOpenAPICodesGrantable(ctx, added)
}
