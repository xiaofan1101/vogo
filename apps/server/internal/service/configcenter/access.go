package configcenter

import (
	"context"
	"sort"
	"strings"
	"vogo/internal/fieldpolicy"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	coreservice "vogo/internal/service"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type configCenterAccessKeyRow struct {
	model.ConfigCenterAccessKeyItem
	ScopesJSON *gjson.Json `json:"namespace_scopes"`
}

type configCenterInstanceRow struct {
	model.ConfigCenterInstanceItem
	LabelsJSON *gjson.Json `json:"labels"`
}

func (s *Service) AccessKeyList(ctx context.Context, appID, environmentID int64) ([]model.ConfigCenterAccessKeyItem, error) {
	tenantID := tenantIDFromContext(ctx)
	query := dao.ConfigAccessKey.Ctx(ctx).As("k").
		InnerJoin("config_app a", "a.id=k.app_id AND a.tenant_id=k.tenant_id AND a.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=k.environment_id AND e.app_id=k.app_id AND e.tenant_id=k.tenant_id AND e.deleted_at IS NULL").
		LeftJoin("admin_role ar", "ar.id=k.api_role_id AND ar.tenant_id=k.tenant_id AND ar.deleted_at IS NULL").
		Where("k.tenant_id", tenantID)
	if appID > 0 {
		query = query.Where("k.app_id", appID)
	}
	if environmentID > 0 {
		query = query.Where("k.environment_id", environmentID)
	}
	rows := make([]configCenterAccessKeyRow, 0)
	err := query.Fields("k.id,k.api_role_id,COALESCE(ar.name,'') AS api_role_name,k.app_id,a.app_id AS app_code,a.name AS app_name,k.environment_id,e.code AS environment_code,k.key_id,k.name,k.namespace_scopes,k.status,k.expires_at,k.last_used_at,k.created_by,k.updated_by,k.created_at,k.updated_at").
		Order("k.created_at DESC,k.id DESC").Scan(&rows)
	if err != nil {
		return nil, err
	}
	items := make([]model.ConfigCenterAccessKeyItem, 0, len(rows))
	for _, row := range rows {
		item := row.ConfigCenterAccessKeyItem
		if row.ScopesJSON != nil && !row.ScopesJSON.IsNil() {
			_ = row.ScopesJSON.Scan(&item.NamespaceScopes)
		}
		if item.NamespaceScopes == nil {
			item.NamespaceScopes = make([]string, 0)
		}
		items = append(items, item)
	}
	if err := audituser.Fill(ctx, tenantID, items, func(item *model.ConfigCenterAccessKeyItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) AccessKeyCreate(ctx context.Context, in model.ConfigCenterAccessKeyCreateInput) (model.ConfigCenterAccessKeyItem, string, error) {
	var item model.ConfigCenterAccessKeyItem
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return item, "", configCenterError("令牌名称不能为空")
	}
	expiresAt, err := parseAccessKeyExpiry(in.ExpiresAt)
	if err != nil {
		return item, "", err
	}
	token, keyID, hash, err := newConfigCenterAccessToken()
	if err != nil {
		return item, "", err
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var app struct {
			AppCode         string `json:"app_code"`
			AppName         string `json:"app_name"`
			EnvironmentCode string `json:"environment_code"`
		}
		if scanErr := tx.Model(dao.ConfigEnvironment.Table()).As("e").
			InnerJoin("config_app a", "a.id=e.app_id AND a.tenant_id=e.tenant_id AND a.deleted_at IS NULL").
			Where("e.tenant_id", tenantID).Where("e.id", in.EnvironmentId).Where("e.app_id", in.AppId).
			Where("e.status", 1).Where("a.status", 1).
			Fields("a.app_id AS app_code,a.name AS app_name,e.code AS environment_code").Scan(&app); scanErr != nil && !isConfigCenterNoRows(scanErr) {
			return scanErr
		}
		if app.AppCode == "" {
			return configCenterError("应用或环境不存在")
		}
		scopes, scopeErr := validateAccessKeyScopesTx(ctx, tx, tenantID, in.AppId, in.EnvironmentId, in.NamespaceScopes)
		if scopeErr != nil {
			return scopeErr
		}
		if err := coreservice.EnsureOpenAPIRoleBindingTx(ctx, tx, tenantID, in.APIRoleId); err != nil {
			return err
		}
		id := utility.GenID()
		if _, insertErr := tx.Model(dao.ConfigAccessKey.Table()).Data(do.ConfigAccessKey{
			Id: id, TenantId: tenantID, AppId: in.AppId, EnvironmentId: in.EnvironmentId,
			KeyId: keyID, Name: name, SecretHash: hash, ApiRoleId: in.APIRoleId, NamespaceScopes: gjson.New(scopes),
			Status: 1, ExpiresAt: expiresAt, CreatedBy: userID, UpdatedBy: userID,
		}).Insert(); insertErr != nil {
			return insertErr
		}
		if _, insertErr := tx.Model("public.config_access_key_locator").Data(do.ConfigAccessKeyLocator{
			KeyId: keyID, TenantId: tenantID, AppId: in.AppId, EnvironmentId: in.EnvironmentId,
			Status: 1,
		}).Insert(); insertErr != nil {
			return insertErr
		}
		item = model.ConfigCenterAccessKeyItem{
			AuditInfo: model.AuditInfo{CreatedBy: userID, UpdatedBy: userID, CreatedAt: gtime.Now().String(), UpdatedAt: gtime.Now().String()},
			Id:        id, AppId: in.AppId, AppCode: app.AppCode, AppName: app.AppName,
			EnvironmentId: in.EnvironmentId, EnvironmentCode: app.EnvironmentCode,
			KeyId: keyID, Name: name, NamespaceScopes: scopes, Status: 1, APIRoleId: in.APIRoleId,
			ExpiresAt: in.ExpiresAt,
		}
		return nil
	})
	return item, token, err
}

func (s *Service) AccessKeySetStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return configCenterError("令牌状态无效")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var keys []entity.ConfigAccessKey
		if err := tx.Model(dao.ConfigAccessKey.Table()).Where(do.ConfigAccessKey{TenantId: tenantID}).WhereIn("id", ids).Order("id ASC").LockUpdate().Scan(&keys); err != nil {
			return err
		}
		if len(keys) != len(ids) {
			return configCenterError("部分接入令牌不存在")
		}
		if _, err := tx.Model(dao.ConfigAccessKey.Table()).Where(do.ConfigAccessKey{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.ConfigAccessKey{Status: status, UpdatedBy: userID}).Update(); err != nil {
			return err
		}
		keyIDs := make([]string, 0, len(keys))
		for _, key := range keys {
			keyIDs = append(keyIDs, key.KeyId)
		}
		_, err := tx.Model("public.config_access_key_locator").Where(do.ConfigAccessKeyLocator{TenantId: tenantID}).WhereIn("key_id", keyIDs).
			Data(do.ConfigAccessKeyLocator{Status: status}).Update()
		return err
	})
}

