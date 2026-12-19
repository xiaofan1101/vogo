package configcenter

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

const (
	defaultConfigClusterCode                 = "default"
	defaultConfigClusterName                 = "默认集群"
	defaultConfigNamespaceName               = "application"
	defaultConfigNamespaceFormat             = "properties"
	configCenterNamespaceLinkTargetCondition = "l.target_cluster_id = ?"
	configCenterNamespaceLinkSourceCondition = "l.source_namespace_id = ?"
)

var defaultConfigEnvironments = []struct {
	code            string
	name            string
	requireApproval bool
	sort            int
}{
	{code: "DEV", name: "开发环境", sort: 1},
	{code: "TEST", name: "测试环境", sort: 2},
	{code: "PROD", name: "生产环境", requireApproval: true, sort: 3},
}

type configCenterIDRow struct {
	Id int64 `json:"id"`
}

func configCenterRowIDs(rows []configCenterIDRow) []int64 {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	return ids
}

func newDefaultConfigNamespaceData(id int64, tenantID string, appID, clusterID, userID int64) do.ConfigNamespace {
	return do.ConfigNamespace{
		Id:           id,
		TenantId:     tenantID,
		AppId:        appID,
		ClusterId:    clusterID,
		Name:         defaultConfigNamespaceName,
		Format:       defaultConfigNamespaceFormat,
		IsPublic:     false,
		DraftVersion: int64(0),
		Status:       1,
		Remark:       "",
		CreatedBy:    userID,
		UpdatedBy:    userID,
	}
}

func insertDefaultConfigNamespaceTx(tx gdb.TX, tenantID string, appID, clusterID, userID int64) error {
	_, err := tx.Model(dao.ConfigNamespace.Table()).
		Data(newDefaultConfigNamespaceData(snowflake.GenID(), tenantID, appID, clusterID, userID)).
		Insert()
	return err
}

