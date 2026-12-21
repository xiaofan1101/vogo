package configcenter

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strings"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"gopkg.in/yaml.v3"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

// 配置项条数上限：
//   - configItemNamespaceLimit：每个命名空间的配置项总数（含停用项）。发布快照、差异比较、导出和客户端读取都要
//     整份编解码 JSON，条数决定这些操作的耗时和内存。常见命名空间只有几十到几百项，5000 项给大型应用留足余量，
//     同时把一次读取或发布控制在可预期的规模；新增、导入、同步到其他环境和回收站恢复都要检查。字节总数另见 limits.go。
//   - configItemImportLimit：单次导入的条数，与字典导入一致。导入在一个事务里持有命名空间锁并逐条加锁、加密和写入，条数越多锁得越久。
const (
	configItemNamespaceLimit = 5000
	configItemImportLimit    = 2000
)

// ensureNamespaceItemCapacityTx 检查命名空间再新增 added 个配置项后不超过上限。调用方须已在同一事务里锁定该命名空间，
// 计数和随后的写入才不会与其他写入交错。
func ensureNamespaceItemCapacityTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64, added int) error {
	if added <= 0 {
		return nil
	}
	current, err := tx.Model(dao.ConfigItem.Table()).Ctx(ctx).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID}).Where("deleted_at IS NULL").Count()
	if err != nil {
		return err
	}
	if current+added > configItemNamespaceLimit {
		return configCenterError("config_center.namespace_item_limit", i18n.Params{"max": configItemNamespaceLimit, "current": current, "added": added})
	}
	return nil
}

// ItemList 分页返回命名空间的配置项，变更标记只取本页配置键在当前发布快照里的条目比较，不解码整份快照。
func (s *Service) ItemList(ctx context.Context, namespaceID int64, in model.ConfigCenterPageInput) ([]model.ConfigCenterItem, int, error) {
	var (
		tenantID       = tenantIDFromContext(ctx)
		page, pageSize = normalizePage(in.Page, in.PageSize)
		items          = make([]model.ConfigCenterItem, 0)
	)
	currentReleaseID, err := namespaceCurrentReleaseID(ctx, tenantID, namespaceID)
	if err != nil {
		return nil, 0, err
	}
	buildModel := func() *gdb.Model {
		return dao.ConfigItem.Ctx(ctx).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID})
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, 0, err
	}
	if err = buildModel().
		Fields("id,key,value,value_type,is_secret,status,remark,created_by,updated_by,created_at,updated_at").
		Order(listfilter.Order(ctx, "configItem", "", "key ASC, id ASC")).Limit((page-1)*pageSize, pageSize).Scan(&items); err != nil {
		return nil, 0, err
	}
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	published, err := publishedSnapshotItems(ctx, tenantID, currentReleaseID, keys)
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		current := configCenterSnapshotItem{
			Value: items[i].Value, ValueType: items[i].ValueType,
			Secret: items[i].IsSecret, Remark: items[i].Remark,
		}
		previous, exists := published[items[i].Key]
		switch {
		case !exists:
			items[i].ChangeType = "added"
		case previous != current:
			items[i].ChangeType = "modified"
		default:
			items[i].ChangeType = "none"
		}
		items[i].HasValue = items[i].Value != ""
		if items[i].IsSecret {
			items[i].Value = maskedSecretValue
		}
	}
	if err := audituser.Fill(ctx, tenantID, items, func(item *model.ConfigCenterItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Service) ItemCreate(ctx context.Context, in model.ConfigCenterItemCreateInput) (int64, error) {
	var (
		tenantID  = tenantIDFromContext(ctx)
		userID    = userIDFromContext(ctx)
		key       = strings.TrimSpace(in.Key)
		value     = in.Value
		valueType = strings.ToLower(strings.TrimSpace(in.ValueType))
	)
	if valueType == "" {
		valueType = "string"
	}
	format, err := s.namespaceFormat(ctx, tenantID, in.NamespaceId)
	if err != nil {
		return 0, err
	}
	// 配置值只读时字段守卫把请求改成“保留原密文、值为空”；此时取消敏感标记会把密文覆盖成明文空值，等于改了只读的配置值。
	if in.KeepSecret && value == "" && !in.IsSecret {
		return 0, configCenterError("config_center.keep_secret_unmark")
	}
	if err = validateItemForNamespace(format, key, valueType, value, in.IsSecret, false); err != nil {
		return 0, err
	}
	if err = validateConfigCenterTextLength("config_center.item_remark_too_long", strings.TrimSpace(in.Remark), configItemRemarkMaxChars); err != nil {
		return 0, err
	}
	if in.Status == 0 {
		in.Status = 1
	}
	if in.IsSecret {
		value, err = encryptConfigCenterValue(ctx, tenantID, key, value)
		if err != nil {
			return 0, err
		}
	}

	id := int64(0)
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigNamespace.Ctx(ctx), in.NamespaceId); err != nil {
			return err
		}
		data := do.ConfigItem{
			Key: key, ValueType: valueType, IsSecret: in.IsSecret,
			Status: in.Status, Remark: strings.TrimSpace(in.Remark), UpdatedBy: userID,
		}
		data.Value = value

		if err := ensureNamespaceItemCapacityTx(ctx, tx, tenantID, in.NamespaceId, 1); err != nil {
			return err
		}
		id = snowflake.GenID()
		data.Id = id
		data.TenantId = tenantID
		data.NamespaceId = in.NamespaceId
		data.CreatedBy = userID
		if _, insertErr := tx.Model(dao.ConfigItem.Table()).Data(data).Insert(); insertErr != nil {
			if isUniqueViolation(insertErr) {
				return configCenterError("config_center.item_key_exists")
			}
			return insertErr
		}

		if err := ensureNamespaceItemBytesTx(ctx, tx, tenantID, in.NamespaceId, 0); err != nil {
			return err
		}
		return bumpNamespaceDraftVersion(tx, tenantID, in.NamespaceId, userID)
	})
	return id, err
}

