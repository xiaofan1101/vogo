package attachment

import (
	"context"
	"sort"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// attachmentReferenceSampleSize 是每类引用最多列出的记录数。
const attachmentReferenceSampleSize = 20

// platformAttachmentReferences 是平台合同、发票等不属于租户表的附件引用，只在平台租户下统计。
var platformAttachmentReferences = []attachmentReferenceColumn{
	{Table: "public.tenant_contract", Column: "attachment_id", Platform: true},
	{Table: "public.tenant_invoice", Column: "attachment_id", Platform: true},
}

type attachmentReferenceColumn struct {
	Table    string
	Column   string
	Platform bool
}

// attachmentReferenceColumns 从关系登记中找出引用附件的租户业务字段；删除队列是附件自身的清理记录，不算引用。
func attachmentReferenceColumns() []attachmentReferenceColumn {
	columns := make([]attachmentReferenceColumn, 0)
	for table, refs := range relations.TenantRestoreReferenceColumns {
		if table == "sys_attachment_delete_queue" {
			continue
		}
		for column, parent := range refs {
			if parent == "sys_attachment" {
				columns = append(columns, attachmentReferenceColumn{Table: table, Column: column})
			}
		}
	}
	sort.Slice(columns, func(i, j int) bool {
		return columns[i].Table+"."+columns[i].Column < columns[j].Table+"."+columns[j].Column
	})
	return columns
}

// References 列出引用该附件的业务记录，帮助判断能否删除；与其他文件管理操作一样只能查看数据范围内上传的附件，系统生成的导出文件除外。
func (s *sAttachment) References(ctx context.Context, id int64) ([]model.AttachmentReference, error) {
	tenantId := bizctx.TenantID(ctx)
	columns := attachmentReferenceColumns()
	if tenantId == consts.DefaultTenantId {
		columns = append(columns, platformAttachmentReferences...)
	}
	references := make([]model.AttachmentReference, 0)
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := s.authorizeAttachmentTx(ctx, tx, tenantId, id); err != nil {
			return err
		}
		exists, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: tenantId, Id: id}).Count()
		if err != nil {
			return err
		}
		if exists == 0 {
			return inputerror.Invalid("attachment.not_found")
		}
		for _, column := range columns {
			query := tx.Model(column.Table).Where(relations.ReferenceIDCondition(column.Table, column.Column), id)
			if !column.Platform {
				query = query.Where("tenant_id", tenantId)
			}
			count, err := query.Count()
			if err != nil {
				return err
			}
			if count == 0 {
				continue
			}
			values, err := query.Fields("id").OrderAsc("id").Limit(attachmentReferenceSampleSize).Array()
			if err != nil {
				return err
			}
			ids := make([]int64, 0, len(values))
			for _, value := range values {
				ids = append(ids, value.Int64())
			}
			references = append(references, model.AttachmentReference{Table: column.Table, Column: column.Column, Count: count, RecordIds: ids})
		}
		return nil
	})
	return references, err
}
