package recycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/genfield"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/portalread"
	recyclecatalog "vogo/internal/library/recyclecatalog"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membermenu "vogo/internal/service/member/menuaccess"
	membersessions "vogo/internal/service/member/sessioncache"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	systemdict "vogo/internal/service/system/dict"
	systemguard "vogo/internal/service/system/guard"
	systemorg "vogo/internal/service/system/org"
	systemrole "vogo/internal/service/system/role"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	"vogo/utility/viewtime"
)

type Service struct{}

func New() *Service { return &Service{} }

func authorizeDeletedData(ctx context.Context, key, action string) (recyclecatalog.DeletedDataResource, error) {
	resource, ok := recyclecatalog.DeletedDataResources[key]
	if !ok || (action != "list" && action != "restore" && action != "purge") {
		return recyclecatalog.DeletedDataResource{}, inputerror.Invalid("recycle.action_unsupported")
	}
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 {
		return recyclecatalog.DeletedDataResource{}, systemaccess.AuthSessionExpiredError()
	}
	if resource.Platform && bizctx.TenantID(ctx) != consts.DefaultTenantId {
		return recyclecatalog.DeletedDataResource{}, systemaccess.NewProtectedPlatformPermissionError()
	}
	if deletedTargetGrant(ctx, key, action) {
		return resource, nil
	}
	for _, required := range deletedDataRequiredCodes(key, action) {
		allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{required})
		if err != nil {
			return recyclecatalog.DeletedDataResource{}, err
		}
		if !allowed {
			return recyclecatalog.DeletedDataResource{}, inputerror.New(consts.CodeNoPermission, "recycle.forbidden")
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

func deletedDataQuery(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, scope systemaccess.DataScopeContext) *gdb.Model {
	return scopedResourceQuery(ctx, tx, resource, scope).WhereNotNull("d.deleted_at")
}

// scopedResourceQuery 共用资源过滤和数据范围。调用方明确限制活动记录或已删除记录。
func scopedResourceQuery(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, scope systemaccess.DataScopeContext) *gdb.Model {
	query := resource.Query(ctx).TX(tx).Unscoped().As("d")
	if !resource.NoTenant {
		query = query.Where("d.tenant_id", bizctx.TenantID(ctx))
	}
	if resource.Filter != nil {
		query = resource.Filter(query)
	}
	if scoped, handled := applyDeletedScopeHook(ctx, tx, query, resource.Table, scope); handled {
		return scoped
	}
	if scope.Scope == systemaccess.DataScopeAll {
		return query
	}
	if resource.AllScope {
		return query.Where("1 = 0")
	}
	if resource.Table == "admin_dept" {
		ids := systemaccess.MergeDataScopeDeptIds([]int64{scope.DeptId}, scope.DeptTreeIds)
		if len(ids) == 0 {
			return query.Where("1 = 0")
		}
		return query.WhereIn("d.id", ids)
	}
	if resource.UserColumn != "" || resource.DeptColumn != "" {
		return systemaccess.ApplyDataScopeModelCondition(query, systemaccess.DataScopeColumns{
			Alias: "d", UserIdColumn: resource.UserColumn, DeptIdColumn: resource.DeptColumn,
		}, scope)
	}
	// Creator-based resources use a tenant-scoped subquery. Unscoped applies
	// only to the target resource, never to the users defining the current scope.
	creators := systemaccess.ApplyDataScopeModelCondition(dao.AdminUser.Ctx(ctx).TX(tx).
		Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}),
		systemaccess.DataScopeColumns{UserIdColumn: "id", DeptIdColumn: "dept_id"}, scope).Fields("id")
	return query.WhereIn("d.created_by", creators)
}

func visibleResourceFields(key string, resource recyclecatalog.DeletedDataResource, policy fieldpolicy.Policy) []string {
	visible := []string{}
	for _, column := range resource.Fields {
		if policy.Visible(systemaccess.FieldColumnRef(key, column)) {
			visible = append(visible, column)
		}
	}
	return visible
}