func (s *Service) ItemUpdate(ctx context.Context, in model.ConfigCenterItemUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	var (
		tenantID  = tenantIDFromContext(ctx)
		userID    = userIDFromContext(ctx)
		key       = strings.TrimSpace(in.Key)
		value     = in.Value
		valueType = strings.ToLower(strings.TrimSpace(in.ValueType))
	)
	if valueType == "" {
		valueType = "string"
	}
	format, err := s.namespaceFormat(ctx, tenantID, in.NamespaceId)
	if err != nil {
		return 0, err
	}
	// 配置值只读时字段守卫把请求改成“保留原密文、值为空”；此时取消敏感标记会把密文覆盖成明文空值，等于改了只读的配置值。
	if in.KeepSecret && value == "" && !in.IsSecret {
		return 0, configCenterError("config_center.keep_secret_unmark")
	}
	keepExistingSecret := in.IsSecret && in.KeepSecret && value == ""
	if keepExistingSecret {
		var current entity.ConfigItem
		if err = dao.ConfigItem.Ctx(ctx).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: in.NamespaceId, Id: in.Id}).Scan(&current); err != nil && !isConfigCenterNoRows(err) {
			return 0, err
		}
		if current.Id == 0 || !current.IsSecret || !envelope.IsEnvelope(current.Value) {
			return 0, configCenterError("config_center.keep_secret_not_secret")
		}
		if current.ValueType != valueType {
			return 0, configCenterError("config_center.keep_secret_type_changed")
		}
		// 密文绑定配置键，改键名后原密文无法解密。
		if current.Key != key {
			return 0, configCenterError("config_center.keep_secret_key_changed")
		}
	}
	if err = validateItemForNamespace(format, key, valueType, value, in.IsSecret, keepExistingSecret); err != nil {
		return 0, err
	}
	if err = validateConfigCenterTextLength("config_center.item_remark_too_long", strings.TrimSpace(in.Remark), configItemRemarkMaxChars); err != nil {
		return 0, err
	}
	if in.Status == 0 {
		in.Status = 1
	}
	if in.IsSecret && !keepExistingSecret {
		value, err = encryptConfigCenterValue(ctx, tenantID, key, value)
		if err != nil {
			return 0, err
		}
	}

	id := in.Id
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigNamespace.Ctx(ctx), in.NamespaceId); err != nil {
			return err
		}
		data := do.ConfigItem{
			Key: key, ValueType: valueType, IsSecret: in.IsSecret,
			Status: in.Status, Remark: strings.TrimSpace(in.Remark), UpdatedBy: userID,
		}
		if !keepExistingSecret {
			data.Value = value
		}

		result, updateErr := tx.Model(dao.ConfigItem.Table()).
			Where(do.ConfigItem{TenantId: tenantID, NamespaceId: in.NamespaceId, Id: id}).
			Data(data).Update()
		if updateErr != nil {
			if isUniqueViolation(updateErr) {
				return configCenterError("config_center.item_key_exists")
			}
			return updateErr
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return configCenterError("config_center.item_not_found")
		}

		if err := ensureNamespaceItemBytesTx(ctx, tx, tenantID, in.NamespaceId, 0); err != nil {
			return err
		}
		return bumpNamespaceDraftVersion(tx, tenantID, in.NamespaceId, userID)
	})
	return id, err
}

