package configcenter

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

type configCenterReleaseRow struct {
	model.ConfigCenterReleaseItem
	GrayRuleJSON *gjson.Json `json:"gray_rule"`
}

type configCenterReleaseScope struct {
	NamespaceId      int64  `json:"namespace_id"`
	NamespaceName    string `json:"namespace_name"`
	AppId            int64  `json:"app_id"`
	EnvironmentId    int64  `json:"environment_id"`
	ClusterId        int64  `json:"cluster_id"`
	RequireApproval  bool   `json:"require_approval"`
	DraftVersion     int64  `json:"draft_version"`
	CurrentReleaseId int64  `json:"current_release_id"`
	CurrentGrayId    int64  `json:"current_gray_release_id"`
}

func (s *Service) ReleaseList(ctx context.Context, in model.ConfigCenterReleaseListInput) (*model.ConfigCenterReleaseListOutput, error) {
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(in.Page, in.PageSize)
	buildModel := func() *gdb.Model {
		query := releaseListModel(ctx, tenantID)
		if in.AppId > 0 {
			query = query.Where("a.id", in.AppId)
		}
		if in.EnvironmentId > 0 {
			query = query.Where("e.id", in.EnvironmentId)
		}
		if in.NamespaceId > 0 {
			query = query.Where("r.namespace_id", in.NamespaceId)
		}
		if in.Status != "" {
			query = query.Where("r.status", in.Status)
		}
		if in.ReleaseType != "" {
			query = query.Where("r.release_type", in.ReleaseType)
		}
		return query
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	rows := make([]configCenterReleaseRow, 0)
	if err = buildModel().Fields(releaseListFields()).
		Order("r.created_at DESC,r.id DESC").
		Limit((page-1)*pageSize, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.ConfigCenterReleaseItem, 0, len(rows))
	for _, row := range rows {
		item := row.ConfigCenterReleaseItem
		item.GrayRule = grayRuleFromJSON(row.GrayRuleJSON)
		items = append(items, item)
	}
	return &model.ConfigCenterReleaseListOutput{Items: items, Total: total}, nil
}

func (s *Service) ReleaseDetail(ctx context.Context, releaseID int64) (*model.ConfigCenterReleaseDetailOutput, error) {
	tenantID := tenantIDFromContext(ctx)
	row, err := loadConfigCenterReleaseRow(ctx, tenantID, releaseID)
	if err != nil {
		return nil, err
	}
	baseReleaseID, currentSnapshot, err := loadConfigReleaseSnapshot(ctx, tenantID, releaseID)
	if err != nil {
		return nil, err
	}
	baseSnapshot := configCenterSnapshot{}
	if baseReleaseID > 0 {
		if _, baseSnapshot, err = loadConfigReleaseSnapshot(ctx, tenantID, baseReleaseID); err != nil {
			return nil, err
		}
	}
	item := row.ConfigCenterReleaseItem
	item.GrayRule = grayRuleFromJSON(row.GrayRuleJSON)
	return &model.ConfigCenterReleaseDetailOutput{Release: item, Diff: diffConfigCenterSnapshots(baseSnapshot, currentSnapshot)}, nil
}

func (s *Service) Publish(ctx context.Context, in model.ConfigCenterPublishInput) (int64, string, error) {
	releaseType := strings.ToLower(strings.TrimSpace(in.ReleaseType))
	if releaseType == "" {
		releaseType = "normal"
	}
	if releaseType != "normal" && releaseType != "gray" {
		return 0, "", configCenterError("config_center.release_type_unsupported")
	}
	if strings.TrimSpace(in.Title) == "" {
		return 0, "", configCenterError("config_center.release_title_required")
	}
	if err := validateConfigCenterReleaseText(strings.TrimSpace(in.Title), strings.TrimSpace(in.Comment)); err != nil {
		return 0, "", err
	}
	grayRule, err := normalizeGrayRule(in.GrayRule)
	if err != nil {
		return 0, "", err
	}
	if releaseType == "gray" && len(grayRule.IPs) == 0 && len(grayRule.Labels) == 0 {
		return 0, "", configCenterError("config_center.gray_rule_required")
	}

	var releaseID int64
	status := "published"
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenantID := tenantIDFromContext(ctx)
		userID := userIDFromContext(ctx)
		scope, scopeErr := loadConfigCenterReleaseScopeTx(ctx, tx, tenantID, in.NamespaceId, true)
		if scopeErr != nil {
			return scopeErr
		}
		if scope.DraftVersion != in.ExpectedDraftVersion {
			return configCenterError("config_center.draft_changed")
		}
		if releaseType == "gray" && scope.CurrentReleaseId == 0 {
			return configCenterError("config_center.first_release_must_be_normal")
		}
		if err := ensureNoPendingReleaseTx(ctx, tx, tenantID, in.NamespaceId); err != nil {
			return err
		}
		snapshot, snapshotErr := workspaceSnapshotTx(ctx, tx, tenantID, in.NamespaceId)
		if snapshotErr != nil {
			return snapshotErr
		}
		checksum, raw, checksumErr := checksumConfigCenterSnapshot(snapshot)
		if checksumErr != nil {
			return checksumErr
		}
		baseReleaseID := scope.CurrentReleaseId
		if baseReleaseID == 0 && len(snapshot) == 0 {
			return configCenterError("config_center.nothing_to_publish")
		}
		if err := ensureReleaseChangesContentTx(ctx, tx, tenantID, scope, releaseType, checksum, grayRule); err != nil {
			return err
		}
		version, versionErr := nextReleaseVersionTx(ctx, tx, tenantID, in.NamespaceId)
		if versionErr != nil {
			return versionErr
		}
		releaseID = snowflake.GenID()
		releaseKey := fmt.Sprintf("%d-%s", releaseID, checksum[:12])
		if scope.RequireApproval {
			status = "pending"
		}
		release := entity.ConfigRelease{
			Id: releaseID, TenantId: tenantID, NamespaceId: in.NamespaceId,
			ReleaseKey: releaseKey, Version: version, SourceDraftVersion: scope.DraftVersion,
			Title: strings.TrimSpace(in.Title), Comment: strings.TrimSpace(in.Comment), ReleaseType: releaseType,
			Snapshot: gjson.New(string(raw)), Checksum: checksum, GrayRule: gjson.New(grayRule), Status: status,
			BaseReleaseId: baseReleaseID, RequestedBy: userID, RequestedAt: gtime.Now(),
		}
		if _, insertErr := tx.Model(dao.ConfigRelease.Table()).Data(configReleaseData(release)).Insert(); insertErr != nil {
			return insertErr
		}
		if status == "published" {
			return activateReleaseTx(ctx, tx, tenantID, release, scope, userID)
		}
		return nil
	})
	return releaseID, status, err
}

