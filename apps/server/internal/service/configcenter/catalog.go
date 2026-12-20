package configcenter

import (
	"context"
	"strings"
	"vogo/internal/library/inputerror"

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

func (s *Service) AppCreate(ctx context.Context, in model.ConfigCenterAppCreateInput) (int64, error) {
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

func (s *Service) AppUpdate(ctx context.Context, in model.ConfigCenterAppUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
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

func (s *Service) EnvironmentCreate(ctx context.Context, in model.ConfigCenterEnvironmentCreateInput) (int64, error) {
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigApp.Ctx(ctx), in.AppId); err != nil {
			return err
		}
		var saveErr error
		id, saveErr = s.environmentCreateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) EnvironmentUpdate(ctx context.Context, in model.ConfigCenterEnvironmentUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigApp.Ctx(ctx), in.AppId); err != nil {
			return err
		}
		var saveErr error
		id, saveErr = s.environmentUpdateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) environmentCreateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterEnvironmentCreateInput) (int64, error) {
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

func (s *Service) environmentUpdateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterEnvironmentUpdateInput) (int64, error) {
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

func (s *Service) ClusterCreate(ctx context.Context, in model.ConfigCenterClusterCreateInput) (int64, error) {
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigEnvironment.Ctx(ctx), in.EnvironmentId); err != nil {
			return err
		}
		var saveErr error
		id, saveErr = s.clusterCreateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) ClusterUpdate(ctx context.Context, in model.ConfigCenterClusterUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	var id int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigEnvironment.Ctx(ctx), in.EnvironmentId); err != nil {
			return err
		}
		var saveErr error
		id, saveErr = s.clusterUpdateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) clusterCreateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterClusterCreateInput) (int64, error) {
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

func (s *Service) clusterUpdateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterClusterUpdateInput) (int64, error) {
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