func (s *Service) ItemDelete(ctx context.Context, namespaceID int64, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 和新建、修改、导入一样先锁命名空间、再锁配置项，并发时不会死锁。
		if err := lockConfigParentTx(ctx, tx, dao.ConfigNamespace.Ctx(ctx), namespaceID); err != nil {
			return err
		}
		// 逐条锁住要删的配置项再检查引用；不在这个命名空间里的 ID 跳过，与下面按影响行数判断一致。
		for _, id := range ids {
			row, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID, Id: id}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				continue
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "config_item", id, true); err != nil {
				return err
			}
		}
		query := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID}).WhereIn("id", ids)
		result, err := query.Data(do.ConfigItem{DeletedBy: userID}).Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return configCenterError("config_center.item_not_found")
		}
		if _, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID}).WhereIn("id", ids).Delete(); err != nil {
			return err
		}
		return bumpNamespaceDraftVersion(tx, tenantID, namespaceID, userID)
	})
}

func (s *Service) ItemStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return configCenterError("config_center.item_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var current []struct {
			Id          int64 `json:"id"`
			NamespaceId int64 `json:"namespace_id"`
		}
		// 和新建、修改、导入一样先锁命名空间、再锁配置项，并发时不会死锁。配置项的命名空间不会变，
		// 先不加锁读出所属命名空间，按编号从小到大锁住，再锁配置项。
		ownerIDs, err := tx.Model(dao.ConfigItem.Table()).Ctx(ctx).Where(do.ConfigItem{TenantId: tenantID}).WhereIn("id", ids).
			Fields("DISTINCT namespace_id").Array()
		if err != nil {
			return err
		}
		lockIDs := make([]int64, 0, len(ownerIDs))
		for _, value := range ownerIDs {
			lockIDs = append(lockIDs, value.Int64())
		}
		slices.Sort(lockIDs)
		for _, namespaceID := range lockIDs {
			if err := lockConfigParentTx(ctx, tx, dao.ConfigNamespace.Ctx(ctx), namespaceID); err != nil {
				return err
			}
		}
		if err := tx.Model(dao.ConfigItem.Table()).Ctx(ctx).Fields("id,namespace_id").
			Where(do.ConfigItem{TenantId: tenantID}).WhereIn("id", ids).Order("id ASC").LockUpdate().Scan(&current); err != nil {
			return err
		}
		if len(current) != len(ids) {
			return configCenterError("config_center.items_partially_not_found")
		}
		result, err := tx.Model(dao.ConfigItem.Table()).Ctx(ctx).
			Where(do.ConfigItem{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.ConfigItem{Status: status, UpdatedBy: userID}).Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
			return configCenterError("config_center.items_partially_not_found")
		}
		namespaceIDs := make([]int64, 0, len(current))
		for _, item := range current {
			namespaceIDs = append(namespaceIDs, item.NamespaceId)
		}
		namespaceIDs, err = batchids.NormalizeInt64(namespaceIDs)
		if err != nil {
			return err
		}
		for _, namespaceID := range namespaceIDs {
			if err = bumpNamespaceDraftVersion(tx, tenantID, namespaceID, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) ItemImport(ctx context.Context, namespaceID int64, strategy string, items []model.ConfigCenterImportItem) (int, error) {
	if strategy != "ignore" && strategy != "cover" {
		return 0, configCenterError("config_center.import_strategy_invalid")
	}
	if len(items) > configItemImportLimit {
		return 0, configCenterError("config_center.import_limit")
	}
	var (
		tenantID = tenantIDFromContext(ctx)
		userID   = userIDFromContext(ctx)
	)
	format, err := s.namespaceFormat(ctx, tenantID, namespaceID)
	if err != nil {
		return 0, err
	}
	for _, item := range items {
		if err = validateItemForNamespace(format, strings.TrimSpace(item.Key), item.ValueType, item.Value, item.IsSecret, false); err != nil {
			return 0, err
		}
		if err = validateConfigCenterTextLength("config_center.item_remark_too_long", strings.TrimSpace(item.Remark), configItemRemarkMaxChars); err != nil {
			return 0, err
		}
	}

	changed := 0
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := lockConfigParentTx(ctx, tx, dao.ConfigNamespace.Ctx(ctx), namespaceID); err != nil {
			return err
		}
		ctx, err = configFieldContext(ctx)
		if err != nil {
			return err
		}
		if err := ensureConfigItemFieldsVisible(ctx, configItemImportFields); err != nil {
			return err
		}
		added, err := countNewConfigItemKeysTx(ctx, tx, tenantID, namespaceID, items)
		if err != nil {
			return err
		}
		if err := ensureNamespaceItemCapacityTx(ctx, tx, tenantID, namespaceID, added); err != nil {
			return err
		}
		for _, item := range items {
			key := strings.TrimSpace(item.Key)
			var existing configCenterSyncItem
			if err := tx.Model(dao.ConfigItem.Table()).Fields("id,key,value,value_type,is_secret,status,remark").Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID, Key: key}).LockUpdate().Scan(&existing); err != nil && !isConfigCenterNoRows(err) {
				return err
			}
			if existing.Id > 0 && strategy == "ignore" {
				continue
			}
			next := configCenterSyncItem{Key: key, Value: item.Value, ValueType: item.ValueType, IsSecret: item.IsSecret, Status: 1, Remark: strings.TrimSpace(item.Remark)}
			if err := validateConfigItemFieldChange(ctx, configItemImportFields, next, existing); err != nil {
				return err
			}
			value := item.Value
			if item.IsSecret {
				value, err = encryptConfigCenterValue(ctx, tenantID, key, value)
				if err != nil {
					return err
				}
			}
			data := do.ConfigItem{
				Key: key, Value: value, ValueType: item.ValueType, IsSecret: item.IsSecret,
				Status: 1, Remark: strings.TrimSpace(item.Remark), UpdatedBy: userID,
			}
			if existing.Id > 0 {
				if _, err := tx.Model(dao.ConfigItem.Table()).Where(do.ConfigItem{TenantId: tenantID, Id: existing.Id}).Data(data).Update(); err != nil {
					return err
				}
			} else {
				data.Id = snowflake.GenID()
				data.TenantId = tenantID
				data.NamespaceId = namespaceID
				data.CreatedBy = userID
				if _, err := tx.Model(dao.ConfigItem.Table()).Data(data).Insert(); err != nil {
					return err
				}
			}
			changed++
		}
		if changed == 0 {
			return nil
		}
		if err := ensureNamespaceItemBytesTx(ctx, tx, tenantID, namespaceID, 0); err != nil {
			return err
		}
		return bumpNamespaceDraftVersion(tx, tenantID, namespaceID, userID)
	})
	return changed, err
}