func (s *Service) Review(ctx context.Context, in model.ConfigCenterReviewInput) error {
	if err := validateConfigCenterTextLength("config_center.review_comment_too_long", strings.TrimSpace(in.Comment), configReleaseCommentMaxChars); err != nil {
		return err
	}
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenantID := tenantIDFromContext(ctx)
		reviewerID := userIDFromContext(ctx)
		release, err := loadReleaseTx(ctx, tx, tenantID, in.ReleaseId, true)
		if err != nil {
			return err
		}
		if release.Status != "pending" {
			return configCenterError("config_center.release_already_reviewed")
		}
		if release.RequestedBy == reviewerID {
			return configCenterPermissionError("config_center.release_self_review")
		}
		now := gtime.Now()
		if !in.Approve {
			if _, err = tx.Model(dao.ConfigRelease.Table()).
				Where(do.ConfigRelease{TenantId: tenantID, Id: in.ReleaseId, Status: "pending"}).
				Data(do.ConfigRelease{Status: "rejected", ReviewedBy: reviewerID, ReviewComment: strings.TrimSpace(in.Comment), ReviewedAt: now}).Update(); err != nil {
				return err
			}
			return trimNamespaceReleasesTx(ctx, tx, tenantID, release.NamespaceId)
		}
		scope, err := loadConfigCenterReleaseScopeTx(ctx, tx, tenantID, release.NamespaceId, true)
		if err != nil {
			return err
		}
		release.ReviewedBy = reviewerID
		release.ReviewComment = strings.TrimSpace(in.Comment)
		release.ReviewedAt = now
		return activateReleaseTx(ctx, tx, tenantID, release, scope, reviewerID)
	})
}

