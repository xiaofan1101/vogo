package recycle

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/recyclecatalog"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
)

const (
	referenceSearchLimit = 50
	referenceIDLimit     = 100
)

type referenceQuery struct {
	keys         []string
	ids          []int64
	parentColumn string
	afterID      int64
	pid          int64
}

func parseReferenceQuery(input *model.ReferenceOptionsInput) (referenceQuery, error) {
	var q referenceQuery
	if input == nil || utf8.RuneCountInString(input.Keyword) > 64 || len(input.Ids) > referenceIDLimit {
		return q, inputerror.Invalid("recycle.query_invalid")
	}
	for key, resource := range recyclecatalog.DeletedDataResources {
		if resource.Table == input.Table && resource.IsReferenceParent() {
			q.keys = append(q.keys, key)
		}
	}
	if len(q.keys) == 0 {
		return q, inputerror.Invalid("recycle.query_invalid")
	}
	sort.Strings(q.keys)
	for _, raw := range input.Ids {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
			return q, inputerror.Invalid("recycle.record_id_invalid")
		}
		q.ids = append(q.ids, id)
	}
	if input.AfterId != "" {
		id, err := strconv.ParseInt(input.AfterId, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != input.AfterId || input.Pid == "" || len(input.Ids) != 0 || input.Keyword != "" || input.IncludePath {
			return q, inputerror.Invalid("recycle.query_invalid")
		}
		q.afterID = id
	}
	if input.IncludePath {
		q.parentColumn = relations.ReferenceParentColumn(input.Table)
		if q.parentColumn == "" || len(q.ids) == 0 || input.Pid != "" || input.Keyword != "" {
			return q, inputerror.Invalid("recycle.query_invalid")
		}
	}
	if input.Pid != "" {
		q.parentColumn = relations.ReferenceParentColumn(input.Table)
		pid, err := strconv.ParseInt(input.Pid, 10, 64)
		if q.parentColumn == "" || err != nil || pid < 0 || strconv.FormatInt(pid, 10) != input.Pid {
			return q, inputerror.Invalid("recycle.query_invalid")
		}
		q.pid = pid
	}
	return q, nil
}