func (s *Service) AppList(ctx context.Context, in model.ConfigCenterAppListInput) (*model.ConfigCenterAppListOutput, error) {
	var (
		tenantID       = tenantIDFromContext(ctx)
		page, pageSize = normalizePage(in.Page, in.PageSize)
	)
	buildModel := func() *gdb.Model {
		query := dao.ConfigApp.Ctx(ctx).Where(do.ConfigApp{TenantId: tenantID})
		if keyword := strings.TrimSpace(in.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "app_id ILIKE ? OR name ILIKE ? OR owner ILIKE ?"), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
		}
		if in.Status != nil {
			query = query.Where(do.ConfigApp{Status: *in.Status})
		}
		return query
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	items := make([]model.ConfigCenterAppItem, 0)
	if err = buildModel().
		Fields("id, app_id, name, owner, description, status, created_by, updated_by, created_at, updated_at").
		Order(listfilter.Order(ctx, "configApp", "", "created_at DESC, id DESC")).
		Limit((page-1)*pageSize, pageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if err := audituser.Fill(ctx, tenantID, items, func(item *model.ConfigCenterAppItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.ConfigCenterAppListOutput{Items: items, Total: total}, nil
}

func (s *Service) AppSave(ctx context.Context, in model.ConfigCenterAppSaveInput) (int64, error) {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		appCode  = strings.TrimSpace(in.AppId)
		name     = strings.TrimSpace(in.Name)
	)
	if tenantID == "" {
		return 0, configCenterError("config_center.tenant_context_required")
	}
	if !appCodePattern.MatchString(appCode) {
		return 0, configCenterError("config_center.app_code_invalid")
	}
	if name == "" {
		return 0, configCenterError("config_center.app_name_required")
	}
	if in.Status == 0 {
		in.Status = 1
	}

	if in.Id > 0 {
		var current struct {
			AppId string `json:"app_id"`
		}
		if err := dao.ConfigApp.Ctx(ctx).
			Fields("app_id").
			Where(do.ConfigApp{Id: in.Id, TenantId: tenantID}).
			Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.AppId == "" {
			return 0, configCenterError("config_center.app_not_found")
		}
		if current.AppId != appCode {
			return 0, configCenterError("config_center.app_code_immutable")
		}
		_, err := dao.ConfigApp.Ctx(ctx).
			Where(do.ConfigApp{Id: in.Id, TenantId: tenantID}).
			Data(do.ConfigApp{
				Name:        name,
				Owner:       strings.TrimSpace(in.Owner),
				Description: strings.TrimSpace(in.Description),
				Status:      in.Status,
				UpdatedBy:   userID,
			}).Update()
		return in.Id, err
	}

	appID := snowflake.GenID()
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Model(dao.ConfigApp.Table()).Data(do.ConfigApp{
			Id:          appID,
			TenantId:    tenantID,
			AppId:       appCode,
			Name:        name,
			Owner:       strings.TrimSpace(in.Owner),
			Description: strings.TrimSpace(in.Description),
			Status:      in.Status,
			CreatedBy:   userID,
			UpdatedBy:   userID,
		}).Insert(); err != nil {
			if isUniqueViolation(err) {
				return configCenterError("config_center.app_code_exists")
			}
			return err
		}
		for _, preset := range defaultConfigEnvironments {
			environmentID := snowflake.GenID()
			clusterID := snowflake.GenID()
			if _, err := tx.Model(dao.ConfigEnvironment.Table()).Data(do.ConfigEnvironment{
				Id:              environmentID,
				TenantId:        tenantID,
				AppId:           appID,
				Code:            preset.code,
				Name:            preset.name,
				RequireApproval: preset.requireApproval,
				Status:          1,
				Sort:            preset.sort,
				CreatedBy:       userID,
				UpdatedBy:       userID,
			}).Insert(); err != nil {
				return err
			}
			if _, err := tx.Model(dao.ConfigCluster.Table()).Data(do.ConfigCluster{
				Id:            clusterID,
				TenantId:      tenantID,
				EnvironmentId: environmentID,
				Code:          defaultConfigClusterCode,
				Name:          defaultConfigClusterName,
				DataCenter:    "",
				Status:        1,
				Sort:          1,
				CreatedBy:     userID,
				UpdatedBy:     userID,
			}).Insert(); err != nil {
				return err
			}
			if err := insertDefaultConfigNamespaceTx(tx, tenantID, appID, clusterID, userID); err != nil {
				return err
			}
		}
		return nil
	})
	return appID, err
}