func searchResourceFields(ctx context.Context, query *gdb.Model, resource recyclecatalog.DeletedDataResource, keyword string) *gdb.Model {
	if keyword := strings.TrimSpace(keyword); keyword != "" {
		parts, args := []string{}, []any{}
		for _, field := range resource.Fields {
			if paramsColumn, translated := resource.TextParams[field]; translated {
				if paramsColumn != "" {
					paramsColumn = "d." + paramsColumn
				}
				condition, conditionArgs := i18n.SearchCondition(ctx, "d."+field, paramsColumn, i18n.Keys(nil), keyword)
				parts = append(parts, condition)
				args = append(args, conditionArgs...)
				continue
			}
			if names, coded := resource.CodeNames[field]; coded {
				condition, conditionArgs := i18n.CodeSearchCondition(ctx, "d."+field, names, keyword)
				parts = append(parts, condition)
				args = append(args, conditionArgs...)
				continue
			}
			parts = append(parts, "d."+field+" ILIKE ?")
			args = append(args, pgmodel.LikeContains(keyword))
		}
		if len(parts) == 0 {
			query = query.Where("FALSE")
		} else {
			query = query.Where("("+strings.Join(parts, " OR ")+")", args...)
		}
	}
	return query
}

func appendResourceFields(fields []string, resource recyclecatalog.DeletedDataResource) []string {
	for _, field := range resource.Fields {
		fields = append(fields, "d."+field)
		if paramsColumn := resource.TextParams[field]; paramsColumn != "" {
			fields = append(fields, "d."+paramsColumn+" AS "+field+"_text_params")
		}
	}
	return fields
}

func resourceValues(ctx context.Context, row gdb.Record, resource recyclecatalog.DeletedDataResource) map[string]string {
	values := make(map[string]string, len(resource.Fields))
	for _, field := range resource.Fields {
		values[field] = row[field].String()
		if _, translated := resource.TextParams[field]; translated {
			values[field] = i18n.Stored(ctx, values[field], row[field+"_text_params"].String())
		} else if names, coded := resource.CodeNames[field]; coded {
			values[field] = i18n.CodeName(ctx, names, values[field])
		} else if resource.RichText[field] {
			values[field] = genfield.Summary(values[field])
		}
	}
	return values
}

func (s *Service) List(ctx context.Context, input *model.DeletedDataListInput) (*model.DeletedDataListOutput, error) {
	if input == nil || input.Page < 1 || input.PageSize < 1 || input.PageSize > 100 || len([]rune(input.Keyword)) > 200 {
		return nil, inputerror.Invalid("recycle.query_invalid")
	}
	output := &model.DeletedDataListOutput{Items: []model.DeletedDataItem{}, ViewMode: systemconfig.New().DeletedDataViewMode()}
	ctx, err := deletedTargetContext(ctx, input.Resource, "list", input.TargetTenantId)
	if err != nil {
		return nil, err
	}
	err = withDeletedDataTenant(ctx, func(ctx context.Context, tx gdb.TX) error {
		resource, err := authorizeDeletedData(ctx, input.Resource, "list")
		if err != nil {
			return err
		}
		policy, err := systemaccess.CurrentFieldPolicy(ctx)
		if err != nil {
			return err
		}
		resource.Fields = visibleResourceFields(input.Resource, resource, policy)

		scope, err := currentDeletedDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := deletedDataQuery(ctx, tx, resource, scope)
		query = searchResourceFields(ctx, query, resource, input.Keyword)
		output.Total, err = query.Count()
		if err != nil {
			return err
		}
		fields := []string{"d.id", "d.deleted_at"}
		if !resource.NoAudit {
			fields = append(fields, "d.deleted_by")
		}
		if resource.Batch {
			fields = append(fields, "d.delete_batch_id")
		}
		if resource.Table == "sys_dict_data" {
			fields = append(fields, "d.delete_parent_id")
		}
		fields = appendResourceFields(fields, resource)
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
				Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).WhereIn("id", batchids.UniqueInt64s(actorIDs)).
				Fields("id, username").All()
			if err != nil {
				return err
			}
			for _, actor := range actors {
				names[actor["id"].Int64()] = actor["username"].String()
			}
		}
		for _, row := range rows {
			item := model.DeletedDataItem{Id: row["id"].String(), Values: resourceValues(ctx, row, resource),
				DeletedAt: viewtime.Format(row["deleted_at"].GTime()), DeletedBy: names[row["deleted_by"].Int64()]}
			if !policy.CanView(input.Resource, "deletedAt") {
				item.DeletedAt = ""
			}
			if !policy.CanView(input.Resource, "deletedBy") || !policy.CanView("system:user", "username") {
				item.DeletedBy = ""
			}
			item.RestoreBlockedReason = resource.RestoreReason
			if (resource.Table == "sys_dict_data") && row["delete_parent_id"].Int64() <= 0 {
				item.RestoreBlockedReason = "missingParentSnapshot"
			}
			item.PurgeBlockedReason = resource.PurgeReason
			if resource.Table == "sys_attachment" {
				pending, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: bizctx.TenantID(ctx), AttachmentId: row["id"].Int64()}).Where("purge_requested = TRUE OR status <> ?", systemattachment.AttachmentQueueStatusDone).Fields("id").Limit(1).One()
				if err != nil {
					return err
				}
				if !pending.IsEmpty() {
					item.RestoreBlockedReason = "fileCleanup"
				}
			}
			if resource.Batch && row["delete_batch_id"].Int64() <= 0 {
				item.RestoreBlockedReason = "missingDeletionBatch"
			}
			output.Items = append(output.Items, item)
		}
		return nil
	})
	return output, deletedDataDBError(err)
}

