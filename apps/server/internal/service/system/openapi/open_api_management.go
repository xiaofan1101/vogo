package openapi

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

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

const apiRegistrationFields = "id,tenant_id,code,name,name_en,status,auth_mode,public_key,config_app_id,config_environment_id,namespace_scopes,job_id,developer_visible,remark"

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
		// 接口按代码目录里的业务（配置中心、任务中心）分类。
		item := model.OpenAPIRegistrationItem{OpenAPIPermission: spec, Id: row.Id, Status: row.Status, AuthMode: row.AuthMode, PublicKey: row.PublicKey, DeveloperVisible: row.DeveloperVisible, Remark: row.Remark, OpenAPIScope: apiScope(row.ConfigAppId, row.ConfigEnvironmentId, row.JobId, row.NamespaceScopes)}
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
	scopes := make([]model.OpenAPIScope, 0, len(out))
	for _, item := range out {
		scopes = append(scopes, item.OpenAPIScope)
	}
	names, err := scopeNamesTx(ctx, tx, tenant, scopes)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].OpenAPIScopeNames = names[i]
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

		scope := model.OpenAPIScope{NamespaceScopes: []string{}}
		if in.AuthMode == "public" {
			scope = in.OpenAPIScope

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
		data := do.OpenApiRegistration{Name: strings.TrimSpace(in.Name), NameEn: strings.TrimSpace(in.NameEn), Status: in.Status, AuthMode: in.AuthMode, ConfigAppId: scope.ConfigAppId, ConfigEnvironmentId: scope.ConfigEnvironmentId, NamespaceScopes: gjson.New(scope.NamespaceScopes), JobId: scope.JobId, DeveloperVisible: in.DeveloperVisible, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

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

		scope := model.OpenAPIScope{NamespaceScopes: []string{}}
		if in.AuthMode == "public" {
			scope = in.OpenAPIScope
			// Existing publications can still be suspended after their scope is revoked.
			if !(in.Status == 2 && sameAPIScope(scope, apiScope(existing.ConfigAppId, existing.ConfigEnvironmentId, existing.JobId, existing.NamespaceScopes))) {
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
		data := do.OpenApiRegistration{Name: strings.TrimSpace(in.Name), NameEn: strings.TrimSpace(in.NameEn), Status: in.Status, AuthMode: in.AuthMode, ConfigAppId: scope.ConfigAppId, ConfigEnvironmentId: scope.ConfigEnvironmentId, NamespaceScopes: gjson.New(scope.NamespaceScopes), JobId: scope.JobId, DeveloperVisible: in.DeveloperVisible, Remark: in.Remark, UpdatedBy: bizctx.UserID(ctx)}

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

// Options are bounded and tenant-scoped; a caller cannot supply a table name.
func (s *Service) Options(ctx context.Context, kind, keyword string, parent int64) ([]model.OpenAPIOption, error) {
	out := []model.OpenAPIOption{}
	err := ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		var q *gdb.Model
		switch kind {
		case "developer":
			q = dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Where(do.OpenApiDeveloper{TenantId: tenant})
			if keyword != "" {
				q = q.WhereLike("display_name", pgmodel.LikeContains(keyword))
			}
			return q.Fields("id,display_name AS name").OrderDesc("id").Limit(100).Scan(&out)
		case "app":
			q = dao.ConfigApp.Ctx(ctx).TX(tx).Where(do.ConfigApp{TenantId: tenant, Status: 1})
		case "environment":
			q = dao.ConfigEnvironment.Ctx(ctx).TX(tx).Where(do.ConfigEnvironment{TenantId: tenant, AppId: parent, Status: 1})
		case "job":
			// 只列出操作人能触发的任务，过滤规则由任务中心提供。
			if openAPIJobAuthorizer == nil {
				return managedAPIInvalid("openapi.job_center_not_ready_choose")
			}
			var err error
			out, err = openAPIJobAuthorizer.JobTriggerOptionsTx(ctx, tx, tenant, keyword, 100)
			return err
		case "namespace":
			q = dao.ConfigNamespace.Ctx(ctx).TX(tx).As("n").InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").Where("n.tenant_id", tenant).Where("c.environment_id", parent).Where("n.status", 1)
			if keyword != "" {
				q = q.WhereLike("n.name", pgmodel.LikeContains(keyword))
			}
			return q.Fields("n.name AS id,n.name").Group("n.name").Order("n.name").Limit(100).Scan(&out)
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

func validateAPIScopeTx(ctx context.Context, tx gdb.TX, tenant string, scope model.OpenAPIScope, code string, public, lock bool) error {
	needConfig := strings.HasPrefix(code, "openapi:config:")
	needJob := code == OpenAPIJobTrigger
	if needConfig && scope.ConfigAppId <= 0 || needJob && scope.JobId <= 0 {
		return managedAPIInvalid("openapi.scope_required")
	}
	if scope.ConfigAppId > 0 || scope.ConfigEnvironmentId > 0 {
		if scope.ConfigAppId <= 0 || scope.ConfigEnvironmentId <= 0 || len(scope.NamespaceScopes) == 0 || len(scope.NamespaceScopes) > 100 {
			return managedAPIInvalid("openapi.config_scope_incomplete")
		}
		var app, env struct{ Id int64 }
		aq := dao.ConfigApp.Ctx(ctx).TX(tx).Fields("id").Where(do.ConfigApp{TenantId: tenant, Id: scope.ConfigAppId, Status: 1})
		eq := dao.ConfigEnvironment.Ctx(ctx).TX(tx).Fields("id").Where(do.ConfigEnvironment{TenantId: tenant, Id: scope.ConfigEnvironmentId, AppId: scope.ConfigAppId, Status: 1})
		if lock {
			aq = aq.LockUpdate()
			eq = eq.LockUpdate()
		}
		if err := aq.Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if err := eq.Scan(&env); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if app.Id == 0 || env.Id == 0 {
			return managedAPIInvalid("openapi.config_scope_unavailable")
		}
		for _, name := range scope.NamespaceScopes {
			if name == "" || len(name) > 128 || strings.TrimSpace(name) != name || public && name == "*" {
				return managedAPIInvalid("openapi.namespace_scope_invalid")
			}
		}
		// Existing namespace/link resolution enforces its state and ownership at call time.
	} else if len(scope.NamespaceScopes) > 0 {
		return managedAPIInvalid("openapi.namespace_needs_app")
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