// countNewConfigItemKeysTx 返回导入内容里命名空间尚不存在的配置键个数，同一个键在导入内容里重复出现只算一次。
func countNewConfigItemKeysTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64, items []model.ConfigCenterImportItem) (int, error) {
	keys := make(map[string]struct{}, len(items))
	for _, item := range items {
		keys[strings.TrimSpace(item.Key)] = struct{}{}
	}
	if len(keys) == 0 {
		return 0, nil
	}
	existing, err := tx.Model(dao.ConfigItem.Table()).Ctx(ctx).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID}).
		Where("deleted_at IS NULL").WhereIn("key", slices.Collect(maps.Keys(keys))).Fields("key").Array()
	if err != nil {
		return 0, err
	}
	return len(keys) - len(existing), nil
}

func (s *Service) ItemExport(ctx context.Context, namespaceID int64) ([]model.ConfigCenterImportItem, error) {
	items := make([]model.ConfigCenterImportItem, 0)
	err := dao.ConfigItem.Ctx(ctx).
		Where(do.ConfigItem{TenantId: tenantIDFromContext(ctx), NamespaceId: namespaceID, Status: 1}).
		Fields("key,value,value_type,is_secret,remark").Order("key ASC,id ASC").Scan(&items)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].IsSecret {
			items[i].Value = ""
		}
	}
	return items, nil
}