var errDeletedDataPreview = errors.New("rollback lifecycle preview")

func (s *Service) Preview(ctx context.Context, input *model.DeletedDataMutationInput, action string) (*model.DeletedDataPreviewOutput, error) {
	return s.mutate(ctx, input, action, true)
}

func (s *Service) Restore(ctx context.Context, input *model.DeletedDataMutationInput) error {
	_, err := s.mutate(ctx, input, "restore", false)
	// 恢复的字典重新生效，清除字典选项缓存。
	if err == nil && (input.Resource == "system:dict-type" || input.Resource == "system:dict-data") {
		systemdict.InvalidateDictOptions(ctx, bizctx.TenantID(ctx))
	}
	// 恢复的文章、文档和文档分类会重新出现在官网上。
	if err == nil && strings.HasPrefix(input.Resource, "cms:") {
		portalread.Invalidate(ctx, bizctx.TenantID(ctx))
	}
	return err
}

func (s *Service) Purge(ctx context.Context, input *model.DeletedDataMutationInput) error {
	_, err := s.mutate(ctx, input, "purge", false)
	return err
}

func (s *Service) mutate(ctx context.Context, input *model.DeletedDataMutationInput, action string, preview bool) (*model.DeletedDataPreviewOutput, error) {
	if input == nil || len(input.Ids)+len(input.Keys) > 100 || (action != "restore" && action != "purge") {
		return nil, inputerror.Invalid("recycle.params_invalid")
	}
	ctx, targetErr := deletedTargetContext(ctx, input.Resource, action, input.TargetTenantId)
	if targetErr != nil {
		return nil, targetErr
	}
	if resource, ok := recyclecatalog.DeletedDataResources[input.Resource]; ok && resource.StringID {
		return s.mutatePublic(ctx, input, action, preview)
	}
	if len(input.Keys) > 0 {
		if len(input.Ids) > 0 {
			return nil, inputerror.Invalid("recycle.mixed_ids")
		}
		copyInput := *input
		copyInput.Ids = []int64{}
		for _, key := range input.Keys {
			id, err := strconv.ParseInt(key, 10, 64)
			if err != nil || id <= 0 {
				return nil, inputerror.Invalid("recycle.record_id_invalid")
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
				return inputerror.Invalid(deletedDataReasonMessage(reason))
			}
			scope, err := currentDeletedDataScopeTx(ctx, tx)
			if err != nil {
				return err
			}
			if resource.Table == "admin_user" {
				if err := systemorg.LockEmployeeDirectoryTx(ctx, tx); err != nil {
					return err
				}
			}
			if action == "restore" && !preview && (resource.Table == "admin_menu" || resource.Table == "admin_dept" || resource.Table == "tenant_member_menu") {
				if err := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), resource.Table); err != nil {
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
				return inputerror.Invalid("recycle.records_unavailable_refresh")
			}
			if action == "restore" && resource.Table == "admin_user" {
				if err := systemguard.EnsureUserQuotaAvailableTx(ctx, tx, bizctx.TenantID(ctx), int64(len(rows))); err != nil {
					return err
				}
			}
			for _, row := range rows {
				id := row["id"].Int64()
				if err := validateDeletedDataProtection(ctx, tx, resource, row); err != nil {
					return err
				}
				if action == "restore" {
					if resource.Batch && row["delete_batch_id"].Int64() <= 0 {
						return inputerror.Invalid("recycle.batch_missing")
					}
					if err := validateDeletedDataParents(ctx, tx, resource.Table, row); err != nil {
						return err
					}
					if resource.Table == "tenant_member_menu" {
						if err := membermenu.ValidateMemberMenuPath(row["path"].String(), row["external"].Bool()); err != nil {
							return err
						}
					}
					if resource.Table == "admin_menu" {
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
					if resource.Table == "sys_attachment" {
						if err := systemattachment.RecordAttachmentRestoredTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
							return err
						}
					}
					count, err := restoreDeletedPermissionRelations(ctx, tx, resource.Table, id, row["delete_batch_id"].Int64())
					if err != nil {
						return err
					}
					output.RelatedCount += count
					if resource.Table == "admin_user" {
						if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
							return err
						}
					}
					if resource.Table == "tenant_member" {
						if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
							return err
						}
					}
				} else {
					if err := relations.ValidateDeletedDataReferences(ctx, tx, resource.Table, id, false); err != nil {
						return err
					}
					if resource.Table == "sys_attachment" {
						if err := systemattachment.RequestAttachmentPurgeTx(ctx, tx, id); err != nil {
							return err
						}
						output.Records++
						output.Deferred = true
						continue
					}
					if err := validateDeletedRelationPurgeTx(ctx, tx, resource, row); err != nil {
						return err
					}
					for _, relation := range recyclecatalog.DeletedPermissionRelations(resource.Table) {
						result, err := relation.Query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where(relation.Column, id).Delete()
						if err != nil {
							return err
						}
						n, err := result.RowsAffected()
						if err != nil {
							return err
						}
						output.RelatedCount += int(n)
					}
					if resource.Table == "admin_user" {
						if err := systemorg.PurgeEmployeeAccountTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
							return err
						}
						if err := systemguard.RevokeUserIdentitiesTx(ctx, tx, bizctx.TenantID(ctx), id, true); err != nil {
							return err
						}
					}
					root := resource.Query(ctx).TX(tx).Unscoped().Where("id", id).WhereNotNull("deleted_at")
					if !resource.NoTenant {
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
						return inputerror.Invalid("recycle.record_changed_refresh")
					}
				}
				output.Records++
			}
			if action == "restore" && resource.Table == "admin_dept" {
				if err := systemorg.EnsureDeptCapacityTx(ctx, tx, bizctx.TenantID(ctx)); err != nil {
					return err
				}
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
			systemsession.CleanupAdminSessionCache(ctx, bizctx.TenantID(ctx), id)
		}
	}
	if err == nil && input.Resource == "member:tenant-member" {
		for _, id := range ids {
			membersessions.Cleanup(ctx, bizctx.TenantID(ctx), id)
		}
	}
	return output, deletedDataDBError(err)
}