func (s *Service) AccessKeyDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var keys []entity.ConfigAccessKey
		if err := tx.Model(dao.ConfigAccessKey.Table()).Where(do.ConfigAccessKey{TenantId: tenantID}).WhereIn("id", ids).Order("id ASC").LockUpdate().Scan(&keys); err != nil {
			return err
		}
		if len(keys) != len(ids) {
			return configCenterError("部分接入令牌不存在")
		}
		keyIDs := make([]string, 0, len(keys))
		for _, key := range keys {
			keyIDs = append(keyIDs, key.KeyId)
		}
		if _, err := tx.Model("public.config_access_key_locator").Where(do.ConfigAccessKeyLocator{TenantId: tenantID}).WhereIn("key_id", keyIDs).Delete(); err != nil {
			return err
		}
		if _, err := tx.Model(dao.ConfigAccessKey.Table()).Where(do.ConfigAccessKey{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.ConfigAccessKey{Status: 2, DeletedBy: userID, UpdatedBy: userID}).Update(); err != nil {
			return err
		}
		_, err := tx.Model(dao.ConfigAccessKey.Table()).Where(do.ConfigAccessKey{TenantId: tenantID}).WhereIn("id", ids).Delete()
		return err
	})
}

func (s *Service) InstanceList(ctx context.Context, in model.ConfigCenterInstanceListInput) (*model.ConfigCenterInstanceListOutput, error) {
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(in.Page, in.PageSize)
	buildModel := func() *gdb.Model {
		query := dao.ConfigInstance.Ctx(ctx).As("i").
			InnerJoin("config_app a", "a.id=i.app_id AND a.tenant_id=i.tenant_id AND a.deleted_at IS NULL").
			InnerJoin("config_environment e", "e.id=i.environment_id AND e.tenant_id=i.tenant_id AND e.deleted_at IS NULL").
			Where("i.tenant_id", tenantID)
		if in.AppId > 0 {
			query = query.Where("i.app_id", in.AppId)
		}
		if in.EnvironmentId > 0 {
			query = query.Where("i.environment_id", in.EnvironmentId)
		}
		if keyword := strings.TrimSpace(in.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "i.client_ip ILIKE ? OR i.key_id ILIKE ? OR i.namespace_name ILIKE ?"), "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
		}
		return query
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	rows := make([]configCenterInstanceRow, 0)
	if err = buildModel().Fields("i.id,i.app_id,a.app_id AS app_code,e.code AS environment_code,i.cluster_name,i.data_center,i.namespace_name,i.key_id,i.client_ip,i.labels,i.release_key,i.last_seen_at").
		Order("i.last_seen_at DESC,i.id DESC").Limit((page-1)*pageSize, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.ConfigCenterInstanceItem, 0, len(rows))
	for _, row := range rows {
		item := row.ConfigCenterInstanceItem
		item.Labels = make(map[string]string)
		if row.LabelsJSON != nil && !row.LabelsJSON.IsNil() {
			_ = row.LabelsJSON.Scan(&item.Labels)
		}
		items = append(items, item)
	}
	return &model.ConfigCenterInstanceListOutput{Items: items, Total: total}, nil
}