func (s *Service) Search(ctx context.Context, in model.ConfigCenterSearchInput) (*model.ConfigCenterSearchOutput, error) {
	var (
		tenantID       = tenantIDFromContext(ctx)
		page, pageSize = normalizePage(in.Page, in.PageSize)
		keyword        = strings.TrimSpace(in.Keyword)
	)
	buildModel := func() *gdb.Model {
		query := dao.ConfigItem.Ctx(ctx).As("i").
			InnerJoin("config_namespace n", "n.id=i.namespace_id AND n.tenant_id=i.tenant_id AND n.deleted_at IS NULL").
			InnerJoin("config_cluster c", "c.id=n.cluster_id AND c.tenant_id=i.tenant_id AND c.deleted_at IS NULL").
			InnerJoin("config_environment e", "e.id=c.environment_id AND e.tenant_id=i.tenant_id AND e.deleted_at IS NULL").
			InnerJoin("config_app a", "a.id=n.app_id AND a.tenant_id=i.tenant_id AND a.deleted_at IS NULL").
			Where("i.tenant_id", tenantID)
		if keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "i.key ILIKE ? OR (i.is_secret=FALSE AND i.value ILIKE ?)"), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
		}
		if in.AppId > 0 {
			query = query.Where("a.id", in.AppId)
		}
		return query
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	items := make([]model.ConfigCenterSearchItem, 0)
	if err = buildModel().
		Fields("a.app_id,a.name AS app_name,e.code AS environment,c.code AS cluster,n.id AS namespace_id,n.name AS namespace,i.key,i.value,i.value_type,i.is_secret,i.updated_at AS last_modified").
		Order("i.updated_at DESC").Limit((page-1)*pageSize, pageSize).Scan(&items); err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].IsSecret {
			items[i].Value = maskedSecretValue
		}
	}
	return &model.ConfigCenterSearchOutput{Items: items, Total: total}, nil
}

func (s *Service) namespaceFormat(ctx context.Context, tenantID string, namespaceID int64) (string, error) {
	var namespace struct {
		Format string `json:"format"`
	}
	if err := dao.ConfigNamespace.Ctx(ctx).Fields("format").Where(do.ConfigNamespace{TenantId: tenantID, Id: namespaceID}).Scan(&namespace); err != nil && !isConfigCenterNoRows(err) {
		return "", err
	}
	if namespace.Format == "" {
		return "", configCenterError("config_center.namespace_not_found")
	}
	return namespace.Format, nil
}

