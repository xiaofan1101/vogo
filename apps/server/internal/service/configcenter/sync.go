package configcenter

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

type configCenterNamespaceSyncScope struct {
	AppId           int64  `json:"app_id"`
	EnvironmentId   int64  `json:"environment_id"`
	EnvironmentCode string `json:"environment_code"`
	EnvironmentName string `json:"environment_name"`
	ClusterId       int64  `json:"cluster_id"`
	ClusterCode     string `json:"cluster_code"`
	ClusterName     string `json:"cluster_name"`
	DataCenter      string `json:"data_center"`
	NamespaceId     int64  `json:"namespace_id"`
	NamespaceName   string `json:"namespace_name"`
	NamespaceFormat string `json:"namespace_format"`
	NamespaceRemark string `json:"namespace_remark"`
}

type configCenterSyncItem struct {
	Id        int64  `json:"id"`
	Key       string `json:"key"`
	Value     string `json:"value"`
	ValueType string `json:"value_type"`
	IsSecret  bool   `json:"is_secret"`
	Status    int    `json:"status"`
	Remark    string `json:"remark"`
}

func (s *Service) ItemSyncTargetList(ctx context.Context, sourceNamespaceID int64) ([]model.ConfigCenterItemSyncTarget, error) {
	tenantID := tenantIDFromContext(ctx)
	if tenantID == "" {
		return nil, configCenterError("config_center.tenant_context_required")
	}
	source, err := loadConfigCenterNamespaceSyncScope(dao.ConfigNamespace.Ctx(ctx), tenantID, sourceNamespaceID)
	if err != nil {
		return nil, err
	}

	var environments []model.ConfigCenterEnvironmentItem
	if err = dao.ConfigEnvironment.Ctx(ctx).
		Where(do.ConfigEnvironment{TenantId: tenantID, AppId: source.AppId}).
		WhereNot("id", source.EnvironmentId).
		Fields("id,app_id,code,name,require_approval,status,sort").
		Order("sort ASC,id ASC").Scan(&environments); err != nil {
		return nil, err
	}

	targets := make([]model.ConfigCenterItemSyncTarget, 0, len(environments))
	for _, environment := range environments {
		target := model.ConfigCenterItemSyncTarget{
			EnvironmentId: environment.Id, EnvironmentCode: environment.Code, EnvironmentName: environment.Name,
			ClusterCode: source.ClusterCode, DataCenter: source.DataCenter,
		}
		var cluster entity.ConfigCluster
		if err = dao.ConfigCluster.Ctx(ctx).
			Where(do.ConfigCluster{
				TenantId: tenantID, EnvironmentId: environment.Id,
				Code: source.ClusterCode, DataCenter: source.DataCenter,
			}).Scan(&cluster); err != nil && !isConfigCenterNoRows(err) {
			return nil, err
		}
		if cluster.Id == 0 {
			target.UnavailableReason = i18n.T(ctx, "config_center.sync_target_cluster_missing", nil)
			targets = append(targets, target)
			continue
		}
		target.ClusterId = cluster.Id
		target.ClusterName = cluster.Name

		var namespace entity.ConfigNamespace
		if err = dao.ConfigNamespace.Ctx(ctx).
			Where(do.ConfigNamespace{TenantId: tenantID, ClusterId: cluster.Id, Name: source.NamespaceName}).
			Scan(&namespace); err != nil && !isConfigCenterNoRows(err) {
			return nil, err
		}
		if namespace.Id > 0 {
			target.NamespaceId = namespace.Id
			target.NamespaceExists = true
			if namespace.Format != source.NamespaceFormat {
				target.UnavailableReason = i18n.T(ctx, "config_center.sync_target_format_mismatch", nil)
				targets = append(targets, target)
				continue
			}
		}
		target.Available = true
		targets = append(targets, target)
	}
	return targets, nil
}