func parseAccessKeyExpiry(value string) (*gtime.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	expiresAt := gtime.NewFromStr(value)
	if expiresAt == nil {
		return nil, configCenterError("令牌有效期格式无效")
	}
	if !expiresAt.After(gtime.Now()) {
		return nil, configCenterError("令牌有效期必须晚于当前时间")
	}
	return expiresAt, nil
}

func validateAccessKeyScopesTx(ctx context.Context, tx gdb.TX, tenantID string, appID, environmentID int64, input []string) ([]string, error) {
	wanted := make(map[string]struct{})
	for _, scope := range input {
		scope = strings.TrimSpace(scope)
		if scope == "" {
			continue
		}
		if !namespaceNamePattern.MatchString(scope) {
			return nil, configCenterError("命名空间范围格式无效")
		}
		wanted[scope] = struct{}{}
	}
	if len(wanted) == 0 {
		return []string{}, nil
	}
	var names []string
	if err := tx.Model(dao.ConfigNamespace.Table()).As("n").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.app_id", appID).Where("c.environment_id", environmentID).
		Where("n.status", 1).Fields("n.name").Scan(&names); err != nil {
		return nil, err
	}
	var aliases []string
	if err := tx.Model(dao.ConfigNamespaceLink.Table()).As("l").
		InnerJoin("config_cluster c", "c.id=l.target_cluster_id AND c.tenant_id=l.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=l.tenant_id AND e.deleted_at IS NULL").
		Where("l.tenant_id", tenantID).Where("e.id", environmentID).Where("e.app_id", appID).Where("l.status", 1).
		Fields("l.namespace_name").Scan(&aliases); err != nil {
		return nil, err
	}
	allowed := make(map[string]struct{}, len(names)+len(aliases))
	for _, name := range append(names, aliases...) {
		allowed[name] = struct{}{}
	}
	result := make([]string, 0, len(wanted))
	for scope := range wanted {
		if _, ok := allowed[scope]; !ok {
			return nil, configCenterError("命名空间范围不存在: " + scope)
		}
		result = append(result, scope)
	}
	sort.Strings(result)
	return result, nil
}
