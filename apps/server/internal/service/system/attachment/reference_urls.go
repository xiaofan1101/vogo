package attachment

import (
	"context"
	"slices"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/relations"
	"vogo/internal/library/safelog"
	systemaccess "vogo/internal/service/system/access"
)

// CheckReferenceAccessTx 在生成模块锁定父记录后校验可绑定的附件，沿用文件管理的上传人范围。
// 导出文件只能由导出任务下载，不能通过绑定到业务记录取得访问地址。recordID 是要修改的记录（新建时为 0）：
// 记录上已经绑着的附件不再按上传人范围检查，只检查这次新绑定的。否则数据范围受限的人能看、能改这条记录，
// 只改别的字段也会因为附件是范围外的人传的而永远存不了；已绑定的附件本来就随记录对他可见。
func CheckReferenceAccessTx(ctx context.Context, tx gdb.TX, table string, recordID int64, values []relations.ReferenceValue) error {
	var (
		ids     []int64
		columns []string
	)
	for _, value := range values {
		if relations.TenantRestoreReferenceColumns[table][value.Column] != "sys_attachment" {
			continue
		}
		selected, err := value.IDs()
		if err != nil {
			return err
		}
		ids = append(ids, selected...)
		columns = append(columns, value.Column)
	}
	ids = positiveUniqueAttachmentIDs(ids)
	if len(ids) > 0 && recordID > 0 {
		bound, err := relations.BoundReferenceIDsTx(ctx, tx, table, recordID, columns)
		if err != nil {
			return err
		}
		ids = slices.DeleteFunc(ids, func(id int64) bool { return bound[id] })
	}
	if len(ids) == 0 {
		return nil
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	m := dao.SysAttachment.Ctx(ctx).TX(tx).As("a").
		LeftJoin("admin_user creator", attachmentCreatorJoin).
		Where("a.tenant_id", bizctx.TenantID(ctx)).WhereIn("a.id", ids).
		Unscoped().WhereNull("a.deleted_at").
		Where(systemGeneratedAttachmentExcludedSQL, SystemAttachmentDeleterID)
	count, err := systemaccess.ApplyDataScopeModelCondition(m, attachmentCreatorScope, scope).Count()
	if err != nil {
		return err
	}
	if count != len(ids) {
		return fieldpolicy.Denied()
	}
	return nil
}

// ReferenceURLs 收集一页列表或一条详情里需要签名的附件。同一附件可出现多次，一次签名回填所有位置。
type ReferenceURLs map[int64][]referenceDestination
type referenceDestination struct{ url, name *string }

func (urls ReferenceURLs) Add(id int64, url, name *string) {
	if id > 0 {
		urls[id] = append(urls[id], referenceDestination{url, name})
	}
}

func (urls ReferenceURLs) AddFirst(values []string, url, name *string) {
	if len(values) > 0 {
		if id, err := strconv.ParseInt(values[0], 10, 64); err == nil {
			urls.Add(id, url, name)
		}
	}
}

func (urls ReferenceURLs) AddAll(values []string) []string {
	dest := make([]string, len(values))
	for i, value := range values {
		if id, err := strconv.ParseInt(value, 10, 64); err == nil {
			urls.Add(id, &dest[i], nil)
		}
	}
	return dest
}

func (urls ReferenceURLs) Sign(ctx context.Context, tenantID string) {
	ids := make([]int64, 0, len(urls))
	for id := range urls {
		ids = append(ids, id)
	}
	signed, err := Default().SignURLsForTenant(ctx, tenantID, ids)
	if err != nil {
		g.Log().Warningf(ctx, "批量生成附件访问地址失败 error=%s", safelog.DiagnosticError(err))
	}
	for id, destinations := range urls {
		if result := signed[id]; result != nil {
			for _, dst := range destinations {
				*dst.url = result.URL
				if dst.name != nil {
					*dst.name = result.Name
				}
			}
		}
	}
}