func (s *Service) AppDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "config_app", id); err != nil {
				return err
			}
			if _, err := dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{TenantId: tenantIDFromContext(ctx), AppId: id}).Delete(); err != nil {
				return err
			}
			root := tx.Model(dao.ConfigApp.Table()).Where(do.ConfigApp{TenantId: tenantIDFromContext(ctx), Id: id})
			if _, err := root.Data(do.ConfigApp{DeletedBy: userIDFromContext(ctx)}).Update(); err != nil {
				return err
			}
			if _, err := root.Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) AppStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return configCenterError("config_center.app_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	result, err := dao.ConfigApp.Ctx(ctx).
		Where(do.ConfigApp{TenantId: tenantIDFromContext(ctx)}).WhereIn("id", ids).
		Data(do.ConfigApp{Status: status, UpdatedBy: userIDFromContext(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return configCenterError("config_center.apps_partially_not_found")
	}
	return nil
}

func (s *Service) EnvironmentList(ctx context.Context, appID int64) ([]model.ConfigCenterEnvironmentItem, error) {
	items := make([]model.ConfigCenterEnvironmentItem, 0)
	err := dao.ConfigEnvironment.Ctx(ctx).
		Where(do.ConfigEnvironment{TenantId: tenantIDFromContext(ctx), AppId: appID}).
		Fields("id, app_id, code, name, require_approval, status, sort").
		Order("sort ASC, id ASC").Scan(&items)
	return items, err
}

func (s *Service) EnvironmentSave(ctx context.Context, in model.ConfigCenterEnvironmentSaveInput) (int64, error) {
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigApp.Ctx(ctx), in.AppId); err != nil {
			return err
		}
		var saveErr error
		id, saveErr = s.environmentSaveLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) environmentSaveLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterEnvironmentSaveInput) (int64, error) {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		code     = strings.ToUpper(strings.TrimSpace(in.Code))
	)
	if !environmentPattern.MatchString(code) {
		return 0, configCenterError("config_center.environment_code_invalid")
	}
	if strings.TrimSpace(in.Name) == "" {
		return 0, configCenterError("config_center.environment_name_required")
	}
	appCount, err := dao.ConfigApp.Ctx(ctx).TX(tx).Where(do.ConfigApp{TenantId: tenantID, Id: in.AppId}).Count()
	if err != nil {
		return 0, err
	}
	if appCount == 0 {
		return 0, configCenterError("config_center.app_not_found")
	}
	if in.Status == 0 {
		in.Status = 1
	}
	if in.Id > 0 {
		var current struct {
			AppId           int64  `json:"app_id"`
			Code            string `json:"code"`
			RequireApproval bool   `json:"require_approval"`
		}
		if err = dao.ConfigEnvironment.Ctx(ctx).TX(tx).Fields("app_id,code,require_approval").Where(do.ConfigEnvironment{TenantId: tenantID, Id: in.Id}).LockUpdate().Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.AppId == 0 {
			return 0, configCenterError("config_center.environment_not_found")
		}
		if current.AppId != in.AppId || current.Code != code {
			return 0, configCenterError("config_center.environment_immutable")
		}
		// 关闭审批后发布直接生效：有发布权限的人能先关掉审批、发布、再打开，绕过双人审批，因此关闭审批要求审批权限。
		if current.RequireApproval && !in.RequireApproval {
			allowed, accessErr := systemaccess.HasAnyAccessCode(ctx, userID, []string{configReleaseReviewPermission})
			if accessErr != nil {
				return 0, accessErr
			}
			if !allowed {
				return 0, configCenterPermissionError("config_center.environment_approval_disable_denied")
			}
		}
		_, err = dao.ConfigEnvironment.Ctx(ctx).TX(tx).
			Where(do.ConfigEnvironment{TenantId: tenantID, Id: in.Id}).
			Data(do.ConfigEnvironment{Code: code, Name: strings.TrimSpace(in.Name), RequireApproval: in.RequireApproval, Status: in.Status, Sort: in.Sort, UpdatedBy: userID}).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("config_center.environment_code_exists")
		}
		return in.Id, err
	}

	environmentID := snowflake.GenID()
	clusterID := snowflake.GenID()
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Model(dao.ConfigEnvironment.Table()).Data(do.ConfigEnvironment{
			Id: environmentID, TenantId: tenantID, AppId: in.AppId, Code: code,
			Name: strings.TrimSpace(in.Name), RequireApproval: in.RequireApproval,
			Status: in.Status, Sort: in.Sort, CreatedBy: userID, UpdatedBy: userID,
		}).Insert(); err != nil {
			if isUniqueViolation(err) {
				return configCenterError("config_center.environment_code_exists")
			}
			return err
		}
		if _, err := tx.Model(dao.ConfigCluster.Table()).Data(do.ConfigCluster{
			Id: clusterID, TenantId: tenantID, EnvironmentId: environmentID,
			Code: defaultConfigClusterCode, Name: defaultConfigClusterName, Status: 1, Sort: 1,
			CreatedBy: userID, UpdatedBy: userID,
		}).Insert(); err != nil {
			return err
		}
		return insertDefaultConfigNamespaceTx(tx, tenantID, in.AppId, clusterID, userID)
	})
	return environmentID, err
}

func (s *Service) EnvironmentDelete(ctx context.Context, id int64) error {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return s.deleteEnvironmentTx(ctx, tx, tenantID, id, userID)
	})
}