func (s *Service) ItemSync(ctx context.Context, in model.ConfigCenterItemSyncInput) (*model.ConfigCenterItemSyncOutput, error) {
	in.Strategy = strings.ToLower(strings.TrimSpace(in.Strategy))
	if err := validateConfigCenterSyncStrategy(in.Strategy); err != nil {
		return nil, err
	}
	targetClusterIDs, err := normalizeConfigCenterSyncIDs(in.TargetClusterIds)
	if err != nil {
		return nil, err
	}
	if len(targetClusterIDs) == 0 {
		return nil, configCenterError("config_center.sync_target_required")
	}
	itemIDs, err := normalizeConfigCenterSyncIDs(in.ItemIds)
	if err != nil {
		return nil, err
	}

	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
		output   = &model.ConfigCenterItemSyncOutput{}
	)
	if tenantID == "" {
		return nil, configCenterError("config_center.tenant_context_required")
	}
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		ctx, err = configFieldContext(ctx)
		if err != nil {
			return err
		}
		if err := ensureConfigItemFieldsVisible(ctx, configItemImportFields); err != nil {
			return err
		}
		source, loadErr := loadConfigCenterNamespaceSyncScope(tx.Model(dao.ConfigNamespace.Table()), tenantID, in.SourceNamespaceId)
		if loadErr != nil {
			return loadErr
		}
		sourceItems, loadErr := loadConfigCenterSyncItems(tx, tenantID, source.NamespaceId, itemIDs)
		if loadErr != nil {
			return loadErr
		}
		if len(sourceItems) == 0 {
			return configCenterError("config_center.sync_no_items")
		}
		if len(itemIDs) > 0 && len(sourceItems) != len(itemIDs) {
			return configCenterError("config_center.sync_items_partially_not_found")
		}
		if configCenterSyncItemsHoldSecret(sourceItems) {
			if err := requireConfigSecretRead(ctx, syncSecretDeniedKey); err != nil {
				return err
			}
		}

		for _, targetClusterID := range targetClusterIDs {
			target, targetErr := loadConfigCenterClusterSyncScope(tx.Model(dao.ConfigCluster.Table()), tenantID, targetClusterID)
			if targetErr != nil {
				return targetErr
			}
			if targetErr = validateConfigCenterSyncTarget(source, target); targetErr != nil {
				return targetErr
			}
			targetNamespaceID, targetErr := ensureConfigCenterSyncNamespace(ctx, tx, tenantID, userID, source, target)
			if targetErr != nil {
				return targetErr
			}
			changed, targetErr := syncConfigCenterItemsToNamespace(ctx, tx, tenantID, userID, targetNamespaceID, sourceItems, in.Strategy)
			if targetErr != nil {
				return targetErr
			}
			if changed > 0 {
				if targetErr = bumpNamespaceDraftVersion(tx, tenantID, targetNamespaceID, userID); targetErr != nil {
					return targetErr
				}
			}
			output.ChangedCount += changed
		}
		output.TargetCount = len(targetClusterIDs)
		return nil
	})
	return output, err
}

func loadConfigCenterNamespaceSyncScope(query *gdb.Model, tenantID string, namespaceID int64) (configCenterNamespaceSyncScope, error) {
	var scope configCenterNamespaceSyncScope
	err := query.As("n").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=n.tenant_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.id", namespaceID).Where("n.deleted_at IS NULL").
		Fields("n.app_id,n.id AS namespace_id,n.name AS namespace_name,n.format AS namespace_format,n.remark AS namespace_remark,e.id AS environment_id,e.code AS environment_code,e.name AS environment_name,c.id AS cluster_id,c.code AS cluster_code,c.name AS cluster_name,c.data_center").
		Scan(&scope)
	if err != nil && !isConfigCenterNoRows(err) {
		return scope, err
	}
	if scope.NamespaceId == 0 {
		return scope, configCenterError("config_center.source_namespace_not_found")
	}
	return scope, nil
}

