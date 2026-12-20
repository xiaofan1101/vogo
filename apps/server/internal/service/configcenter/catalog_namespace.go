package configcenter

import (
	"context"
	"strings"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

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

func (s *Service) NamespaceCreate(ctx context.Context, in model.ConfigCenterNamespaceCreateInput) (int64, error) {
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
		id, saveErr = s.namespaceCreateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) NamespaceUpdate(ctx context.Context, in model.ConfigCenterNamespaceUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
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
		id, saveErr = s.namespaceUpdateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) namespaceCreateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterNamespaceCreateInput) (int64, error) {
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

func (s *Service) namespaceUpdateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterNamespaceUpdateInput) (int64, error) {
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

func (s *Service) NamespaceLinkCreate(ctx context.Context, in model.ConfigCenterNamespaceLinkCreateInput) (int64, error) {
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
		id, saveErr = s.namespaceLinkCreateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) NamespaceLinkUpdate(ctx context.Context, in model.ConfigCenterNamespaceLinkUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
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
		id, saveErr = s.namespaceLinkUpdateLocked(ctx, tx, in)
		return saveErr
	})
	return id, err
}

func (s *Service) namespaceLinkCreateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterNamespaceLinkCreateInput) (int64, error) {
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

func (s *Service) namespaceLinkUpdateLocked(ctx context.Context, tx gdb.TX, in model.ConfigCenterNamespaceLinkUpdateInput) (int64, error) {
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