func (s *Service) deleteEnvironmentTx(ctx context.Context, tx gdb.TX, tenantID string, id, userID int64) error {
	if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "config_environment", id); err != nil {
		return err
	}
	if _, err := dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{TenantId: tenantIDFromContext(ctx), EnvironmentId: id}).Delete(); err != nil {
		return err
	}
	root := tx.Model(dao.ConfigEnvironment.Table()).Where(do.ConfigEnvironment{TenantId: tenantID, Id: id})
	if _, err := root.Data(do.ConfigEnvironment{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	_, err := root.Delete()
	return err
}

func (s *Service) ClusterList(ctx context.Context, environmentID int64) ([]model.ConfigCenterClusterItem, error) {
	items := make([]model.ConfigCenterClusterItem, 0)
	err := dao.ConfigCluster.Ctx(ctx).
		Where(do.ConfigCluster{TenantId: tenantIDFromContext(ctx), EnvironmentId: environmentID}).
		Fields("id, environment_id, code, name, data_center, status, sort").
		Order("sort ASC, id ASC").Scan(&items)
	return items, err
}

func (s *Service) ClusterSave(ctx context.Context, in model.ConfigCenterClusterSaveInput) (int64, error) {
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigEnvironment.Ctx(ctx), in.EnvironmentId); err != nil {
			return err
		}
		var saveErr error
		id, saveErr = s.clusterSaveLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) clusterSaveLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterClusterSaveInput) (int64, error) {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		code     = strings.TrimSpace(in.Code)
	)
	if !clusterPattern.MatchString(code) {
		return 0, configCenterError("config_center.cluster_code_invalid")
	}
	if strings.TrimSpace(in.Name) == "" {
		return 0, configCenterError("config_center.cluster_name_required")
	}
	var environment struct {
		AppId int64 `json:"app_id"`
	}
	if err := dao.ConfigEnvironment.Ctx(ctx).TX(tx).
		Fields("app_id").
		Where(do.ConfigEnvironment{TenantId: tenantID, Id: in.EnvironmentId}).
		Scan(&environment); err != nil && !isConfigCenterNoRows(err) {
		return 0, err
	}
	if environment.AppId == 0 {
		return 0, configCenterError("config_center.environment_not_found")
	}
	if in.Status == 0 {
		in.Status = 1
	}
	data := do.ConfigCluster{
		EnvironmentId: in.EnvironmentId,
		Code:          code,
		Name:          strings.TrimSpace(in.Name),
		DataCenter:    strings.TrimSpace(in.DataCenter),
		Status:        in.Status,
		Sort:          in.Sort,
		UpdatedBy:     userID,
	}
	if in.Id > 0 {
		var current struct {
			EnvironmentId int64  `json:"environment_id"`
			Code          string `json:"code"`
			DataCenter    string `json:"data_center"`
		}
		if err := dao.ConfigCluster.Ctx(ctx).TX(tx).Fields("environment_id,code,data_center").Where(do.ConfigCluster{TenantId: tenantID, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.EnvironmentId == 0 {
			return 0, configCenterError("config_center.environment_cluster_not_found")
		}
		if current.EnvironmentId != in.EnvironmentId || current.Code != code || current.DataCenter != strings.TrimSpace(in.DataCenter) {
			return 0, configCenterError("config_center.cluster_immutable")
		}
		_, err := dao.ConfigCluster.Ctx(ctx).TX(tx).Where(do.ConfigCluster{TenantId: tenantID, Id: in.Id}).Data(data).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("config_center.cluster_code_exists")
		}
		return in.Id, err
	}
	id := snowflake.GenID()
	data.Id = id
	data.TenantId = tenantID
	data.CreatedBy = userID
	err := g.DB().Transaction(ctx, func(_ context.Context, tx gdb.TX) error {
		if _, err := tx.Model(dao.ConfigCluster.Table()).Data(data).Insert(); err != nil {
			return err
		}
		return insertDefaultConfigNamespaceTx(tx, tenantID, environment.AppId, id, userID)
	})
	if isUniqueViolation(err) {
		return 0, configCenterError("config_center.cluster_code_exists")
	}
	return id, err
}