func (s *Service) Rollback(ctx context.Context, in model.ConfigCenterRollbackInput) (int64, string, error) {
	if err := validateConfigCenterReleaseText(strings.TrimSpace(in.Title), strings.TrimSpace(in.Comment)); err != nil {
		return 0, "", err
	}
	var releaseID int64
	status := "published"
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenantID := tenantIDFromContext(ctx)
		userID := userIDFromContext(ctx)
		target, err := loadReleaseTx(ctx, tx, tenantID, in.ReleaseId, false)
		if err != nil {
			return err
		}
		if target.Status != "published" && target.Status != "stopped" {
			return configCenterError("config_center.rollback_target_not_published")
		}
		if target.ReleaseType == "gray" {
			return configCenterError("config_center.rollback_target_gray")
		}
		scope, err := loadConfigCenterReleaseScopeTx(ctx, tx, tenantID, target.NamespaceId, true)
		if err != nil {
			return err
		}
		if err = ensureNoPendingReleaseTx(ctx, tx, tenantID, target.NamespaceId); err != nil {
			return err
		}
		if err = ensureReleaseChangesContentTx(ctx, tx, tenantID, scope, "rollback", target.Checksum, configCenterGrayRule{}); err != nil {
			return err
		}
		version, err := nextReleaseVersionTx(ctx, tx, tenantID, target.NamespaceId)
		if err != nil {
			return err
		}
		releaseID = snowflake.GenID()
		title := strings.TrimSpace(in.Title)
		if title == "" {
			// 没填标题时按回滚人的请求语言生成默认标题；写进去之后是数据，读出不再翻译。
			title = i18n.T(ctx, "config_center.rollback_title_default", i18n.Params{"version": target.Version})
		}
		if scope.RequireApproval {
			status = "pending"
		}
		release := target
		release.Id = releaseID
		release.ReleaseKey = fmt.Sprintf("%d-%s", releaseID, target.Checksum[:12])
		release.Version = version
		release.SourceDraftVersion = scope.DraftVersion
		release.Title = title
		release.Comment = strings.TrimSpace(in.Comment)
		release.ReleaseType = "rollback"
		release.Status = status
		release.BaseReleaseId = scope.CurrentReleaseId
		release.RequestedBy = userID
		release.ReviewedBy = 0
		release.ReviewComment = ""
		release.RequestedAt = gtime.Now()
		release.ReviewedAt = nil
		release.PublishedAt = nil
		if _, err = tx.Model(dao.ConfigRelease.Table()).Data(configReleaseData(release)).Insert(); err != nil {
			return err
		}
		if status == "published" {
			return activateReleaseTx(ctx, tx, tenantID, release, scope, userID)
		}
		return nil
	})
	return releaseID, status, err
}