func loadConfigCenterClusterSyncScope(query *gdb.Model, tenantID string, clusterID int64) (configCenterNamespaceSyncScope, error) {
	var scope configCenterNamespaceSyncScope
	err := query.As("c").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=c.tenant_id AND e.deleted_at IS NULL").
		Where("c.tenant_id", tenantID).Where("c.id", clusterID).Where("c.deleted_at IS NULL").
		Fields("e.app_id,e.id AS environment_id,e.code AS environment_code,e.name AS environment_name,c.id AS cluster_id,c.code AS cluster_code,c.name AS cluster_name,c.data_center").
		Scan(&scope)
	if err != nil && !isConfigCenterNoRows(err) {
		return scope, err
	}
	if scope.ClusterId == 0 {
		return scope, configCenterError("config_center.target_cluster_not_found")
	}
	return scope, nil
}

func loadConfigCenterSyncItems(tx gdb.TX, tenantID string, namespaceID int64, itemIDs []int64) ([]configCenterSyncItem, error) {
	items := make([]configCenterSyncItem, 0)
	query := tx.Model(dao.ConfigItem.Table()).
		Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID}).
		Where("deleted_at IS NULL")
	if len(itemIDs) > 0 {
		query = query.WhereIn("id", itemIDs)
	}
	err := query.Fields("id,key,value,value_type,is_secret,status,remark").Order("key ASC,id ASC").Scan(&items)
	return items, err
}

func ensureConfigCenterSyncNamespace(ctx context.Context, tx gdb.TX, tenantID string, userID int64, source, target configCenterNamespaceSyncScope) (int64, error) {
	var namespace entity.ConfigNamespace
	if err := tx.Model(dao.ConfigNamespace.Table()).
		Where(do.ConfigNamespace{TenantId: tenantID, ClusterId: target.ClusterId, Name: source.NamespaceName}).
		Where("deleted_at IS NULL").Scan(&namespace); err != nil && !isConfigCenterNoRows(err) {
		return 0, err
	}
	if namespace.Id > 0 {
		if namespace.Format != source.NamespaceFormat {
			return 0, configCenterError("config_center.sync_target_format_mismatch")
		}
		return namespace.Id, nil
	}

	// 目标环境没有这个命名空间时由同步新建：和手动新建一样要有「管理命名空间」权限，
	// 也不能和目标集群里已关联的共享命名空间重名（先锁集群，与新建关联互斥）。
	canManage, err := systemaccess.UserHasAnyAccessCodeTx(ctx, tx, tenantID, userID, []string{configNamespaceManagePermission})
	if err != nil {
		return 0, err
	}
	if !canManage {
		return 0, inputerror.New(consts.CodeNoPermission, "config_center.sync_namespace_create_forbidden")
	}
	for _, field := range []string{"name", "format", "remark"} {
		if !fieldpolicy.CanEdit(ctx, "config-center:namespace", field) {
			return 0, fieldpolicy.Denied()
		}
	}
	if err := lockConfigParentTx(ctx, tx, dao.ConfigCluster.Ctx(ctx), target.ClusterId); err != nil {
		return 0, err
	}
	linked, err := tx.Model(dao.ConfigNamespaceLink.Table()).
		Where(do.ConfigNamespaceLink{TenantId: tenantID, TargetClusterId: target.ClusterId, NamespaceName: source.NamespaceName}).
		Fields("id").Limit(1).One()
	if err != nil {
		return 0, err
	}
	if !linked.IsEmpty() {
		return 0, configCenterError("config_center.shared_namespace_name_exists")
	}
	namespaceID := snowflake.GenID()
	_, err = tx.Model(dao.ConfigNamespace.Table()).Data(do.ConfigNamespace{
		Id: namespaceID, TenantId: tenantID, AppId: source.AppId, ClusterId: target.ClusterId,
		Name: source.NamespaceName, Format: source.NamespaceFormat, IsPublic: false,
		DraftVersion: int64(0), Status: 1, Remark: source.NamespaceRemark,
		CreatedBy: userID, UpdatedBy: userID,
	}).Insert()
	if isUniqueViolation(err) {
		return 0, configCenterError("config_center.sync_target_namespace_exists")
	}
	return namespaceID, err
}