func deletedDataMutationFields(resource recyclecatalog.DeletedDataResource) []string {
	fields := []string{"id"}
	fields = append(fields, resource.Fields...)
	fields = append(fields, resource.MutationFields...)
	if resource.Batch {
		fields = append(fields, "delete_batch_id")
	}
	for column := range relations.TenantReferenceColumns[resource.Table] {
		fields = append(fields, column)
	}
	switch resource.Table {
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

func prepareDeletedDataRestorationTx(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, row gdb.Record) error {
	if resource.Table == "admin_user" {
		if err := systemorg.ValidateEmployeeAccountRestoreTx(ctx, tx, row["id"].Int64()); err != nil {
			return err
		}
	}
	if err := prepareDeletedBusinessRestorationTx(ctx, tx, resource, row); err != nil {
		return err
	}
	if resource.Table == "admin_role" {
		var permissions []string
		if !row["field_permissions"].IsNil() {
			if err := json.Unmarshal([]byte(row["field_permissions"].String()), &permissions); err != nil {
				return inputerror.Invalid("recycle.role_field_permissions_invalid")
			}
		}
		if err := systemaccess.ValidateFieldPermissionCodes(permissions); err != nil {
			return err
		}
		if systemaccess.HasFieldPermissionWildcard(permissions) {
			return inputerror.Invalid("recycle.wildcard_field_permission_forbidden")
		}
		if err := systemguard.ValidateRoleRestoreGrantsTx(ctx, tx, permissions); err != nil {
			return err
		}
		// 身份源映射在角色删除后仍保留，恢复角色会让映射重新把它授给命中的所有账号。
		if err := systemrole.EnsureMappedRolesExpandableTx(ctx, tx, []int64{row["id"].Int64()}); err != nil {
			return err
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
		return systemaccess.ValidateRoleValidityWindow(from, until)
	}
	if resource.Table != "admin_dept" && resource.Table != "admin_menu" {
		return nil
	}
	level, path := 1, "0/"
	if pid := row["pid"].Int64(); pid > 0 {
		parent, err := resource.Query(ctx).TX(tx).Where("tenant_id", bizctx.TenantID(ctx)).Where("id", pid).Fields("level,tree_path").LockUpdate().One()
		if err != nil {
			return err
		}
		if parent.IsEmpty() {
			return inputerror.Invalid("recycle.parent_deleted")
		}
		level = parent["level"].Int() + 1
		path = fmt.Sprintf("%s%d/", parent["tree_path"].String(), pid)
	}
	// The parent may have moved while this row was deleted. Rebuild derived
	// hierarchy fields to keep current department visibility and navigation valid.
	var values any = do.AdminMenu{Level: level, TreePath: path}
	if resource.Table == "admin_dept" {
		values = do.AdminDept{Level: level, TreePath: path}
	}
	_, err := resource.Query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", row["id"].Int64()).WhereNotNull("deleted_at").Data(values).Update()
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
		return inputerror.Invalid("recycle.record_changed_refresh")
	}
	return nil
}

func validateDeletedDataParents(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	columns := []string{}
	for column := range relations.TenantReferenceColumns[table] {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	for _, column := range columns {
		if relations.IsArrayReference(table, column) {
			if row[column] == nil || row[column].IsNil() {
				continue
			}
			var ids []string
			if err := json.Unmarshal(row[column].Bytes(), &ids); err != nil || ids == nil {
				return inputerror.Invalid("recycle.dependency_missing")
			}
			if err := relations.LockReferenceParentsTx(ctx, tx, table, relations.ReferenceValue{Column: column, Array: ids, MissingKey: "recycle.dependency_missing"}); err != nil {
				return err
			}
			continue
		}
		id := row[column].Int64()
		if id <= 0 {
			continue
		}
		parent := relations.TenantReferenceColumns[table][column]
		if !tenancy.IsTenantScopedTable(parent) {
			return inputerror.Invalid("recycle.dependency_unconfigured")
		}
		m := tx.Model(parent).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields("id").LockUpdate()
		if relations.TenantOrphanParentMustBeActive(table, column, parent) {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.One()
		if err != nil {
			return err
		}
		if found.IsEmpty() {
			return inputerror.Invalid("recycle.dependency_missing")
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
				return inputerror.Invalid("recycle.post_link_invalid")
			}
			found, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: id, TenantId: bizctx.TenantID(ctx)}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if found.IsEmpty() {
				return inputerror.Invalid("recycle.post_missing")
			}
		}
	}
	return nil
}

func validateDeletedRelationPurgeTx(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, row gdb.Record) error {
	for _, relation := range recyclecatalog.DeletedPermissionRelations(resource.Table) {
		// A binding owned by another root's deletion batch is needed to verify
		// that root's complete recovery. Purging it would silently lose grants.
		found, err := relation.Query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).
			Where(relation.Column, row["id"].Int64()).
			Where("deleted_at IS NULL OR (delete_batch_id IS NOT NULL AND delete_batch_id <> ?)", row["delete_batch_id"].Int64()).
			Fields("id").Limit(1).LockUpdate().One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return inputerror.Invalid("recycle.relation_conflict")
		}
	}
	return nil
}

