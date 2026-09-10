package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/lib/pq"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/utility/batchids"
)

type sDeletedData struct{}

var deletedDataService = &sDeletedData{}

func DeletedData() *sDeletedData { return deletedDataService }

func deletedDataInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func authorizeDeletedData(ctx context.Context, key, action string) (deletedDataResource, error) {
	resource, ok := deletedDataResources[key]
	if !ok || (action != "list" && action != "restore" && action != "purge") {
		return deletedDataResource{}, deletedDataInputError("不支持的已删除数据操作")
	}
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 {
		return deletedDataResource{}, authSessionExpiredError()
	}
	if resource.platform && bizctx.TenantID(ctx) != consts.DefaultTenantId {
		return deletedDataResource{}, newProtectedPlatformPermissionError()
	}
	if deletedTargetGrant(ctx, key, action) {
		return resource, nil
	}
	for _, required := range deletedDataRequiredCodes(key, action) {
		allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{required})
		if err != nil {
			return deletedDataResource{}, err
		}
		if !allowed {
			return deletedDataResource{}, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无已删除数据操作权限")
		}
	}
	return resource, nil
}

func deletedDataRequiredCodes(key, action string) []string {
	codes := []string{key + ":deleted:list"}
	if action != "list" {
		codes = append(codes, key+":deleted:"+action)
	}
	return codes
}

func deletedDataQuery(ctx context.Context, tx gdb.TX, resource deletedDataResource, scope dataScopeContext) *gdb.Model {
	query := resource.query(ctx).TX(tx).Unscoped().As("d").WhereNotNull("d.deleted_at")
	if !resource.noTenant {
		query = query.Where("d.tenant_id", bizctx.TenantID(ctx))
	}
	if resource.filter != nil {
		query = resource.filter(query)
	}
	if strings.HasPrefix(resource.table, "job_") {
		return applyDeletedJobScope(ctx, tx, query, resource.table, scope)
	}
	if scope.Scope == DataScopeAll {
		return query
	}
	if resource.allScope {
		return query.Where("1 = 0")
	}
	if resource.table == "admin_dept" {
		ids := mergeDataScopeDeptIds([]int64{scope.DeptId}, scope.DeptTreeIds)
		if len(ids) == 0 {
			return query.Where("1 = 0")
		}
		return query.WhereIn("d.id", ids)
	}
	if resource.userColumn != "" || resource.deptColumn != "" {
		return applyDataScopeModelCondition(query, dataScopeColumns{
			Alias: "d", UserIdColumn: resource.userColumn, DeptIdColumn: resource.deptColumn,
		}, scope)
	}
	// Creator-based resources use a tenant-scoped subquery. Unscoped applies
	// only to deleted records, never to the users defining the current scope.
	creators := applyDataScopeModelCondition(dao.AdminUser.Ctx(ctx).TX(tx).
		Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}),
		dataScopeColumns{UserIdColumn: "id", DeptIdColumn: "dept_id"}, scope).Fields("id")
	return query.WhereIn("d.created_by", creators)
}