func (s *Service) ClusterDelete(ctx context.Context, id int64) error {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return s.deleteClusterTx(ctx, tx, tenantID, id, userID)
	})
}

func (s *Service) deleteClusterTx(ctx context.Context, tx gdb.TX, tenantID string, id, userID int64) error {
	if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "config_cluster", id); err != nil {
		return err
	}
	root := tx.Model(dao.ConfigCluster.Table()).Where(do.ConfigCluster{TenantId: tenantID, Id: id})
	if _, err := root.Data(do.ConfigCluster{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	_, err := root.Delete()
	return err
}

func (s *Service) NamespaceList(ctx context.Context, clusterID int64) ([]model.ConfigCenterNamespaceItem, error) {
	items := make([]model.ConfigCenterNamespaceItem, 0)
	err := dao.ConfigNamespace.Ctx(ctx).As("n").
		LeftJoin("config_release r", "r.id = n.current_release_id AND r.tenant_id = n.tenant_id").
		Where("n.tenant_id", tenantIDFromContext(ctx)).
		Where("n.cluster_id", clusterID).
		Fields("n.id,n.app_id,n.cluster_id,n.name,n.format,n.is_public,n.current_release_id,n.current_gray_release_id,n.draft_version,n.status,n.remark,n.updated_at,COALESCE(r.version,0) AS published_version,CASE WHEN r.id IS NULL THEN n.draft_version > 0 ELSE n.draft_version <> r.source_draft_version END AS has_draft_changes").
		Order("n.name ASC, n.id ASC").Scan(&items)
	return items, err
}

func (s *Service) NamespaceSave(ctx context.Context, in model.ConfigCenterNamespaceSaveInput) (int64, error) {
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigCluster.Ctx(ctx), in.ClusterId); err != nil {
			return err
		}
		found, err := dao.ConfigNamespaceLink.Ctx(ctx).TX(tx).Where(do.ConfigNamespaceLink{TenantId: tenantIDFromContext(ctx), TargetClusterId: in.ClusterId, NamespaceName: strings.TrimSpace(in.Name)}).Fields("id").Limit(1).One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return configCenterError("config_center.shared_namespace_name_exists")
		}
		var saveErr error
		id, saveErr = s.namespaceSaveLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) namespaceSaveLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterNamespaceSaveInput) (int64, error) {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		name     = strings.TrimSpace(in.Name)
		format   = strings.ToLower(strings.TrimSpace(in.Format))
	)
	if !namespaceNamePattern.MatchString(name) {
		return 0, configCenterError("config_center.namespace_name_invalid")
	}
	switch format {
	case "properties", "json", "yaml", "yml", "text":
	default:
		return 0, configCenterError("config_center.namespace_format_unsupported")
	}
	clusterScope, err := loadConfigCenterClusterScope(ctx, tenantID, in.ClusterId)
	if err != nil {
		return 0, err
	}
	if in.Status == 0 {
		in.Status = 1
	}
	data := do.ConfigNamespace{
		AppId: clusterScope.AppId, ClusterId: in.ClusterId, Name: name, Format: format,
		IsPublic: in.IsPublic, Status: in.Status, Remark: strings.TrimSpace(in.Remark), UpdatedBy: userID,
	}
	if in.Id > 0 {
		var current struct {
			AppId     int64  `json:"app_id"`
			ClusterId int64  `json:"cluster_id"`
			Name      string `json:"name"`
			Format    string `json:"format"`
			IsPublic  bool   `json:"is_public"`
			Status    int    `json:"status"`
		}
		if err = dao.ConfigNamespace.Ctx(ctx).TX(tx).Fields("app_id,cluster_id,name,format,is_public,status").Where(do.ConfigNamespace{TenantId: tenantID, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.AppId == 0 {
			return 0, configCenterError("config_center.namespace_not_found")
		}
		if current.AppId != clusterScope.AppId || current.ClusterId != in.ClusterId || current.Name != name || current.Format != format {
			return 0, configCenterError("config_center.namespace_immutable")
		}
		if err = requireSecretReadToShareTx(ctx, tx, tenantID, in.Id, namespaceSharedVisible(current.IsPublic, current.Status),
			namespaceSharedVisible(in.IsPublic, in.Status), publishSecretDeniedKey); err != nil {
			return 0, err
		}
		_, err = dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{TenantId: tenantID, Id: in.Id}).Data(data).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("config_center.namespace_exists")
		}
		return in.Id, err
	}
	id := snowflake.GenID()
	data.Id = id
	data.TenantId = tenantID
	data.DraftVersion = 0
	data.CreatedBy = userID
	_, err = dao.ConfigNamespace.Ctx(ctx).TX(tx).Data(data).Insert()
	if isUniqueViolation(err) {
		return 0, configCenterError("config_center.namespace_exists")
	}
	return id, err
}