func (s *Service) StopGrayRelease(ctx context.Context, releaseID int64) error {
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenantID := tenantIDFromContext(ctx)
		// 和全量发布一样先锁命名空间、再锁发布记录，两边并发时不会互相等对方手里的锁而死锁。
		// 命名空间编号先不加锁读出来：发布记录的命名空间不会变。
		unlocked, err := loadReleaseTx(ctx, tx, tenantID, releaseID, false)
		if err != nil {
			return err
		}
		scope, err := loadConfigCenterReleaseScopeTx(ctx, tx, tenantID, unlocked.NamespaceId, true)
		if err != nil {
			return err
		}
		release, err := loadReleaseTx(ctx, tx, tenantID, releaseID, true)
		if err != nil {
			return err
		}
		if release.ReleaseType != "gray" || release.Status != "published" {
			return configCenterError("config_center.gray_release_not_active")
		}
		if _, err = tx.Model(dao.ConfigRelease.Table()).Where(do.ConfigRelease{TenantId: tenantID, Id: releaseID}).
			Data(do.ConfigRelease{Status: "stopped"}).Update(); err != nil {
			return err
		}
		if scope.CurrentGrayId == releaseID {
			if _, err = tx.Model(dao.ConfigNamespace.Table()).Where(do.ConfigNamespace{TenantId: tenantID, Id: release.NamespaceId}).
				Data(do.ConfigNamespace{CurrentGrayReleaseId: 0, UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
				return err
			}
		}
		if err = bumpNamespaceNotificationTx(ctx, tx, tenantID, release.NamespaceId, scope.CurrentReleaseId); err != nil {
			return err
		}
		return trimNamespaceReleasesTx(ctx, tx, tenantID, release.NamespaceId)
	})
}

// releaseListModel 是发布列表和详情的查询。Unscoped：GoFrame 会给连上的带软删除的表在 WHERE 里补「未删除」，
// 发起人、审核人只为显示名字（左连接），账号删了发布记录也要在；命名空间、集群、环境、应用的「未删除」写在连接条件里。
// 发布表本身没有软删除。
func releaseListModel(ctx context.Context, tenantID string) *gdb.Model {
	return dao.ConfigRelease.Ctx(ctx).As("r").Unscoped().
		InnerJoin("config_namespace n", "n.id=r.namespace_id AND n.tenant_id=r.tenant_id AND n.deleted_at IS NULL").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=r.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=r.tenant_id AND e.deleted_at IS NULL").
		InnerJoin("config_app a", "a.id=n.app_id AND a.tenant_id=r.tenant_id AND a.deleted_at IS NULL").
		LeftJoin("admin_user requester", "requester.id=r.requested_by AND requester.tenant_id=r.tenant_id").
		LeftJoin("admin_user reviewer", "reviewer.id=r.reviewed_by AND reviewer.tenant_id=r.tenant_id").
		Where("r.tenant_id", tenantID)
}

func releaseListFields() string {
	return "r.id,r.namespace_id,a.app_id,a.name AS app_name,e.code AS environment,c.code AS cluster,n.name AS namespace," +
		"r.release_key,r.version,r.title,r.comment,r.release_type,r.status,r.requested_by,r.reviewed_by,r.review_comment,r.gray_rule," +
		"COALESCE(NULLIF(requester.real_name,''),requester.username,'') AS requested_name," +
		"COALESCE(NULLIF(reviewer.real_name,''),reviewer.username,'') AS reviewed_name," +
		"r.requested_at,r.reviewed_at,r.published_at"
}

// loadConfigReleaseSnapshot 读取发布记录的基线 ID 和快照，记录不存在时返回空快照。快照列按原始 JSON 直接解码：
// 映射到实体会先建一棵通用 JSON 树再逐字段反射转换，一份 8MiB 的快照要多占几倍内存。
func loadConfigReleaseSnapshot(ctx context.Context, tenantID string, releaseID int64) (int64, configCenterSnapshot, error) {
	record, err := dao.ConfigRelease.Ctx(ctx).Where(do.ConfigRelease{TenantId: tenantID, Id: releaseID}).Fields("base_release_id,snapshot").One()
	if err != nil && !isConfigCenterNoRows(err) {
		return 0, nil, err
	}
	if record.IsEmpty() {
		return 0, configCenterSnapshot{}, nil
	}
	snapshot, err := decodeConfigCenterSnapshotJSON(record["snapshot"].Bytes())
	if err != nil {
		return 0, nil, err
	}
	return record["base_release_id"].Int64(), snapshot, nil
}