func (s *sDeletedData) List(ctx context.Context, input *model.DeletedDataListInput) (*model.DeletedDataListOutput, error) {
	if input == nil || input.Page < 1 || input.PageSize < 1 || input.PageSize > 100 || len([]rune(input.Keyword)) > 200 {
		return nil, deletedDataInputError("分页或查询条件无效")
	}
	output := &model.DeletedDataListOutput{Items: []model.DeletedDataItem{}}
	ctx, err := deletedTargetContext(ctx, input.Resource, "list", input.TargetTenantId)
	if err != nil {
		return nil, err
	}
	err = withDeletedDataTenant(ctx, func(ctx context.Context, tx gdb.TX) error {
		resource, err := authorizeDeletedData(ctx, input.Resource, "list")
		if err != nil {
			return err
		}
		policy, err := Role().CurrentFieldPolicy(ctx)
		if err != nil {
			return err
		}
		visible := []string{}
		for _, column := range resource.fields {
			if policy.Visible(fieldColumnRef(input.Resource, column)) {
				visible = append(visible, column)
			}
		}
		resource.fields = visible

		scope, err := currentDeletedDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := deletedDataQuery(ctx, tx, resource, scope)
		if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
			parts, args := []string{}, []any{}
			for _, field := range resource.fields {
				parts = append(parts, "d."+field+" ILIKE ?")
				args = append(args, "%"+keyword+"%")
			}
			if len(parts) == 0 {
				query = query.Where("FALSE")
			} else {
				query = query.Where("("+strings.Join(parts, " OR ")+")", args...)
			}
		}
		output.Total, err = query.Count()
		if err != nil {
			return err
		}
		fields := []string{"d.id", "d.deleted_at"}
		if !resource.noAudit {
			fields = append(fields, "d.deleted_by")
		}
		if resource.batch {
			fields = append(fields, "d.delete_batch_id")
		}
		if resource.table == "sys_dict_data" || resource.table == "cms_block" {
			fields = append(fields, "d.delete_parent_id")
		}
		for _, field := range resource.fields {
			fields = append(fields, "d."+field)
		}
		rows, err := query.Fields(strings.Join(fields, ",")).Order("d.deleted_at DESC, d.id DESC").
			Limit((input.Page-1)*input.PageSize, input.PageSize).All()
		if err != nil {
			return err
		}
		actorIDs := []int64{}
		for _, row := range rows {
			actorIDs = append(actorIDs, row["deleted_by"].Int64())
		}
		names := map[int64]string{}
		if len(actorIDs) > 0 {
			actors, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().
				Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).WhereIn("id", uniqueInt64s(actorIDs)).
				Fields("id, username").All()
			if err != nil {
				return err
			}
			for _, actor := range actors {
				names[actor["id"].Int64()] = actor["username"].String()
			}
		}
		for _, row := range rows {
			item := model.DeletedDataItem{Id: row["id"].String(), Values: map[string]string{},
				DeletedAt: row["deleted_at"].String(), DeletedBy: names[row["deleted_by"].Int64()]}
			if !policy.CanView(input.Resource, "deletedAt") {
				item.DeletedAt = ""
			}
			if !policy.CanView(input.Resource, "deletedBy") || !policy.CanView("system:user", "username") {
				item.DeletedBy = ""
			}
			item.RestoreBlockedReason = resource.restoreReason
			if (resource.table == "sys_dict_data" || resource.table == "cms_block") && row["delete_parent_id"].Int64() <= 0 {
				item.RestoreBlockedReason = "missingParentSnapshot"
			}
			item.PurgeBlockedReason = resource.purgeReason
			if resource.table == "sys_attachment" {
				pending, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: bizctx.TenantID(ctx), AttachmentId: row["id"].Int64()}).Where("purge_requested = TRUE OR status <> ?", attachmentQueueStatusDone).Fields("id").Limit(1).One()
				if err != nil {
					return err
				}
				if !pending.IsEmpty() {
					item.RestoreBlockedReason = "fileCleanup"
				}
			}
			if resource.batch && row["delete_batch_id"].Int64() <= 0 {
				item.RestoreBlockedReason = "missingDeletionBatch"
			}
			for _, field := range resource.fields {
				item.Values[field] = row[field].String()
			}
			output.Items = append(output.Items, item)
		}
		return nil
	})
	return output, deletedDataDBError(err)
}

var errDeletedDataPreview = errors.New("rollback lifecycle preview")

func (s *sDeletedData) Preview(ctx context.Context, input *model.DeletedDataMutationInput, action string) (*model.DeletedDataPreviewOutput, error) {
	return s.mutate(ctx, input, action, true)
}

func (s *sDeletedData) Restore(ctx context.Context, input *model.DeletedDataMutationInput) error {
	_, err := s.mutate(ctx, input, "restore", false)
	return err
}

func (s *sDeletedData) Purge(ctx context.Context, input *model.DeletedDataMutationInput) error {
	_, err := s.mutate(ctx, input, "purge", false)
	return err
}