// ReferenceOptions 只查询当前租户的活动记录。同一张表可能由多个页面共用
// （例如文章和文档），每个页面分别校验查看权限、业务过滤和识别字段。
func ReferenceOptions(ctx context.Context, input *model.ReferenceOptionsInput) ([]model.ReferenceOption, error) {
	tenant, user := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	if tenant == "" || user <= 0 {
		return nil, systemaccess.AuthSessionExpiredError()
	}
	q, err := parseReferenceQuery(input)
	if err != nil {
		return nil, err
	}
	limit := referenceSearchLimit
	if len(q.ids) > 0 {
		limit = len(q.ids)
	}
	items := make([]model.ReferenceOption, 0, limit)
	err = tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var allowed []string
		for _, key := range q.keys {
			ok, err := systemaccess.UserHasAnyAccessCodeTx(ctx, tx, tenant, user, []string{recyclecatalog.DeletedDataSeedCode(key)})
			if err != nil {
				return err
			}
			if ok {
				allowed = append(allowed, key)
			}
		}
		if len(allowed) == 0 {
			return inputerror.New(consts.CodeNoPermission, "access.forbidden")
		}
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		policy, err := systemaccess.CurrentFieldPolicy(ctx)
		if err != nil {
			return err
		}
		for _, key := range allowed {
			resource := recyclecatalog.DeletedDataResources[key]
			resource.Fields = visibleResourceFields(key, resource, policy)
			query := scopedResourceQuery(ctx, tx, resource, scope).WhereNull("d.deleted_at")
			if resource.Table == "sys_attachment" {
				// 系统导出文件只能经导出任务访问，文件管理和引用选项都不展示。
				query = query.Where("d.deleted_by IS DISTINCT FROM ?", systemattachment.SystemAttachmentDeleterID)
			}
			if len(q.ids) > 0 {
				query = query.WhereIn("d.id", q.ids)
			}
			if q.afterID > 0 {
				query = query.WhereGT("d.id", q.afterID)
			}
			if input.Pid != "" {
				if q.pid == 0 {
					query = query.Where("(d." + q.parentColumn + " = 0 OR d." + q.parentColumn + " IS NULL)")
				} else {
					query = query.Where("d."+q.parentColumn, q.pid)
				}
			}
			query = searchResourceFields(ctx, query, resource, input.Keyword)
			fields := appendResourceFields([]string{"d.id"}, resource)
			if input.IncludePath {
				fields = append(fields, "d."+q.parentColumn+" AS ref_parent_id")
			}
			rows, err := query.Fields(strings.Join(fields, ",")).Order("d.id ASC").Limit(limit - len(items)).All()
			if err != nil {
				return err
			}
			if input.IncludePath {
				result, err := referencePaths(ctx, tx, resource, scope, fields, rows)
				if err != nil {
					return err
				}
				items = append(items, result...)
			} else {
				for _, row := range rows {
					items = append(items, model.ReferenceOption{Id: row["id"].String(), Fields: resourceValues(ctx, row, resource)})
				}
			}
			if len(items) == limit {
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, deletedDataDBError(err)
	}
	return items, nil
}

// CheckReferenceOptionsTx 在生成模块保存引用列前检查：这次新选的值要在引用选项里，也就是选择框能给出的范围
// （查看权限、数据范围、业务过滤，比如只列文档分类），直接调接口不能存进选择框里没有的记录。记录上原有的值不再检查：
// 那是有权限的人选上的，修改只动别的字段时不能因此存不了。附件列另由 attachment.CheckReferenceAccessTx 按上传人范围检查。
func CheckReferenceOptionsTx(ctx context.Context, tx gdb.TX, table string, recordID int64, values []relations.ReferenceValue) error {
	for _, value := range values {
		parent := relations.TenantRestoreReferenceColumns[table][value.Column]
		if parent == "" || parent == "sys_attachment" {
			continue
		}
		ids, err := value.IDs()
		if err != nil {
			return err
		}
		bound, err := relations.BoundReferenceIDsTx(ctx, tx, table, recordID, []string{value.Column})
		if err != nil {
			return err
		}
		chosen := make([]string, 0, len(ids))
		for _, id := range ids {
			if !bound[id] {
				chosen = append(chosen, strconv.FormatInt(id, 10))
			}
		}
		chosen = slices.Compact(slices.Sorted(slices.Values(chosen)))
		for start := 0; start < len(chosen); start += referenceIDLimit {
			chunk := chosen[start:min(start+referenceIDLimit, len(chosen))]
			options, err := ReferenceOptions(ctx, &model.ReferenceOptionsInput{Table: parent, Ids: chunk})
			if err != nil {
				return err
			}
			found := map[string]bool{}
			for _, option := range options {
				found[option.Id] = true
			}
			if len(found) != len(chunk) {
				return inputerror.Invalid(value.MissingKey)
			}
		}
	}
	return nil
}

// 每层合并查询一批父节点，复用相同的租户、业务、数据范围及字段过滤。
// 任何一级不可见、有环或超过深度上限时，只保留已授权的叶子，不返回残缺路径或上级 ID。
func referencePaths(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, scope systemaccess.DataScopeContext, fields []string, rows gdb.Result) ([]model.ReferenceOption, error) {
	const maxDepth = 64
	type node struct {
		item model.ReferencePathNode
		pid  int64
	}
	nodes := map[int64]node{}
	items := make([]model.ReferenceOption, len(rows))
	leaves := rows
	for level := 0; len(rows) > 0 && level < maxDepth; level++ {
		for _, row := range rows {
			nodes[row["id"].Int64()] = node{model.ReferencePathNode{Id: row["id"].String(), Fields: resourceValues(ctx, row, resource)}, row["ref_parent_id"].Int64()}
		}
		var ids []int64
		for _, row := range rows {
			pid := row["ref_parent_id"].Int64()
			if _, exists := nodes[pid]; pid > 0 && !exists {
				ids = append(ids, pid)
			}
		}
		if len(ids) == 0 || level+1 == maxDepth {
			break
		}
		var err error
		rows, err = scopedResourceQuery(ctx, tx, resource, scope).WhereNull("d.deleted_at").WhereIn("d.id", ids).Fields(strings.Join(fields, ",")).All()
		if err != nil {
			return nil, err
		}
	}
	for i, leaf := range leaves {
		id := leaf["id"].Int64()
		item := nodes[id].item
		items[i] = model.ReferenceOption{Id: item.Id, Fields: item.Fields}
		var path []model.ReferencePathNode
		for len(path) < maxDepth {
			current, ok := nodes[id]
			if !ok {
				break
			}
			path = append(path, current.item)
			if current.pid == 0 {
				slices.Reverse(path)
				items[i].Path = path
				break
			}
			id = current.pid
		}
	}
	return items, nil
}