func loadConfigCenterReleaseRow(ctx context.Context, tenantID string, releaseID int64) (configCenterReleaseRow, error) {
	var row configCenterReleaseRow
	if err := releaseListModel(ctx, tenantID).Where("r.id", releaseID).Fields(releaseListFields()).Scan(&row); err != nil && !isConfigCenterNoRows(err) {
		return row, err
	}
	if row.Id == 0 {
		return row, configCenterError("config_center.release_not_found")
	}
	return row, nil
}

func loadConfigCenterReleaseScopeTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64, lock bool) (configCenterReleaseScope, error) {
	var namespace entity.ConfigNamespace
	query := tx.Model(dao.ConfigNamespace.Table()).Where(do.ConfigNamespace{TenantId: tenantID, Id: namespaceID})
	if lock {
		query = query.LockUpdate()
	}
	if err := query.Scan(&namespace); err != nil && !isConfigCenterNoRows(err) {
		return configCenterReleaseScope{}, err
	}
	if namespace.Id == 0 {
		return configCenterReleaseScope{}, configCenterError("config_center.namespace_not_found")
	}
	var scope configCenterReleaseScope
	err := tx.Model(dao.ConfigNamespace.Table()).As("n").
		InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=n.tenant_id AND c.deleted_at IS NULL").
		InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=n.tenant_id AND e.deleted_at IS NULL").
		Where("n.tenant_id", tenantID).Where("n.id", namespaceID).
		Fields("n.id AS namespace_id,n.name AS namespace_name,n.app_id,c.id AS cluster_id,e.id AS environment_id,e.require_approval,n.draft_version,n.current_release_id,n.current_gray_release_id AS current_gray_id").Scan(&scope)
	if err != nil && !isConfigCenterNoRows(err) {
		return scope, err
	}
	if scope.NamespaceId == 0 {
		return scope, configCenterError("config_center.namespace_environment_not_found")
	}
	return scope, nil
}

func loadReleaseTx(ctx context.Context, tx gdb.TX, tenantID string, releaseID int64, lock bool) (entity.ConfigRelease, error) {
	var release entity.ConfigRelease
	query := tx.Model(dao.ConfigRelease.Table()).Where(do.ConfigRelease{TenantId: tenantID, Id: releaseID})
	if lock {
		query = query.LockUpdate()
	}
	if err := query.Scan(&release); err != nil && !isConfigCenterNoRows(err) {
		return release, err
	}
	if release.Id == 0 {
		return release, configCenterError("config_center.release_not_found")
	}
	return release, nil
}

func ensureNoPendingReleaseTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64) error {
	count, err := tx.Model(dao.ConfigRelease.Table()).Where(do.ConfigRelease{TenantId: tenantID, NamespaceId: namespaceID, Status: "pending"}).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return configCenterError("config_center.release_pending_exists")
	}
	return nil
}

func nextReleaseVersionTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64) (int64, error) {
	value, err := tx.Model(dao.ConfigRelease.Table()).Where(do.ConfigRelease{TenantId: tenantID, NamespaceId: namespaceID}).Fields("COALESCE(MAX(version),0)").Value()
	if err != nil {
		return 0, err
	}
	return value.Int64() + 1, nil
}

func workspaceSnapshotTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64) (configCenterSnapshot, error) {
	var rows []struct {
		Key       string `json:"key"`
		Value     string `json:"value"`
		ValueType string `json:"value_type"`
		IsSecret  bool   `json:"is_secret"`
		Remark    string `json:"remark"`
	}
	if err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID, Status: 1}).
		Fields("key,value,value_type,is_secret,remark").Order("key ASC,id ASC").Scan(&rows); err != nil {
		return nil, err
	}
	snapshot := make(configCenterSnapshot, len(rows))
	for _, row := range rows {
		snapshot[row.Key] = configCenterSnapshotItem{Value: row.Value, ValueType: row.ValueType, Secret: row.IsSecret, Remark: row.Remark}
	}
	return snapshot, nil
}