func (s *Service) NamespaceDelete(ctx context.Context, id int64) error {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return s.deleteNamespaceTx(ctx, tx, tenantID, id, userID)
	})
}

func (s *Service) deleteNamespaceTx(ctx context.Context, tx gdb.TX, tenantID string, id, userID int64) error {
	if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "config_namespace", id); err != nil {
		return err
	}
	if err := deleteNamespaceInstancesTx(ctx, tx, tenantID, id); err != nil {
		return err
	}
	root := tx.Model(dao.ConfigNamespace.Table()).Where(do.ConfigNamespace{TenantId: tenantID, Id: id})
	if _, err := root.Data(do.ConfigNamespace{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	_, err := root.Delete()
	return err
}

func (s *Service) NamespaceLinkList(ctx context.Context, targetClusterID int64) ([]model.ConfigCenterNamespaceLinkItem, error) {
	items := make([]model.ConfigCenterNamespaceLinkItem, 0)
	err := dao.ConfigNamespaceLink.Ctx(ctx).As("l").
		InnerJoin("config_namespace n", "n.id = l.source_namespace_id AND n.tenant_id = l.tenant_id AND n.deleted_at IS NULL").
		InnerJoin("config_app a", "a.id = n.app_id AND a.tenant_id = l.tenant_id AND a.deleted_at IS NULL").
		Where("l.tenant_id", tenantIDFromContext(ctx)).
		Where("l.target_cluster_id", targetClusterID).
		Fields("l.id,l.target_cluster_id,l.source_namespace_id,l.namespace_name,l.status,a.app_id AS source_app_id,a.name AS source_app_name,n.name AS source_namespace_name").
		Order("l.namespace_name ASC").Scan(&items)
	return items, err
}

func (s *Service) PublicNamespaceList(ctx context.Context, targetClusterID int64) ([]model.ConfigCenterNamespaceLinkItem, error) {
	tenantID := tenantIDFromContext(ctx)
	target, err := loadConfigCenterClusterScope(ctx, tenantID, targetClusterID)
	if err != nil {
		return nil, err
	}
	items := make([]model.ConfigCenterNamespaceLinkItem, 0)
	query := dao.ConfigNamespace.Ctx(ctx).As("n").
		InnerJoin("config_app a", "a.id = n.app_id AND a.tenant_id = n.tenant_id AND a.deleted_at IS NULL").
		InnerJoin("config_cluster c", "c.id = n.cluster_id AND c.tenant_id = n.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id = c.environment_id AND e.tenant_id = n.tenant_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).
		Where("n.is_public", true).
		Where("n.status", 1).
		Where("e.code", target.EnvironmentCode).
		Where("c.code", target.ClusterCode).
		Where("c.data_center", target.DataCenter).
		WhereNot("n.app_id", target.AppId)
	err = query.Fields("n.id AS source_namespace_id,a.app_id AS source_app_id,a.name AS source_app_name,n.name AS source_namespace_name,n.name AS namespace_name,1 AS status").
		Order("a.name ASC,n.name ASC").Scan(&items)
	return items, err
}

func (s *Service) NamespaceLinkSave(ctx context.Context, in model.ConfigCenterNamespaceLinkSaveInput) (int64, error) {
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigNamespace.Ctx(ctx), in.SourceNamespaceId); err != nil {
			return err
		}
		if err := lockConfigParentTx(ctx, tx, dao.ConfigCluster.Ctx(ctx), in.TargetClusterId); err != nil {
			return err
		}
		found, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{TenantId: tenantIDFromContext(ctx), ClusterId: in.TargetClusterId, Name: strings.TrimSpace(in.NamespaceName)}).Fields("id").Limit(1).One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return configCenterError("config_center.namespace_name_exists")
		}
		var saveErr error
		id, saveErr = s.namespaceLinkSaveLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) namespaceLinkSaveLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterNamespaceLinkSaveInput) (int64, error) {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		alias    = strings.TrimSpace(in.NamespaceName)
	)
	if !namespaceNamePattern.MatchString(alias) {
		return 0, configCenterError("config_center.namespace_alias_invalid")
	}
	target, err := loadConfigCenterClusterScope(ctx, tenantID, in.TargetClusterId)
	if err != nil {
		return 0, err
	}
	var source struct {
		AppId           int64  `json:"app_id"`
		EnvironmentCode string `json:"environment_code"`
		ClusterCode     string `json:"cluster_code"`
		DataCenter      string `json:"data_center"`
	}
	err = dao.ConfigNamespace.Ctx(ctx).TX(tx).As("n").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=n.tenant_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.id", in.SourceNamespaceId).Where("n.is_public", true).Where("n.status", 1).
		Fields("n.app_id,e.code AS environment_code,c.code AS cluster_code,c.data_center").Scan(&source)
	if err != nil && !isConfigCenterNoRows(err) {
		return 0, err
	}
	if source.AppId == 0 {
		return 0, configCenterError("config_center.shared_namespace_unavailable")
	}
	if source.AppId == target.AppId {
		return 0, configCenterError("config_center.link_own_namespace")
	}
	if source.EnvironmentCode != target.EnvironmentCode || source.ClusterCode != target.ClusterCode || source.DataCenter != target.DataCenter {
		return 0, configCenterError("config_center.link_scope_mismatch")
	}
	if in.Status == 0 {
		in.Status = 1
	}
	data := do.ConfigNamespaceLink{
		TargetClusterId: in.TargetClusterId, SourceNamespaceId: in.SourceNamespaceId,
		NamespaceName: alias, Status: in.Status, UpdatedBy: userID,
	}
	if in.Id > 0 {
		var current struct {
			TargetClusterId   int64  `json:"target_cluster_id"`
			SourceNamespaceId int64  `json:"source_namespace_id"`
			NamespaceName     string `json:"namespace_name"`
			Status            int    `json:"status"`
		}
		if err = dao.ConfigNamespaceLink.Ctx(ctx).TX(tx).Fields("target_cluster_id,source_namespace_id,namespace_name,status").Where(do.ConfigNamespaceLink{TenantId: tenantID, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.TargetClusterId == 0 {
			return 0, configCenterError("config_center.link_not_found")
		}
		if current.TargetClusterId != in.TargetClusterId || current.SourceNamespaceId != in.SourceNamespaceId || current.NamespaceName != alias {
			return 0, configCenterError("config_center.link_immutable")
		}
		if err = requireSecretReadToShareTx(ctx, tx, tenantID, in.SourceNamespaceId, current.Status == 1, in.Status == 1, linkSecretDeniedKey); err != nil {
			return 0, err
		}
		_, err = dao.ConfigNamespaceLink.Ctx(ctx).TX(tx).Where(do.ConfigNamespaceLink{TenantId: tenantID, Id: in.Id}).Data(data).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("config_center.link_name_exists")
		}
		return in.Id, err
	}
	if err = requireSecretReadToShareTx(ctx, tx, tenantID, in.SourceNamespaceId, false, in.Status == 1, linkSecretDeniedKey); err != nil {
		return 0, err
	}
	id := snowflake.GenID()
	data.Id = id
	data.TenantId = tenantID
	data.CreatedBy = userID
	_, err = dao.ConfigNamespaceLink.Ctx(ctx).TX(tx).Data(data).Insert()
	if isUniqueViolation(err) {
		return 0, configCenterError("config_center.link_name_exists")
	}
	return id, err
}