func validateDeletedDataProtection(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, row gdb.Record) error {
	if resource.Table == "admin_user" {
		superRoleID, err := systemguard.LockPlatformSuperAdminRoleTx(ctx, tx, bizctx.TenantID(ctx))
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
			if err := systemguard.ValidatePlatformSuperAdminMutationActor(ctx, bizctx.TenantID(ctx), bizctx.UserID(ctx), superRoleID, count > 0); err != nil {
				return err
			}
		}
	}
	if resource.Table == "admin_role" {
		if row["is_builtin"].Bool() || systemrole.IsReservedRoleCode(row["code"].String()) {
			return inputerror.Invalid("recycle.builtin_role")
		}
		if err := systemaccess.EnsureRoleDataScopeAssignable(ctx, row["data_scope"].Int(), nil); err != nil {
			return err
		}
		menuIDs, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Unscoped().
			Where(do.AdminRoleMenu{TenantId: bizctx.TenantID(ctx), RoleId: row["id"].Int64()}).
			Where("delete_batch_id", row["delete_batch_id"].Int64()).WhereNotNull("deleted_at").Fields("menu_id").Array()
		if err != nil {
			return err
		}
		if err := systemguard.ValidateMenuGrantRestoreTx(ctx, tx, gconv.Int64s(menuIDs)); err != nil {
			return err
		}
	}
	if resource.Table == "admin_menu" && bizctx.TenantID(ctx) != consts.DefaultTenantId && systemaccess.IsProtectedPlatformMenuRow(row["auth_code"].String(), row["path"].String()) {
		return systemaccess.NewProtectedPlatformPermissionError()
	}
	return nil
}