func (s *sDeletedData) mutate(ctx context.Context, input *model.DeletedDataMutationInput, action string, preview bool) (*model.DeletedDataPreviewOutput, error) {
	if input == nil || len(input.Ids)+len(input.Keys) > 100 || (action != "restore" && action != "purge") {
		return nil, deletedDataInputError("操作参数无效")
	}
	ctx, targetErr := deletedTargetContext(ctx, input.Resource, action, input.TargetTenantId)
	if targetErr != nil {
		return nil, targetErr
	}
	if resource, ok := deletedDataResources[input.Resource]; ok && resource.stringID {
		return s.mutatePublic(ctx, input, action, preview)
	}
	if len(input.Keys) > 0 {
		if len(input.Ids) > 0 {
			return nil, deletedDataInputError("不能混用两种记录标识")
		}
		copyInput := *input
		copyInput.Ids = []int64{}
		for _, key := range input.Keys {
			id, err := strconv.ParseInt(key, 10, 64)
			if err != nil || id <= 0 {
				return nil, deletedDataInputError("记录标识无效")
			}
			copyInput.Ids = append(copyInput.Ids, id)
		}
		input = &copyInput
	}
	ids, err := batchids.NormalizeInt64(input.Ids)
	if err != nil {
		return nil, err
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if input.Resource == "system:attachment" && action == "restore" {
		ctx, err = verifyDeletedAttachments(ctx, ids)
		if err != nil {
			return nil, deletedDataDBError(err)
		}
	}
	output := &model.DeletedDataPreviewOutput{}
	err = withDeletedDataTenant(ctx, func(ctx context.Context, tx gdb.TX) error {
		return tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			resource, err := authorizeDeletedData(ctx, input.Resource, action)
			if err != nil {
				return err
			}
			if reason := deletedDataBlockedReason(resource, action); reason != "" {
				return deletedDataInputError(deletedDataReasonMessage(reason))
			}
			scope, err := currentDeletedDataScopeTx(ctx, tx)
			if err != nil {
				return err
			}
			if resource.table == "admin_user" {
				if err := lockEmployeeDirectoryTx(ctx, tx); err != nil {
					return err
				}
			}
			fields := deletedDataMutationFields(resource)
			rows, err := deletedDataQuery(ctx, tx, resource, scope).WhereIn("d.id", ids).
				Fields(strings.Join(fields, ",")).Order("d.id ASC").LockUpdate().All()
			if err != nil {
				return err
			}
			if len(rows) != len(ids) {
				return deletedDataInputError("部分记录不存在、未删除或不在授权范围内，请刷新后重试")
			}
			if action == "restore" && resource.table == "admin_user" {
				if err := ensureUserQuotaAvailableTx(ctx, tx, bizctx.TenantID(ctx), int64(len(rows))); err != nil {
					return err
				}
			}
			for _, row := range rows {
				id := row["id"].Int64()
				if err := validateDeletedDataProtection(ctx, tx, resource, row); err != nil {
					return err
				}
				if action == "restore" {
					if resource.batch && row["delete_batch_id"].Int64() <= 0 {
						return deletedDataInputError("旧删除记录缺少关联批次，无法保证完整恢复，请从备份恢复或重新配置")
					}
					if err := validateDeletedDataParents(ctx, tx, resource.table, row); err != nil {
						return err
					}
					if resource.table == "tenant_member_menu" {
						if err := validateMemberMenuPath(row["path"].String(), row["external"].Bool()); err != nil {
							return err
						}
					}
					if resource.table == "admin_menu" {
						if err := validateDeletedMenuPackageTx(ctx, tx, row); err != nil {
							return err
						}
					}
					if err := prepareDeletedDataRestorationTx(ctx, tx, resource, row); err != nil {
						return err
					}
					if err := clearDeletedBusinessRow(ctx, tx, resource, id); err != nil {
						return err
					}
					count, err := restoreDeletedPermissionRelations(ctx, tx, resource.table, id, row["delete_batch_id"].Int64())
					if err != nil {
						return err
					}
					output.RelatedCount += count
					if resource.table == "admin_user" {
						if err := bumpAdminSessionVersionTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
							return err
						}
					}
					if resource.table == "tenant_member" {
						if err := bumpMemberSessionVersionTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
							return err
						}
					}
				} else {
					if err := validateDeletedDataReferences(ctx, tx, resource.table, id, false); err != nil {
						return err
					}
					if resource.table == "sys_attachment" {
						if err := requestAttachmentPurgeTx(ctx, tx, id); err != nil {
							return err
						}
						output.Records++
						output.Deferred = true
						continue
					}
					if err := validateDeletedRelationPurgeTx(ctx, tx, resource, row); err != nil {
						return err
					}
					for _, relation := range deletedPermissionRelations(resource.table) {
						result, err := relation.query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where(relation.column, id).Delete()
						if err != nil {
							return err
						}
						n, err := result.RowsAffected()
						if err != nil {
							return err
						}
						output.RelatedCount += int(n)
					}
					if resource.table == "admin_user" {
						if err := purgeEmployeeAccountTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
							return err
						}
						if err := revokeUserIdentitiesTx(ctx, tx, bizctx.TenantID(ctx), id, true); err != nil {
							return err
						}
					}
					root := resource.query(ctx).TX(tx).Unscoped().Where("id", id).WhereNotNull("deleted_at")
					if !resource.noTenant {
						root = root.Where("tenant_id", bizctx.TenantID(ctx))
					}
					result, err := root.Delete()
					if err != nil {
						return err
					}
					n, err := result.RowsAffected()
					if err != nil {
						return err
					}
					if n != 1 {
						return deletedDataInputError("记录状态已变化，请刷新")
					}
				}
				output.Records++
			}
			if preview {
				return errDeletedDataPreview
			}
			return nil
		})
	})
	if preview && errors.Is(err, errDeletedDataPreview) {
		return output, nil
	}
	if err == nil && input.Resource == "system:user" {
		for _, id := range ids {
			cleanupAdminSessionCache(ctx, bizctx.TenantID(ctx), id)
		}
	}
	if err == nil && input.Resource == "member:tenant-member" {
		for _, id := range ids {
			Member().cleanupPortalMemberSessions(ctx, bizctx.TenantID(ctx), id)
		}
	}
	if err == nil && input.Resource == "system:cron" {
		for _, id := range ids {
			CronEngine().RemoveTask(ctx, id)
		}
	}
	if err == nil && input.Resource == "system:config" {
		if e := Config().applyRuntimeChange(ctx, "system.timezone"); e != nil {
			return output, e
		}
		if e := Config().applyRuntimeChange(ctx, "sys.log.module"); e != nil {
			return output, e
		}
	}
	return output, deletedDataDBError(err)
}