func activateReleaseTx(ctx context.Context, tx gdb.TX, tenantID string, release entity.ConfigRelease, scope configCenterReleaseScope, actorID int64) error {
	now := gtime.Now()
	update := do.ConfigRelease{Status: "published", PublishedAt: now}
	rollbackSync := release.ReleaseType == "rollback" && scope.DraftVersion == release.SourceDraftVersion
	if rollbackSync {
		release.SourceDraftVersion++
		update.SourceDraftVersion = release.SourceDraftVersion
	}
	if release.ReviewedAt != nil {
		update.ReviewedBy = release.ReviewedBy
		update.ReviewComment = release.ReviewComment
		update.ReviewedAt = release.ReviewedAt
	}
	result, err := tx.Model(dao.ConfigRelease.Table()).
		Where(do.ConfigRelease{TenantId: tenantID, Id: release.Id}).
		WhereIn("status", []string{"pending", "published"}).Data(update).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return configCenterError("config_center.release_status_changed")
	}

	namespaceUpdate := do.ConfigNamespace{UpdatedBy: actorID}
	if release.ReleaseType == "gray" {
		if scope.CurrentGrayId > 0 && scope.CurrentGrayId != release.Id {
			if _, err = tx.Model(dao.ConfigRelease.Table()).
				Where(do.ConfigRelease{TenantId: tenantID, Id: scope.CurrentGrayId, Status: "published", ReleaseType: "gray"}).
				Data(do.ConfigRelease{Status: "stopped"}).Update(); err != nil {
				return err
			}
		}
		namespaceUpdate.CurrentGrayReleaseId = release.Id
	} else {
		if _, err = tx.Model(dao.ConfigRelease.Table()).
			Where(do.ConfigRelease{TenantId: tenantID, NamespaceId: release.NamespaceId, ReleaseType: "gray", Status: "published"}).
			Data(do.ConfigRelease{Status: "stopped"}).Update(); err != nil {
			return err
		}
		namespaceUpdate.CurrentReleaseId = release.Id
		namespaceUpdate.CurrentGrayReleaseId = 0
		if rollbackSync {
			snapshot, decodeErr := decodeConfigCenterSnapshot(release.Snapshot)
			if decodeErr != nil {
				return decodeErr
			}
			if err = replaceWorkspaceSnapshotTx(ctx, tx, tenantID, release.NamespaceId, actorID, snapshot); err != nil {
				return err
			}
			namespaceUpdate.DraftVersion = release.SourceDraftVersion
		}
	}
	if _, err = tx.Model(dao.ConfigNamespace.Table()).Where(do.ConfigNamespace{TenantId: tenantID, Id: release.NamespaceId}).Data(namespaceUpdate).Update(); err != nil {
		return err
	}
	if err := bumpNamespaceNotificationTx(ctx, tx, tenantID, release.NamespaceId, release.Id); err != nil {
		return err
	}
	return trimNamespaceReleasesTx(ctx, tx, tenantID, release.NamespaceId)
}