func restoreDeletedPermissionRelations(ctx context.Context, tx gdb.TX, parent string, id, batch int64) (int, error) {
	if batch <= 0 {
		return 0, nil
	}
	count := 0
	for _, relation := range recyclecatalog.DeletedPermissionRelations(parent) {
		fields := []string{"id"}
		for column := range relations.TenantReferenceColumns[relation.Table] {
			fields = append(fields, column)
		}
		rows, err := relation.Query(ctx).TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).
			Where(relation.Column, id).Where("delete_batch_id", batch).WhereNotNull("deleted_at").Fields(strings.Join(fields, ",")).Order("id ASC").LockUpdate().All()
		if err != nil {
			return 0, err
		}
		if relation.Table == "admin_role_menu" {
			// 恢复角色与菜单的关联等同于重新给角色添加菜单，与恢复角色一样要求操作人现在就拥有这些菜单；
			// 在恢复任何一条关联之前整体检查，结果不受恢复顺序影响。
			if err := systemguard.ValidateMenuGrantRestoreTx(ctx, tx, gconv.Int64s(rows.Array("menu_id"))); err != nil {
				return 0, err
			}
		}
		if relation.Table == "admin_role_menu" || relation.Table == "admin_role_dept" {
			// 恢复菜单、部门关联会扩大这些角色，被身份源映射的角色需要全部数据范围。
			if err := systemrole.EnsureMappedRolesExpandableTx(ctx, tx, gconv.Int64s(rows.Array("role_id"))); err != nil {
				return 0, err
			}
		}
		for _, row := range rows {
			if err := validateDeletedDataParents(ctx, tx, relation.Table, row); err != nil {
				return 0, err
			}
			if hook := deletedRestoreHooks[relation.Table]; hook != nil {
				if err := hook(ctx, tx, row); err != nil {
					return 0, err
				}
			} else if relation.Table == "agent_configuration" || relation.Table == "job_dependency" {
				return 0, inputerror.Invalid("recycle.module_handler_missing")
			}

			if roleID := row["role_id"].Int64(); relation.Table == "admin_user_role" && roleID > 0 {
				if err := systemguard.ValidateRoleGrantRestoreTx(ctx, tx, row["user_id"].Int64(), roleID); err != nil {
					return 0, err
				}
			}
			if deptID := row["dept_id"].Int64(); deptID > 0 {
				if err := systemaccess.EnsureDeptScopeGrantAssignable(ctx, []int64{deptID}); err != nil {
					return 0, err
				}
			}
			if menuID := row["menu_id"].Int64(); relation.Table == "admin_role_menu" && menuID > 0 {
				if err := systemaccess.EnsureTenantMenuIdsAssignableTx(ctx, tx, bizctx.TenantID(ctx), []int64{menuID}); err != nil {
					return 0, err
				}
			}
			if err := clearDeletedDataRow(ctx, tx, relation.Query, relation.ClearAudit(), row["id"].Int64()); err != nil {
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
			return inputerror.Invalid("recycle.unique_conflict")
		}
		return &deletedDataDatabaseError{cause: err}
	}
	return err
}

type deletedDataDatabaseError struct{ cause error }

func (e *deletedDataDatabaseError) Error() string { return "数据操作失败，请刷新后重试" }
func (e *deletedDataDatabaseError) Unwrap() error { return e.cause }