func deletedDataMutationFields(resource deletedDataResource) []string {
	fields := []string{"id"}
	fields = append(fields, resource.fields...)
	fields = append(fields, resource.mutationFields...)
	if resource.batch {
		fields = append(fields, "delete_batch_id")
	}
	for column := range tenantRestoreReferenceColumns[resource.table] {
		fields = append(fields, column)
	}
	switch resource.table {
	case "admin_user":
		fields = append(fields, "post_ids")
	case "admin_role":
		fields = append(fields, "code", "is_builtin", "data_scope", "field_permissions", "valid_from", "valid_until")
	case "admin_menu":
		fields = append(fields, "auth_code", "path", "name")
	case "tenant_member_menu":
		fields = append(fields, "path", "external")
	}
	fields = uniqueDeletedDataColumns(fields)
	for i := range fields {
		fields[i] = "d." + fields[i]
	}
	return fields
}

func prepareDeletedDataRestorationTx(ctx context.Context, tx gdb.TX, resource deletedDataResource, row gdb.Record) error {
	if resource.table == "admin_user" {
		if err := validateEmployeeAccountRestoreTx(ctx, tx, row["id"].Int64()); err != nil {
			return err
		}
	}
	if err := prepareDeletedBusinessRestorationTx(ctx, tx, resource, row); err != nil {
		return err
	}
	if resource.table == "admin_role" {
		var permissions []string
		if !row["field_permissions"].IsNil() {
			if err := json.Unmarshal([]byte(row["field_permissions"].String()), &permissions); err != nil {
				return deletedDataInputError("原角色字段权限无效")
			}
		}
		if err := validateFieldPermissionCodes(permissions); err != nil {
			return err
		}
		if hasFieldPermissionWildcard(permissions) {
			return deletedDataInputError("通配字段权限仅允许平台超级管理员角色")
		}
		var from, until *time.Time
		if !row["valid_from"].IsNil() {
			value := row["valid_from"].Time()
			from = &value
		}
		if !row["valid_until"].IsNil() {
			value := row["valid_until"].Time()
			until = &value
		}
		return validateRoleValidityWindow(from, until)
	}
	if resource.table != "admin_dept" && resource.table != "admin_menu" {
		return nil
	}
	level, path := 1, "0/"
	if pid := row["pid"].Int64(); pid > 0 {
		parent, err := resource.query(ctx).TX(tx).Where("tenant_id", bizctx.TenantID(ctx)).Where("id", pid).Fields("level,tree_path").LockUpdate().One()
		if err != nil {
			return err
		}
		if parent.IsEmpty() {
			return deletedDataInputError("上级记录已删除，请先恢复上级")
		}
		level = parent["level"].Int() + 1
		path = fmt.Sprintf("%s%d/", parent["tree_path"].String(), pid)
	}
	// The parent may have moved while this row was deleted. Rebuild derived
	// hierarchy fields to keep current department visibility and navigation valid.
	var values any = do.AdminMenu{Level: level, TreePath: path}
	if resource.table == "admin_dept" {
		values = do.AdminDept{Level: level, TreePath: path}
	}
	_, err := resource.query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", row["id"].Int64()).WhereNotNull("deleted_at").Data(values).Update()
	return err
}