// replaceWorkspaceSnapshotTx 把命名空间的草稿改成与快照一致：快照里的键按快照的值、类型、加密标记和备注更新或新增，
// 并启用、按键名排序；快照里没有的启用键软删除。按差异原地更新：内容相同的配置项不动，回滚不再把整个命名空间软删除进回收站。
// 快照里没有的停用键保留不动（2026-12-21 用户定）：快照只收启用项，停用项从不下发，留着它不影响客户端拿到的配置，
// 删掉反而会丢掉还没上线的草稿（例如先停用、准备以后再开的配置）。
func replaceWorkspaceSnapshotTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID, userID int64, snapshot configCenterSnapshot) error {
	var existing []entity.ConfigItem
	if err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID}).
		Fields("id,key,value,value_type,is_secret,status,remark").Scan(&existing); err != nil && !isConfigCenterNoRows(err) {
		return err
	}
	byKey := make(map[string]entity.ConfigItem, len(existing))
	for _, item := range existing {
		if _, wanted := snapshot[item.Key]; !wanted {
			if item.Status != 1 {
				continue
			}
			if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "config_item", item.Id); err != nil {
				return err
			}
			if _, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, Id: item.Id}).
				Data(do.ConfigItem{DeletedBy: userID}).Update(); err != nil {
				return err
			}
			if _, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, Id: item.Id}).Delete(); err != nil {
				return err
			}
			continue
		}
		byKey[item.Key] = item
	}
	for _, key := range sortedSnapshotKeys(snapshot) {
		want := snapshot[key]
		current, exists := byKey[key]
		if !exists {
			if _, err := tx.Model(dao.ConfigItem.Table()).Data(do.ConfigItem{
				Id: snowflake.GenID(), TenantId: tenantID, NamespaceId: namespaceID,
				Key: key, Value: want.Value, ValueType: want.ValueType, IsSecret: want.Secret,
				Status: 1, Remark: want.Remark, CreatedBy: userID, UpdatedBy: userID,
			}).Insert(); err != nil {
				return err
			}
			continue
		}
		if current.Value == want.Value && current.ValueType == want.ValueType && current.IsSecret == want.Secret &&
			current.Status == 1 && current.Remark == want.Remark {
			continue
		}
		if _, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, Id: current.Id}).Data(do.ConfigItem{
			Value: want.Value, ValueType: want.ValueType, IsSecret: want.Secret, Status: 1, Remark: want.Remark, UpdatedBy: userID,
		}).Update(); err != nil {
			return err
		}
	}
	return nil
}

// bumpNamespaceNotificationTx 给命名空间换一个新的发布通知 ID，长轮询的客户端看到 ID 变了就重新拉取配置。
// 发布、回滚、审批通过和停止灰度都在同一事务里调用；命名空间还没有当前发布（releaseID 为 0）时不通知。
func bumpNamespaceNotificationTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID, releaseID int64) error {
	if releaseID == 0 {
		return nil
	}
	_, err := tx.Model(dao.ConfigNamespace.Table()).Where(do.ConfigNamespace{TenantId: tenantID, Id: namespaceID}).
		Data(do.ConfigNamespace{NotificationId: snowflake.GenID()}).Update()
	return err
}

func configReleaseData(release entity.ConfigRelease) do.ConfigRelease {
	return do.ConfigRelease{
		Id:                 release.Id,
		TenantId:           release.TenantId,
		NamespaceId:        release.NamespaceId,
		ReleaseKey:         release.ReleaseKey,
		Version:            release.Version,
		SourceDraftVersion: release.SourceDraftVersion,
		Title:              release.Title,
		Comment:            release.Comment,
		ReleaseType:        release.ReleaseType,
		Snapshot:           release.Snapshot,
		Checksum:           release.Checksum,
		GrayRule:           release.GrayRule,
		Status:             release.Status,
		BaseReleaseId:      release.BaseReleaseId,
		RequestedBy:        release.RequestedBy,
		ReviewedBy:         release.ReviewedBy,
		ReviewComment:      release.ReviewComment,
		RequestedAt:        release.RequestedAt,
		ReviewedAt:         release.ReviewedAt,
		PublishedAt:        release.PublishedAt,
	}
}

// normalizeGrayRule 去掉空白和空值、去重并排序，同一灰度范围只有一种表示，便于判断规则是否变化；规范化后的 JSON 不能超过字节上限。
func normalizeGrayRule(rule model.ConfigCenterGrayRule) (configCenterGrayRule, error) {
	normalized := configCenterGrayRule{IPs: normalizeGrayRuleValues(rule.IPs), Labels: make(map[string][]string)}
	merged := make(map[string][]string, len(rule.Labels))
	for key, values := range rule.Labels {
		key = strings.TrimSpace(key)
		if key == "" {
			return normalized, configCenterError("config_center.gray_label_required")
		}
		merged[key] = append(merged[key], values...)
	}
	for key, values := range merged {
		if values = normalizeGrayRuleValues(values); len(values) > 0 {
			normalized.Labels[key] = values
		}
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return normalized, err
	}
	if len(raw) > configGrayRuleMaxBytes {
		return normalized, configCenterError("config_center.gray_rule_too_large", i18n.Params{"max": configGrayRuleMaxBytes >> 10, "size": len(raw)})
	}
	return normalized, nil
}

