package configcenter

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
	"vogo/utility"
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
		Data(newDefaultConfigNamespaceData(utility.GenID(), tenantID, appID, clusterID, userID)).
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
			query = query.Where("app_id ILIKE ? OR name ILIKE ? OR owner ILIKE ?", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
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
		Order("created_at DESC, id DESC").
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
		return 0, configCenterError("租户上下文不能为空")
	}
	if !appCodePattern.MatchString(appCode) {
		return 0, configCenterError("应用编码需为 2-64 位字母、数字、点、下划线或连字符")
	}
	if name == "" {
		return 0, configCenterError("应用名称不能为空")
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
			return 0, configCenterError("配置应用不存在")
		}
		if current.AppId != appCode {
			return 0, configCenterError("应用编码创建后不能修改")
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

	appID := utility.GenID()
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
				return configCenterError("应用编码已存在")
			}
			return err
		}
		for _, preset := range defaultConfigEnvironments {
			environmentID := utility.GenID()
			clusterID := utility.GenID()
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
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var environmentRows []configCenterIDRow
			if err := tx.Model(dao.ConfigEnvironment.Table()).
				Fields("id").
				Where(do.ConfigEnvironment{TenantId: tenantID, AppId: id}).
				Scan(&environmentRows); err != nil {
				return err
			}
			for _, environmentID := range configCenterRowIDs(environmentRows) {
				if err := s.deleteEnvironmentTx(ctx, tx, tenantID, environmentID, userID); err != nil {
					return err
				}
			}
			if _, err := tx.Model(dao.ConfigInstance.Table()).Where("tenant_id", tenantID).Where("app_id", id).Delete(); err != nil {
				return err
			}
			if _, err := tx.Model(dao.ConfigAccessKeyLocator.Table()).
				Where(do.ConfigAccessKeyLocator{TenantId: tenantID, AppId: id}).Delete(); err != nil {
				return err
			}
			if _, err := tx.Model(dao.ConfigAccessKey.Table()).
				Where(do.ConfigAccessKey{TenantId: tenantID, AppId: id}).
				Data(do.ConfigAccessKey{Status: 2, DeletedBy: userID}).Update(); err != nil {
				return err
			}
			if _, err := tx.Model(dao.ConfigAccessKey.Table()).
				Where(do.ConfigAccessKey{TenantId: tenantID, AppId: id}).Delete(); err != nil {
				return err
			}
			result, err := tx.Model(dao.ConfigApp.Table()).
				Where(do.ConfigApp{TenantId: tenantID, Id: id}).
				Data(do.ConfigApp{DeletedBy: userID}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				return configCenterError("配置应用不存在")
			}
			if _, err = tx.Model(dao.ConfigApp.Table()).Where(do.ConfigApp{TenantId: tenantID, Id: id}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) AppStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return configCenterError("配置应用状态无效")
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
		return configCenterError("部分配置应用不存在")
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
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		code     = strings.ToUpper(strings.TrimSpace(in.Code))
	)
	if !environmentPattern.MatchString(code) {
		return 0, configCenterError("环境编码需为 2-32 位大写字母、数字、下划线或连字符")
	}
	if strings.TrimSpace(in.Name) == "" {
		return 0, configCenterError("环境名称不能为空")
	}
	appCount, err := dao.ConfigApp.Ctx(ctx).Where(do.ConfigApp{TenantId: tenantID, Id: in.AppId}).Count()
	if err != nil {
		return 0, err
	}
	if appCount == 0 {
		return 0, configCenterError("配置应用不存在")
	}
	if in.Status == 0 {
		in.Status = 1
	}
	if in.Id > 0 {
		var current struct {
			AppId int64  `json:"app_id"`
			Code  string `json:"code"`
		}
		if err = dao.ConfigEnvironment.Ctx(ctx).Fields("app_id,code").Where(do.ConfigEnvironment{TenantId: tenantID, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.AppId == 0 {
			return 0, configCenterError("应用环境不存在")
		}
		if current.AppId != in.AppId || current.Code != code {
			return 0, configCenterError("环境所属应用和环境编码创建后不能修改")
		}
		_, err = dao.ConfigEnvironment.Ctx(ctx).
			Where(do.ConfigEnvironment{TenantId: tenantID, Id: in.Id}).
			Data(do.ConfigEnvironment{Code: code, Name: strings.TrimSpace(in.Name), RequireApproval: in.RequireApproval, Status: in.Status, Sort: in.Sort, UpdatedBy: userID}).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("环境编码已存在")
		}
		return in.Id, err
	}

	environmentID := utility.GenID()
	clusterID := utility.GenID()
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Model(dao.ConfigEnvironment.Table()).Data(do.ConfigEnvironment{
			Id: environmentID, TenantId: tenantID, AppId: in.AppId, Code: code,
			Name: strings.TrimSpace(in.Name), RequireApproval: in.RequireApproval,
			Status: in.Status, Sort: in.Sort, CreatedBy: userID, UpdatedBy: userID,
		}).Insert(); err != nil {
			if isUniqueViolation(err) {
				return configCenterError("环境编码已存在")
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
	count, err := tx.Model(dao.ConfigEnvironment.Table()).Where(do.ConfigEnvironment{TenantId: tenantID, Id: id}).Count()
	if err != nil {
		return err
	}
	if count == 0 {
		return configCenterError("应用环境不存在")
	}
	var clusterRows []configCenterIDRow
	if err := tx.Model(dao.ConfigCluster.Table()).Fields("id").Where(do.ConfigCluster{TenantId: tenantID, EnvironmentId: id}).Scan(&clusterRows); err != nil {
		return err
	}
	for _, clusterID := range configCenterRowIDs(clusterRows) {
		if err := s.deleteClusterTx(ctx, tx, tenantID, clusterID, userID); err != nil {
			return err
		}
	}
	if _, err := tx.Model(dao.ConfigInstance.Table()).Where("tenant_id", tenantID).Where("environment_id", id).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigAccessKeyLocator.Table()).Where(do.ConfigAccessKeyLocator{TenantId: tenantID, EnvironmentId: id}).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigAccessKey.Table()).Where(do.ConfigAccessKey{TenantId: tenantID, EnvironmentId: id}).Data(do.ConfigAccessKey{Status: 2, DeletedBy: userID}).Update(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigAccessKey.Table()).Where(do.ConfigAccessKey{TenantId: tenantID, EnvironmentId: id}).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigEnvironment.Table()).Where(do.ConfigEnvironment{TenantId: tenantID, Id: id}).Data(do.ConfigEnvironment{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	_, err = tx.Model(dao.ConfigEnvironment.Table()).Where(do.ConfigEnvironment{TenantId: tenantID, Id: id}).Delete()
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
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		code     = strings.TrimSpace(in.Code)
	)
	if !clusterPattern.MatchString(code) {
		return 0, configCenterError("集群编码格式无效")
	}
	if strings.TrimSpace(in.Name) == "" {
		return 0, configCenterError("集群名称不能为空")
	}
	var environment struct {
		AppId int64 `json:"app_id"`
	}
	if err := dao.ConfigEnvironment.Ctx(ctx).
		Fields("app_id").
		Where(do.ConfigEnvironment{TenantId: tenantID, Id: in.EnvironmentId}).
		Scan(&environment); err != nil && !isConfigCenterNoRows(err) {
		return 0, err
	}
	if environment.AppId == 0 {
		return 0, configCenterError("应用环境不存在")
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
		if err := dao.ConfigCluster.Ctx(ctx).Fields("environment_id,code,data_center").Where(do.ConfigCluster{TenantId: tenantID, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.EnvironmentId == 0 {
			return 0, configCenterError("环境集群不存在")
		}
		if current.EnvironmentId != in.EnvironmentId || current.Code != code || current.DataCenter != strings.TrimSpace(in.DataCenter) {
			return 0, configCenterError("集群所属环境、集群编码和数据中心创建后不能修改")
		}
		_, err := dao.ConfigCluster.Ctx(ctx).Where(do.ConfigCluster{TenantId: tenantID, Id: in.Id}).Data(data).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("同环境和数据中心下的集群编码已存在")
		}
		return in.Id, err
	}
	id := utility.GenID()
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
		return 0, configCenterError("同环境和数据中心下的集群编码已存在")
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
	count, err := tx.Model(dao.ConfigCluster.Table()).Where(do.ConfigCluster{TenantId: tenantID, Id: id}).Count()
	if err != nil {
		return err
	}
	if count == 0 {
		return configCenterError("环境集群不存在")
	}
	var namespaceRows []configCenterIDRow
	if err := tx.Model(dao.ConfigNamespace.Table()).Fields("id").Where(do.ConfigNamespace{TenantId: tenantID, ClusterId: id}).Scan(&namespaceRows); err != nil {
		return err
	}
	for _, namespaceID := range configCenterRowIDs(namespaceRows) {
		if err := s.deleteNamespaceTx(ctx, tx, tenantID, namespaceID, userID); err != nil {
			return err
		}
	}
	if err := deleteLinkedNamespaceInstancesTx(ctx, tx, tenantID, configCenterNamespaceLinkTargetCondition, id); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigNamespaceLink.Table()).Where(do.ConfigNamespaceLink{TenantId: tenantID, TargetClusterId: id}).Data(do.ConfigNamespaceLink{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigNamespaceLink.Table()).Where(do.ConfigNamespaceLink{TenantId: tenantID, TargetClusterId: id}).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigCluster.Table()).Where(do.ConfigCluster{TenantId: tenantID, Id: id}).Data(do.ConfigCluster{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	_, err = tx.Model(dao.ConfigCluster.Table()).Where(do.ConfigCluster{TenantId: tenantID, Id: id}).Delete()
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
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		name     = strings.TrimSpace(in.Name)
		format   = strings.ToLower(strings.TrimSpace(in.Format))
	)
	if !namespaceNamePattern.MatchString(name) {
		return 0, configCenterError("命名空间格式无效")
	}
	switch format {
	case "properties", "json", "yaml", "yml", "xml", "text":
	default:
		return 0, configCenterError("命名空间格式仅支持 properties、json、yaml、yml、xml、text")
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
		}
		if err = dao.ConfigNamespace.Ctx(ctx).Fields("app_id,cluster_id,name,format").Where(do.ConfigNamespace{TenantId: tenantID, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.AppId == 0 {
			return 0, configCenterError("命名空间不存在")
		}
		if current.AppId != clusterScope.AppId || current.ClusterId != in.ClusterId || current.Name != name || current.Format != format {
			return 0, configCenterError("命名空间所属应用、集群、名称和格式创建后不能修改")
		}
		_, err = dao.ConfigNamespace.Ctx(ctx).Where(do.ConfigNamespace{TenantId: tenantID, Id: in.Id}).Data(data).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("该集群下命名空间已存在")
		}
		return in.Id, err
	}
	id := utility.GenID()
	data.Id = id
	data.TenantId = tenantID
	data.DraftVersion = 0
	data.CreatedBy = userID
	_, err = dao.ConfigNamespace.Ctx(ctx).Data(data).Insert()
	if isUniqueViolation(err) {
		return 0, configCenterError("该集群下命名空间已存在")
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
	var scope struct {
		AppId         int64  `json:"app_id"`
		EnvironmentId int64  `json:"environment_id"`
		ClusterCode   string `json:"cluster_code"`
		DataCenter    string `json:"data_center"`
		NamespaceName string `json:"namespace_name"`
	}
	if err := tx.Model(dao.ConfigNamespace.Table()).As("n").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=n.tenant_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.id", id).
		Fields("n.app_id,e.id AS environment_id,c.code AS cluster_code,c.data_center,n.name AS namespace_name").Scan(&scope); err != nil && !isConfigCenterNoRows(err) {
		return err
	}
	if scope.AppId == 0 {
		return configCenterError("命名空间不存在")
	}
	if _, err := tx.Model(dao.ConfigInstance.Table()).
		Where("tenant_id", tenantID).Where("app_id", scope.AppId).Where("environment_id", scope.EnvironmentId).
		Where("cluster_name", scope.ClusterCode).Where("data_center", scope.DataCenter).Where("namespace_name", scope.NamespaceName).Delete(); err != nil {
		return err
	}
	if err := deleteLinkedNamespaceInstancesTx(ctx, tx, tenantID, configCenterNamespaceLinkSourceCondition, id); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigReleaseMessage.Table()).Where(do.ConfigReleaseMessage{TenantId: tenantID, NamespaceId: id}).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigRelease.Table()).Where(do.ConfigRelease{TenantId: tenantID, NamespaceId: id}).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: id}).Data(do.ConfigItem{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: id}).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigNamespaceLink.Table()).Where(do.ConfigNamespaceLink{TenantId: tenantID, SourceNamespaceId: id}).Data(do.ConfigNamespaceLink{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigNamespaceLink.Table()).Where(do.ConfigNamespaceLink{TenantId: tenantID, SourceNamespaceId: id}).Delete(); err != nil {
		return err
	}
	if _, err := tx.Model(dao.ConfigNamespace.Table()).Where(do.ConfigNamespace{TenantId: tenantID, Id: id}).Data(do.ConfigNamespace{DeletedBy: userID}).Update(); err != nil {
		return err
	}
	_, err := tx.Model(dao.ConfigNamespace.Table()).Where(do.ConfigNamespace{TenantId: tenantID, Id: id}).Delete()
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
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		alias    = strings.TrimSpace(in.NamespaceName)
	)
	if !namespaceNamePattern.MatchString(alias) {
		return 0, configCenterError("共享命名空间别名格式无效")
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
	err = dao.ConfigNamespace.Ctx(ctx).As("n").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=n.tenant_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.id", in.SourceNamespaceId).Where("n.is_public", true).Where("n.status", 1).
		Fields("n.app_id,e.code AS environment_code,c.code AS cluster_code,c.data_center").Scan(&source)
	if err != nil && !isConfigCenterNoRows(err) {
		return 0, err
	}
	if source.AppId == 0 {
		return 0, configCenterError("共享命名空间不存在或未公开")
	}
	if source.AppId == target.AppId {
		return 0, configCenterError("不能关联当前应用自己的命名空间")
	}
	if source.EnvironmentCode != target.EnvironmentCode || source.ClusterCode != target.ClusterCode || source.DataCenter != target.DataCenter {
		return 0, configCenterError("共享命名空间必须与目标使用相同的环境、集群和数据中心")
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
		}
		if err = dao.ConfigNamespaceLink.Ctx(ctx).Fields("target_cluster_id,source_namespace_id,namespace_name").Where(do.ConfigNamespaceLink{TenantId: tenantID, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.TargetClusterId == 0 {
			return 0, configCenterError("共享命名空间关联不存在")
		}
		if current.TargetClusterId != in.TargetClusterId || current.SourceNamespaceId != in.SourceNamespaceId || current.NamespaceName != alias {
			return 0, configCenterError("共享命名空间关联标识创建后不能修改")
		}
		_, err = dao.ConfigNamespaceLink.Ctx(ctx).Where(do.ConfigNamespaceLink{TenantId: tenantID, Id: in.Id}).Data(data).Update()
		if isUniqueViolation(err) {
			return 0, configCenterError("该集群已关联同名共享命名空间")
		}
		return in.Id, err
	}
	id := utility.GenID()
	data.Id = id
	data.TenantId = tenantID
	data.CreatedBy = userID
	_, err = dao.ConfigNamespaceLink.Ctx(ctx).Data(data).Insert()
	if isUniqueViolation(err) {
		return 0, configCenterError("该集群已关联同名共享命名空间")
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
		return scope, configCenterError("目标集群不存在")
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
			return configCenterError("共享命名空间关联不存在")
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