func clearDeletedDataRow(ctx context.Context, tx gdb.TX, query func(context.Context) *gdb.Model, clearAudit any, id int64) error {
	m := query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).WhereNotNull("deleted_at")
	// Generated timestamp fields are typed pointers. SQL NULL is intentionally
	// written through the scalar ORM API, with metadata supplied through DOs.
	if _, err := m.Update(clearAudit); err != nil {
		return err
	}
	result, err := m.Data("deleted_at", gdb.Raw("NULL")).Update()
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return deletedDataInputError("记录状态已变化，请刷新")
	}
	return nil
}

func validateDeletedDataParents(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	columns := []string{}
	for column := range tenantRestoreReferenceColumns[table] {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	for _, column := range columns {
		id := row[column].Int64()
		if id <= 0 {
			continue
		}
		parent := tenantRestoreReferenceColumns[table][column]
		if _, ok := tenantScopedTableSet[parent]; !ok {
			return deletedDataInputError("恢复依赖尚未配置")
		}
		m := tx.Model(parent).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields("id").LockUpdate()
		if tenantOrphanParentMustBeActive(table, column, parent) {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.One()
		if err != nil {
			return err
		}
		if found.IsEmpty() {
			return deletedDataInputError("关联对象不存在或已删除，请先处理依赖后再恢复")
		}
	}
	if err := validateDeletedNaturalParentsTx(ctx, tx, table, row); err != nil {
		return err
	}
	if table == "admin_user" {
		for _, part := range strings.Split(row["post_ids"].String(), ",") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil || id <= 0 {
				return deletedDataInputError("原岗位关联无效，请先处理")
			}
			found, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: id, TenantId: bizctx.TenantID(ctx)}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if found.IsEmpty() {
				return deletedDataInputError("原岗位不存在或已删除")
			}
		}
	}
	return nil
}