func normalizeGrayRuleValues(values []string) []string {
	var result []string
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			result = append(result, value)
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}

// configCenterReleaseFingerprint 是判断发布内容是否变化所需的字段，不读取快照本身。
type configCenterReleaseFingerprint struct {
	Id       int64       `json:"id"`
	Checksum string      `json:"checksum"`
	GrayRule *gjson.Json `json:"gray_rule"`
}

func loadReleaseFingerprintTx(ctx context.Context, tx gdb.TX, tenantID string, releaseID int64) (configCenterReleaseFingerprint, error) {
	var release configCenterReleaseFingerprint
	if releaseID == 0 {
		return release, nil
	}
	err := tx.Model(dao.ConfigRelease.Table()).Ctx(ctx).Where(do.ConfigRelease{TenantId: tenantID, Id: releaseID}).Fields("id,checksum,gray_rule").Scan(&release)
	if err != nil && !isConfigCenterNoRows(err) {
		return release, err
	}
	return release, nil
}

// ensureReleaseChangesContentTx 是全量发布、灰度发布和回滚共用的幂等判断：生效后客户端看到的内容与当前生效内容相同就拒绝。
// 否则同一份内容可以无限重复发布，每次都复制一份完整快照，并写一条发布通知唤醒全部长轮询，让客户端整份重新拉取。
//   - 全量发布和回滚替换当前全量版本，快照校验和与当前全量版本相同即没有变化。此时停掉生效中的灰度另有“停止灰度”操作。
//   - 灰度发布只影响命中规则的实例：快照与当前全量版本相同，命中的实例看到的内容不变；快照和规范化后的规则
//     都与当前灰度版本相同，灰度没有任何变化。只调整灰度范围是真实变更。
func ensureReleaseChangesContentTx(ctx context.Context, tx gdb.TX, tenantID string, scope configCenterReleaseScope, releaseType, checksum string, grayRule configCenterGrayRule) error {
	current, err := loadReleaseFingerprintTx(ctx, tx, tenantID, scope.CurrentReleaseId)
	if err != nil {
		return err
	}
	// 全量发布和回滚都会结束当前灰度：灰度生效期间，内容与当前全量相同的全量发布或回滚仍会让灰度客户端回到全量，不是空操作。
	// 灰度发布的内容与全量相同则没有意义，照常拒绝。
	endsActiveGray := releaseType != "gray" && scope.CurrentGrayId > 0
	if current.Id > 0 && current.Checksum == checksum && !endsActiveGray {
		if releaseType == "rollback" {
			return configCenterError("config_center.rollback_unchanged")
		}
		return configCenterError("config_center.no_draft_changes")
	}
	if releaseType != "gray" || scope.CurrentGrayId == 0 {
		return nil
	}
	gray, err := loadReleaseFingerprintTx(ctx, tx, tenantID, scope.CurrentGrayId)
	if err != nil {
		return err
	}
	if gray.Id == 0 || gray.Checksum != checksum {
		return nil
	}
	currentRule, err := normalizeGrayRule(grayRuleFromJSON(gray.GrayRule))
	if err != nil {
		return err
	}
	if slices.Equal(currentRule.IPs, grayRule.IPs) && maps.EqualFunc(currentRule.Labels, grayRule.Labels, slices.Equal) {
		return configCenterError("config_center.gray_unchanged")
	}
	return nil
}

func grayRuleFromJSON(value *gjson.Json) model.ConfigCenterGrayRule {
	result := model.ConfigCenterGrayRule{Labels: make(map[string][]string)}
	if value == nil || value.IsNil() {
		return result
	}
	var rule configCenterGrayRule
	if err := value.Scan(&rule); err != nil {
		return result
	}
	result.IPs = rule.IPs
	result.Labels = rule.Labels
	if result.Labels == nil {
		result.Labels = make(map[string][]string)
	}
	return result
}
