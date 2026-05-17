package service

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sAttachment struct{}

var attachmentService = &sAttachment{}

func Attachment() *sAttachment {
	return attachmentService
}

// List 获取附件分页列表
func (s *sAttachment) List(ctx context.Context, req *v1.AttachmentListReq) (*v1.AttachmentListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Ext != "" {
		where += fmt.Sprintf(" AND ext = $%d", argIdx)
		args = append(args, req.Ext)
		argIdx++
	}
	if req.Driver != "" {
		where += fmt.Sprintf(" AND driver = $%d", argIdx)
		args = append(args, req.Driver)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.sys_attachment WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, name, url, size, ext, mime_type, driver, path, status, created_by, created_at FROM shared.sys_attachment WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.AttachmentItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.AttachmentItem{}
	}

	return &v1.AttachmentListRes{Items: result, Total: total}, nil
}

// Delete 删除附件
func (s *sAttachment) Delete(ctx context.Context, ids []int64) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM shared.sys_attachment WHERE id=$1 AND tenant_id=$2`,
			id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// Upload 上传附件（保存元数据）
func (s *sAttachment) Upload(ctx context.Context, req *v1.AttachmentUploadReq) (int64, error) {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if err := Tenant().EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(req.Size)); err != nil {
		return 0, err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, path, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, tenantId, req.Name, req.Url, req.Size, req.Ext, req.MimeType, req.Driver, req.Path, userId, now,
	)
	if err != nil {
		return 0, err
	}
	return id, nil
}

func bytesToMegabytes(size int64) int64 {
	if size <= 0 {
		return 0
	}
	return (size + 1048575) / 1048576
}