// The metadata is a server-owned whitelist shared with backup integrity checks.
// Permanent deletion counts deleted children too: they may still be restored.
func validateDeletedDataReferences(ctx context.Context, tx gdb.TX, table string, id int64, activeOnly bool) error {
	owned := map[string]bool{}
	for _, relation := range deletedPermissionRelations(table) {
		owned[relation.table+"."+relation.column] = true
	}
	for _, relation := range tenantOrphanRelations() {
		// Identity tombstones deliberately outlive a hard-deleted account; the purge path nulls this binding.
		if table == "admin_user" && (relation.ChildTable == "admin_external_identity" || relation.ChildTable == "admin_employee") && relation.ChildColumn == "user_id" {
			continue
		}
		if table == "sys_attachment" && relation.ChildTable == "sys_attachment_delete_queue" {
			continue
		}
		if relation.ParentTable != table || owned[relation.ChildTable+"."+relation.ChildColumn] {
			continue
		}
		if activeOnly && !relation.ParentMustBeActive {
			continue
		}
		if activeOnly && (relation.ChildTable == "config_release_message" || relation.ChildTable == "config_instance") {
			continue
		}
		var value any = id
		if relation.TextReference {
			parent, err := tx.Model(table).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields(relation.ParentColumn).One()
			if err != nil {
				return err
			}
			value = parent[relation.ParentColumn].String()
		}
		m := tx.Model(relation.ChildTable).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where(relation.ChildColumn, value).Fields("id").Limit(1).LockUpdate()
		if relation.TextReference {
			// Deleted children with a snapshot are checked by the ID relation.
			// Incomplete snapshots cannot release the natural-key reference.
			m = m.Where("deleted_at IS NULL OR delete_parent_id IS NULL")
		}
		if activeOnly && relation.ChildSoftDelete {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return deletedDataInputError("仍有依赖该记录的数据，请先处理关联记录")
		}
	}
	if table == "sms_variable" {
		variable, err := dao.SmsVariable.Ctx(ctx).TX(tx).Unscoped().Where(do.SmsVariable{TenantId: bizctx.TenantID(ctx), Id: id}).Fields("code").One()
		if err != nil {
			return err
		}
		query := dao.SmsTemplate.Ctx(ctx).TX(tx).Unscoped().Where(do.SmsTemplate{TenantId: bizctx.TenantID(ctx)}).Where("content ~ ?", `\{\{[[:space:]]*`+regexp.QuoteMeta(variable["code"].String())+`[[:space:]]*\}\}`).Fields("id").Limit(1).LockUpdate()
		if activeOnly {
			query = query.WhereNull("deleted_at")
		}
		found, err := query.One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return deletedDataInputError("短信变量仍被模板或可恢复模板使用")
		}
	}
	if table == "admin_post" {
		m := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).
			Where("? = ANY(string_to_array(regexp_replace(post_ids, '[[:space:]]', '', 'g'), ','))", strconv.FormatInt(id, 10)).Fields("id").Limit(1).LockUpdate()
		if activeOnly {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return deletedDataInputError("岗位仍被用户使用，请先调整用户岗位")
		}
	}
	return nil
}

func validateDeletedRelationPurgeTx(ctx context.Context, tx gdb.TX, resource deletedDataResource, row gdb.Record) error {
	for _, relation := range deletedPermissionRelations(resource.table) {
		// A binding owned by another root's deletion batch is needed to verify
		// that root's complete recovery. Purging it would silently lose grants.
		found, err := relation.query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).
			Where(relation.column, row["id"].Int64()).
			Where("deleted_at IS NULL OR (delete_batch_id IS NOT NULL AND delete_batch_id <> ?)", row["delete_batch_id"].Int64()).
			Fields("id").Limit(1).LockUpdate().One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return deletedDataInputError("仍有有效关联或其他记录待恢复的关联，请先处理另一端记录")
		}
	}
	return nil
}