func syncConfigCenterItemsToNamespace(ctx context.Context, tx gdb.TX, tenantID string, userID, namespaceID int64, sourceItems []configCenterSyncItem, strategy string) (int, error) {
	// 先锁定目标命名空间，条数检查和随后的写入不会与该命名空间的其他写入交错。
	if err := lockConfigParentTx(ctx, tx, dao.ConfigNamespace.Ctx(ctx), namespaceID); err != nil {
		return 0, err
	}
	existingItems, err := loadConfigCenterSyncItems(tx, tenantID, namespaceID, nil)
	if err != nil {
		return 0, err
	}
	existingByKey := make(map[string]configCenterSyncItem, len(existingItems))
	for _, item := range existingItems {
		existingByKey[item.Key] = item
	}
	added := 0
	for _, source := range sourceItems {
		if _, exists := existingByKey[source.Key]; !exists {
			added++
		}
	}
	if err := ensureNamespaceItemCapacityTx(ctx, tx, tenantID, namespaceID, added); err != nil {
		return 0, err
	}

	changed := 0
	for _, source := range sourceItems {
		target, exists := existingByKey[source.Key]
		if exists && strategy == "ignore" {
			continue
		}
		if err := validateConfigItemFieldChange(ctx, configItemImportFields, source, target); err != nil {
			return 0, err
		}
		data := do.ConfigItem{
			Key: source.Key, Value: source.Value, ValueType: source.ValueType, IsSecret: source.IsSecret,
			Status: source.Status, Remark: source.Remark, UpdatedBy: userID,
		}
		if exists {
			if !configCenterSyncItemNeedsUpdate(source, target) {
				continue
			}
			if _, err = tx.Model(dao.ConfigItem.Table()).
				Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID, Id: target.Id}).
				Data(data).Update(); err != nil {
				return 0, err
			}
		} else {
			data.Id = snowflake.GenID()
			data.TenantId = tenantID
			data.NamespaceId = namespaceID
			data.CreatedBy = userID
			if _, err = tx.Model(dao.ConfigItem.Table()).Data(data).Insert(); err != nil {
				if isUniqueViolation(err) {
					return 0, configCenterError("config_center.sync_target_key_exists")
				}
				return 0, err
			}
		}
		changed++
	}
	if changed > 0 {
		if err := ensureNamespaceItemBytesTx(ctx, tx, tenantID, namespaceID, 0); err != nil {
			return 0, err
		}
	}
	return changed, nil
}

func normalizeConfigCenterSyncIDs(ids []int64) ([]int64, error) {
	result := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, configCenterError("config_center.sync_ids_invalid")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}

func validateConfigCenterSyncTarget(source, target configCenterNamespaceSyncScope) error {
	switch {
	case source.AppId != target.AppId:
		return configCenterError("config_center.sync_cross_app")
	case source.EnvironmentId == target.EnvironmentId:
		return configCenterError("config_center.sync_to_source")
	case source.ClusterCode != target.ClusterCode || source.DataCenter != target.DataCenter:
		return configCenterError("config_center.sync_target_cluster_required")
	default:
		return nil
	}
}

func configCenterSyncItemNeedsUpdate(source, target configCenterSyncItem) bool {
	return source.Key != target.Key || source.Value != target.Value || source.ValueType != target.ValueType ||
		source.IsSecret != target.IsSecret || source.Status != target.Status ||
		source.Remark != target.Remark
}

func validateConfigCenterSyncStrategy(strategy string) error {
	strategy = strings.ToLower(strings.TrimSpace(strategy))
	if strategy != "cover" && strategy != "ignore" {
		return configCenterError("config_center.sync_strategy_invalid")
	}
	return nil
}

func isConfigCenterNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