func validateItemForNamespace(format, key, valueType, value string, secret, keepSecret bool) error {
	if format == "properties" {
		if !itemKeyPattern.MatchString(key) {
			return configCenterError("config_center.item_key_invalid")
		}
	} else if key != "content" {
		return configCenterError("config_center.item_key_must_be_content")
	}
	if keepSecret {
		return nil
	}
	if secret && value == "" {
		return configCenterError("config_center.secret_value_required")
	}
	if err := validateConfigItemValueSize(value); err != nil {
		return err
	}
	// validateConfigCenterValue 返回的已经是按编码创建的报错，原样返回。
	if err := validateConfigCenterValue(valueType, value); err != nil {
		return err
	}
	switch format {
	case "json":
		if !json.Valid([]byte(value)) {
			return configCenterError("config_center.namespace_content_not_json")
		}
	case "yaml", "yml":
		var target any
		if err := yaml.Unmarshal([]byte(value), &target); err != nil {
			return configCenterError("config_center.namespace_content_not_yaml")
		}
	}
	return nil
}

func bumpNamespaceDraftVersion(tx gdb.TX, tenantID string, namespaceID, userID int64) error {
	result, err := tx.Model(dao.ConfigNamespace.Table()).
		Where(do.ConfigNamespace{TenantId: tenantID, Id: namespaceID}).
		Data(do.ConfigNamespace{DraftVersion: gdb.Raw("draft_version + 1"), UpdatedBy: userID}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return configCenterError("config_center.namespace_not_found")
	}
	return nil
}

func namespaceCurrentReleaseID(ctx context.Context, tenantID string, namespaceID int64) (int64, error) {
	var namespace struct {
		Id               int64 `json:"id"`
		CurrentReleaseId int64 `json:"current_release_id"`
	}
	if err := dao.ConfigNamespace.Ctx(ctx).Fields("id,current_release_id").Where(do.ConfigNamespace{TenantId: tenantID, Id: namespaceID}).Scan(&namespace); err != nil && !isConfigCenterNoRows(err) {
		return 0, err
	}
	if namespace.Id == 0 {
		return 0, configCenterError("config_center.namespace_not_found")
	}
	return namespace.CurrentReleaseId, nil
}

// publishedSnapshotItems 只取发布快照里这些配置键的条目（PostgreSQL jsonb_each），读取量随页大小而不是快照大小增长。
func publishedSnapshotItems(ctx context.Context, tenantID string, releaseID int64, keys []string) (configCenterSnapshot, error) {
	snapshot := make(configCenterSnapshot, len(keys))
	if releaseID == 0 || len(keys) == 0 {
		return snapshot, nil
	}
	var rows []struct {
		Key  string `json:"key"`
		Item string `json:"item"`
	}
	if err := dao.ConfigRelease.Ctx(ctx).Raw(
		"SELECT e.key, e.value::text AS item FROM "+dao.ConfigRelease.Table()+" r CROSS JOIN LATERAL jsonb_each(r.snapshot) e "+
			"WHERE r.tenant_id=? AND r.id=? AND e.key IN(?)", tenantID, releaseID, keys,
	).Scan(&rows); err != nil && !isConfigCenterNoRows(err) {
		return nil, err
	}
	for _, row := range rows {
		var item configCenterSnapshotItem
		if err := json.Unmarshal([]byte(row.Item), &item); err != nil {
			return nil, err
		}
		snapshot[row.Key] = item
	}
	return snapshot, nil
}

func decodeConfigCenterSnapshot(value *gjson.Json) (configCenterSnapshot, error) {
	if value == nil || value.IsNil() {
		return configCenterSnapshot{}, nil
	}
	var snapshot configCenterSnapshot
	if err := value.Scan(&snapshot); err != nil {
		return nil, err
	}
	if snapshot == nil {
		snapshot = configCenterSnapshot{}
	}
	return snapshot, nil
}

// decodeConfigCenterSnapshotJSON 把快照列的原始 JSON 直接解码成快照。
func decodeConfigCenterSnapshotJSON(raw []byte) (configCenterSnapshot, error) {
	snapshot := configCenterSnapshot{}
	if len(raw) == 0 {
		return snapshot, nil
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil, err
	}
	if snapshot == nil {
		snapshot = configCenterSnapshot{}
	}
	return snapshot, nil
}

func sortedSnapshotKeys(snapshot configCenterSnapshot) []string {
	keys := make([]string, 0, len(snapshot))
	for key := range snapshot {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