func validateDeletedDataProtection(ctx context.Context, tx gdb.TX, resource deletedDataResource, row gdb.Record) error {
	if resource.table == "admin_user" {
		superRoleID, err := lockPlatformSuperAdminRoleTx(ctx, tx, bizctx.TenantID(ctx))
		if err != nil {
			return err
		}
		if superRoleID > 0 {
			count, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Unscoped().
				Where(do.AdminUserRole{TenantId: bizctx.TenantID(ctx), UserId: row["id"].Int64(), RoleId: superRoleID}).
				Where("delete_batch_id", row["delete_batch_id"].Int64()).WhereNotNull("deleted_at").Count()
			if err != nil {
				return err
			}
			if err := validatePlatformSuperAdminMutationActor(ctx, bizctx.TenantID(ctx), bizctx.UserID(ctx), superRoleID, count > 0); err != nil {
				return err
			}
		}
	}
	if resource.table == "admin_role" {
		if row["is_builtin"].Bool() || isReservedRoleCode(row["code"].String()) {
			return deletedDataInputError("系统内置角色需通过专用管理流程处理")
		}
		if err := ensureRoleDataScopeAssignable(ctx, row["data_scope"].Int(), nil); err != nil {
			return err
		}
	}
	if resource.table == "admin_menu" && bizctx.TenantID(ctx) != consts.DefaultTenantId && isProtectedPlatformMenuRow(row["auth_code"].String(), row["path"].String()) {
		return newProtectedPlatformPermissionError()
	}
	return nil
}

func restoreDeletedPermissionRelations(ctx context.Context, tx gdb.TX, parent string, id, batch int64) (int, error) {
	if batch <= 0 {
		return 0, nil
	}
	count := 0
	for _, relation := range deletedPermissionRelations(parent) {
		fields := []string{"id"}
		for column := range tenantRestoreReferenceColumns[relation.table] {
			fields = append(fields, column)
		}
		rows, err := relation.query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).
			Where(relation.column, id).Where("delete_batch_id", batch).WhereNotNull("deleted_at").Fields(strings.Join(fields, ",")).Order("id ASC").LockUpdate().All()
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			if err := validateDeletedDataParents(ctx, tx, relation.table, row); err != nil {
				return 0, err
			}
			if hook := deletedRestoreHooks[relation.table]; hook != nil {
				if err := hook(ctx, tx, row); err != nil {
					return 0, err
				}
			} else if relation.table == "agent_configuration" || relation.table == "job_dependency" {
				return 0, deletedDataInputError("所属业务恢复处理器尚未加载")
			}

			if roleID := row["role_id"].Int64(); relation.table == "admin_user_role" && roleID > 0 {
				superRoleID, err := lockPlatformSuperAdminRoleTx(ctx, tx, bizctx.TenantID(ctx))
				if err != nil {
					return 0, err
				}
				if err := validatePlatformSuperAdminMutationActor(ctx, bizctx.TenantID(ctx), bizctx.UserID(ctx), superRoleID, roleID == superRoleID && superRoleID > 0); err != nil {
					return 0, err
				}
			}
			if deptID := row["dept_id"].Int64(); deptID > 0 {
				if err := ensureDeptScopeGrantAssignable(ctx, []int64{deptID}); err != nil {
					return 0, err
				}
			}
			if menuID := row["menu_id"].Int64(); relation.table == "admin_role_menu" && menuID > 0 {
				if err := ensureTenantMenuIdsAssignableTx(ctx, tx, bizctx.TenantID(ctx), []int64{menuID}); err != nil {
					return 0, err
				}
			}
			if err := clearDeletedDataRow(ctx, tx, relation.query, relation.clearAudit(), row["id"].Int64()); err != nil {
				return 0, err
			}
			count++
		}
	}
	return count, nil
}

func deletedDataDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgError *pq.Error
	if errors.As(err, &pgError) {
		if pgError.Code == "23505" {
			return deletedDataInputError("业务标识或关联关系已被占用，无法恢复；请先处理冲突")
		}
		return &deletedDataDatabaseError{cause: err}
	}
	return err
}

type deletedDataDatabaseError struct{ cause error }

func (e *deletedDataDatabaseError) Error() string { return "数据操作失败，请刷新后重试" }
func (e *deletedDataDatabaseError) Unwrap() error { return e.cause }
