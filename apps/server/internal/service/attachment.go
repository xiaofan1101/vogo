package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sAttachment struct{}

type attachmentStorageDriver interface {
	Save(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq) (*v1.AttachmentUploadReq, error)
}

type localAttachmentStorage struct{}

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
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_attachment WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, name, url, size, ext, mime_type, driver, path, status, created_by, created_at FROM sys_attachment WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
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
			`DELETE FROM sys_attachment WHERE id=$1 AND tenant_id=$2`,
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

	if req.File != nil {
		driver, err := attachmentDriver(ctx)
		if err != nil {
			return 0, err
		}
		fileReq, err := driver.Save(ctx, tenantId, req)
		if err != nil {
			return 0, err
		}
		req = fileReq
	}
	if req.Name == "" || req.Url == "" {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "文件名和文件地址不能为空")
	}

	if err := Tenant().EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(req.Size)); err != nil {
		return 0, err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, path, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, tenantId, req.Name, req.Url, req.Size, req.Ext, req.MimeType, req.Driver, req.Path, userId, now,
	)
	if err != nil {
		return 0, err
	}
	if err := Tenant().NotifyQuotaThreshold(ctx, tenantId, "max_storage"); err != nil {
		g.Log().Warningf(ctx, "生成存储配额通知失败: %v", err)
	}
	return id, nil
}

func attachmentDriver(ctx context.Context) (attachmentStorageDriver, error) {
	driver := strings.ToLower(strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.driver", "local").String()))
	switch driver {
	case "", "local":
		return localAttachmentStorage{}, nil
	case "s3", "minio", "oss":
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "当前存储驱动未配置")
	default:
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
	}
}

func (localAttachmentStorage) Save(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq) (*v1.AttachmentUploadReq, error) {
	maxSizeMb := g.Cfg().MustGet(ctx, "upload.maxSizeMb", 100).Int64()
	if err := validateUploadSize(req.File.Size, maxSizeMb); err != nil {
		return nil, err
	}

	originalName := sanitizeUploadFilename(req.File.Filename)
	if err := validateUploadExtension(originalName, uploadAllowedExtensions(ctx)); err != nil {
		return nil, err
	}

	uploadRoot := g.Cfg().MustGet(ctx, "upload.localPath", "./resource/upload").String()
	publicPrefix := strings.TrimRight(g.Cfg().MustGet(ctx, "upload.publicPrefix", "/upload").String(), "/")
	dateDir := time.Now().Format("20060102")
	dstDir := gfile.Join(uploadRoot, tenantId, dateDir)
	savedName, err := req.File.Save(dstDir, true)
	if err != nil {
		return nil, err
	}

	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(originalName)), ".")
	path := gfile.Join(dstDir, savedName)
	url := fmt.Sprintf("%s/%s/%s/%s", publicPrefix, tenantId, dateDir, savedName)

	return &v1.AttachmentUploadReq{
		Name:     originalName,
		Url:      url,
		Size:     req.File.Size,
		Ext:      ext,
		MimeType: req.File.Header.Get("Content-Type"),
		Driver:   "local",
		Path:     path,
	}, nil
}

func uploadAllowedExtensions(ctx context.Context) []string {
	value := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.allowedExt", ".jpg,.jpeg,.png,.gif,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip").String())
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		ext := strings.ToLower(strings.TrimSpace(part))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		result = append(result, ext)
	}
	return result
}

func bytesToMegabytes(size int64) int64 {
	if size <= 0 {
		return 0
	}
	return (size + 1048575) / 1048576
}

func sanitizeUploadFilename(filename string) string {
	filename = strings.TrimSpace(filepath.Base(filename))
	if filename == "." || filename == string(filepath.Separator) || filename == "" {
		return "file"
	}
	return filename
}

func validateUploadSize(size, maxSizeMb int64) error {
	if maxSizeMb <= 0 || size <= maxSizeMb*1048576 {
		return nil
	}
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件大小超过限制")
}

func validateUploadExtension(filename string, allowed []string) error {
	if len(allowed) == 0 {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(filename))
	for _, item := range allowed {
		if ext == strings.ToLower(strings.TrimSpace(item)) {
			return nil
		}
	}
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件类型不允许上传")
}