type configCenterClusterScope struct {
	AppId           int64  `json:"app_id"`
	EnvironmentCode string `json:"environment_code"`
	ClusterCode     string `json:"cluster_code"`
	DataCenter      string `json:"data_center"`
}

func loadConfigCenterClusterScope(ctx context.Context, tenantID string, clusterID int64) (configCenterClusterScope, error) {
	var scope configCenterClusterScope
	err := dao.ConfigCluster.Ctx(ctx).As("c").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=c.tenant_id AND e.deleted_at IS NULL").
		Where("c.tenant_id", tenantID).Where("c.id", clusterID).
		Fields("e.app_id,e.code AS environment_code,c.code AS cluster_code,c.data_center").Scan(&scope)
	if err != nil && !isConfigCenterNoRows(err) {
		return scope, err
	}
	if scope.AppId == 0 {
		return scope, configCenterError("config_center.target_cluster_not_found")
	}
	return scope, nil
}

func (s *Service) NamespaceLinkDelete(ctx context.Context, id int64) error {
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		count, err := tx.Model(dao.ConfigNamespaceLink.Table()).Where(do.ConfigNamespaceLink{TenantId: tenantID, Id: id}).Count()
		if err != nil {
			return err
		}
		if count == 0 {
			return configCenterError("config_center.link_not_found")
		}
		if err = relations.RestrictDeletedDataChildrenTx(ctx, tx, "config_namespace_link", id); err != nil {
			return err
		}
		if err = deleteLinkedNamespaceInstancesTx(ctx, tx, tenantID, "l.id = ?", id); err != nil {
			return err
		}
		if _, err = tx.Model(dao.ConfigNamespaceLink.Table()).Where(do.ConfigNamespaceLink{TenantId: tenantID, Id: id}).Data(do.ConfigNamespaceLink{DeletedBy: userID}).Update(); err != nil {
			return err
		}
		_, err = tx.Model(dao.ConfigNamespaceLink.Table()).Where(do.ConfigNamespaceLink{TenantId: tenantID, Id: id}).Delete()
		return err
	})
}

