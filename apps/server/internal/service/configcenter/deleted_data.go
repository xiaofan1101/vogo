package configcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	recycleservice "vogo/internal/service/system/recycle"
)

func init() {
	for _, table := range []string{"config_app", "config_environment", "config_cluster", "config_namespace", "config_namespace_link", "config_item"} {
		table := table
		recycleservice.RegisterDeletedRestoreHook(table, func(ctx context.Context, tx gdb.TX, row gdb.Record) error {
			return prepareConfigRestorationTx(ctx, tx, table, row)
		})
	}
}

func lockConfigParentTx(ctx context.Context, tx gdb.TX, query *gdb.Model, id int64) error {
	row, err := query.TX(tx).Where("tenant_id", tenantIDFromContext(ctx)).Where("id", id).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return configCenterError("config_center.restore_parent_missing")
	}
	return nil
}

// Recovery changes the workspace only. Published releases and delivery
// messages are never recreated, replayed or modified by this operation.
func prepareConfigRestorationTx(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	tenantID := tenantIDFromContext(ctx)
	switch table {
	case "config_item":
		parent, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{TenantId: tenantID, Id: row["namespace_id"].Int64()}).Fields("id,format").LockUpdate().One()
		if err != nil {
			return err
		}
		if parent.IsEmpty() {
			return configCenterError("config_center.restore_namespace_missing")
		}
		value := row["value"].String()
		if row["is_secret"].Bool() {
			value, err = decryptConfigCenterValue(ctx, tenantID, row["key"].String(), value)
			if err != nil {
				return configCenterError("config_center.restore_secret_undecryptable")
			}
		}
		if err := validateItemForNamespace(parent["format"].String(), row["key"].String(), row["value_type"].String(), value, row["is_secret"].Bool(), false); err != nil {
			return err
		}
		// 恢复的配置项回到草稿，与新增一样受命名空间条数和字节上限约束；命名空间已在上面锁定。
		if err := ensureNamespaceItemCapacityTx(ctx, tx, tenantID, parent["id"].Int64(), 1); err != nil {
			return err
		}
		restoredBytes, err := deletedConfigItemBytesTx(ctx, tx, tenantID, row["id"].Int64())
		if err != nil {
			return err
		}
		if err := ensureNamespaceItemBytesTx(ctx, tx, tenantID, parent["id"].Int64(), restoredBytes); err != nil {
			return err
		}
		return bumpNamespaceDraftVersion(tx, tenantID, parent["id"].Int64(), userIDFromContext(ctx))
	case "config_namespace":
		scope, err := dao.ConfigCluster.Ctx(ctx).TX(tx).As("c").InnerJoin("config_environment e", "e.tenant_id=c.tenant_id AND e.id=c.environment_id AND e.deleted_at IS NULL").
			Where("c.tenant_id", tenantID).Where("c.id", row["cluster_id"].Int64()).Fields("e.app_id").One()
		if err != nil {
			return err
		}
		if scope.IsEmpty() || scope["app_id"].Int64() != row["app_id"].Int64() {
			return configCenterError("config_center.restore_namespace_scope_mismatch")
		}
		count, err := dao.ConfigNamespaceLink.Ctx(ctx).TX(tx).Where(do.ConfigNamespaceLink{TenantId: tenantID, TargetClusterId: row["cluster_id"].Int64(), NamespaceName: row["name"].String()}).Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return configCenterError("config_center.restore_namespace_name_taken")
		}
	case "config_namespace_link":
		source, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{TenantId: tenantID, Id: row["source_namespace_id"].Int64()}).Fields("id,name,is_public,cluster_id,app_id,status").LockUpdate().One()
		if err != nil {
			return err
		}
		if source.IsEmpty() || !source["is_public"].Bool() || source["status"].Int() != 1 {
			return configCenterError("config_center.restore_shared_source_unavailable")
		}
		target, err := loadConfigCenterClusterScope(ctx, tenantID, row["target_cluster_id"].Int64())
		if err != nil {
			return err
		}
		origin, err := loadConfigCenterClusterScope(ctx, tenantID, source["cluster_id"].Int64())
		if err != nil {
			return err
		}
		if source["app_id"].Int64() != origin.AppId || origin.AppId == target.AppId {
			return configCenterError("config_center.link_own_namespace")
		}
		if origin.EnvironmentCode != target.EnvironmentCode || origin.ClusterCode != target.ClusterCode || origin.DataCenter != target.DataCenter {
			return configCenterError("config_center.link_scope_mismatch")
		}
		count, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{TenantId: tenantID, ClusterId: row["target_cluster_id"].Int64(), Name: row["namespace_name"].String()}).Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return configCenterError("config_center.target_cluster_namespace_exists")
		}
		// 恢复关联与新建关联一样，会把源命名空间的加密配置交给目标应用的 Token。
		return requireSecretReadToShareTx(ctx, tx, tenantID, row["source_namespace_id"].Int64(), false, row["status"].Int() == 1, linkSecretDeniedKey)
	}
	return nil
}

func deleteNamespaceInstancesTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) error {
	scope, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).As("n").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=c.tenant_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.id", id).Fields("n.app_id,e.id AS environment_id,c.code,c.data_center,n.name").One()
	if err != nil {
		return err
	}
	if scope.IsEmpty() {
		return configCenterError("config_center.restore_namespace_owner_invalid")
	}
	_, err = dao.ConfigInstance.Ctx(ctx).TX(tx).Where(do.ConfigInstance{TenantId: tenantID, AppId: scope["app_id"].Int64(), EnvironmentId: scope["environment_id"].Int64(), ClusterName: scope["code"].String(), DataCenter: scope["data_center"].String(), NamespaceName: scope["name"].String()}).Delete()
	return err
}
