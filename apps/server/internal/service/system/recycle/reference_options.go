package recycle

import (
	"context"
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
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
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
			if q.parentColumn != "" {
				query = query.Where("d."+q.parentColumn, q.pid)
			}
			query = searchResourceFields(ctx, query, resource, input.Keyword)
			fields := appendResourceFields([]string{"d.id"}, resource)
			rows, err := query.Fields(strings.Join(fields, ",")).Order("d.id ASC").Limit(limit - len(items)).All()
			if err != nil {
				return err
			}
			for _, row := range rows {
				items = append(items, model.ReferenceOption{Id: row["id"].String(), Fields: resourceValues(ctx, row, resource)})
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