func deleteLinkedNamespaceInstancesTx(ctx context.Context, tx gdb.TX, tenantID, condition string, value int64) error {
	var scopes []struct {
		AppId         int64  `json:"app_id"`
		EnvironmentId int64  `json:"environment_id"`
		ClusterCode   string `json:"cluster_code"`
		DataCenter    string `json:"data_center"`
		NamespaceName string `json:"namespace_name"`
	}
	if err := tx.Model(dao.ConfigNamespaceLink.Table()).As("l").
		InnerJoin("config_cluster c", "c.id=l.target_cluster_id AND c.tenant_id=l.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=l.tenant_id AND e.deleted_at IS NULL").
		Where("l.tenant_id", tenantID).Where(condition, value).
		Fields("e.app_id,e.id AS environment_id,c.code AS cluster_code,c.data_center,l.namespace_name").Scan(&scopes); err != nil {
		return err
	}
	for _, scope := range scopes {
		if _, err := tx.Model(dao.ConfigInstance.Table()).
			Where("tenant_id", tenantID).Where("app_id", scope.AppId).Where("environment_id", scope.EnvironmentId).
			Where("cluster_name", scope.ClusterCode).Where("data_center", scope.DataCenter).Where("namespace_name", scope.NamespaceName).Delete(); err != nil {
			return err
		}
	}
	return nil
}
