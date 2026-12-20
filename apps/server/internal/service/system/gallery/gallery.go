package gallery

import (
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

const (
	// galleryImageMaxBytes 是单张图库图片的大小上限，按动图需要放宽到 50 MB；锁屏会整张加载，越大的图片锁屏出现得越慢。
	// 实际上限还受租户的上传大小上限约束（upload.maxSizeMb，默认 100 MB）。
	galleryImageMaxBytes = 50 << 20
	// gallerySniffBytes 是识别图片真实类型时读取的文件头长度。
	gallerySniffBytes    = 512
	galleryStatusEnabled = 1
)

// galleryImageTypes 是允许的扩展名及其文件内容必须对应的类型。
var galleryImageTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".gif":  "image/gif",
}

type GalleryService struct {
	attachmentSvc *systemattachment.Service
}

// signGalleryAttachments 为图片生成临时访问地址；测试可替换，避免依赖真实存储。
var signGalleryAttachments = func(ctx context.Context, tenant string, ids []int64) (map[int64]*model.AttachmentSignURLOutput, error) {
	return systemattachment.Default().SignURLsForTenant(ctx, tenant, ids)
}

func NewGalleryService() *GalleryService {
	return &GalleryService{
		attachmentSvc: systemattachment.Default(),
	}
}

type galleryRow struct {
	model.AuditInfo
	Id           int64  `json:"id"`
	Name         string `json:"name"`
	AttachmentId int64  `json:"attachment_id"`
	Status       int    `json:"status"`
	Sort         int    `json:"sort"`
}

// withPlatformGalleryRead 在独立的平台事务里读取平台内置图片，不改变调用方的租户上下文。
func withPlatformGalleryRead(ctx context.Context, read func(ctx context.Context, tx gdb.TX) error) error {
	scope, err := tenancy.Service().GetTenantScope(ctx, consts.DefaultTenantId)
	if err != nil {
		return err
	}
	return tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, read)
}

// withGalleryReadScope 按图片所属租户选择读取事务：本租户用本租户上下文，平台内置图片用平台上下文。
func withGalleryReadScope(ctx context.Context, owner string, read func(ctx context.Context, tx gdb.TX) error) error {
	if owner == bizctx.TenantIDOrDefault(ctx) {
		return tenancy.Service().WithTenantContext(ctx, owner, read)
	}
	return withPlatformGalleryRead(ctx, read)
}

// List 列出本租户图片，或只读的平台内置图片（平台租户自己的图片就是平台内置图片）。
func (s *GalleryService) List(ctx context.Context, in *model.GalleryListInput) (*model.GalleryListOutput, error) {
	tenant := bizctx.TenantIDOrDefault(ctx)
	owner, source := tenant, model.GallerySourceTenant
	if in.Source == model.GallerySourcePlatform || tenant == consts.DefaultTenantId {
		owner, source = consts.DefaultTenantId, model.GallerySourcePlatform
	}
	editable := owner == tenant
	// 页面列表：总数只数到 pgmodel.ListTotalCap 条，只能翻看前面这些，不把整个租户的图片数一遍。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, in.Page, in.PageSize); err != nil {
		return nil, err
	}

	var rows []galleryRow
	var total int
	var totalCapped bool
	err := withGalleryReadScope(ctx, owner, func(ctx context.Context, tx gdb.TX) error {
		query := func() *gdb.Model {
			m := dao.SysGalleryImage.Ctx(ctx).TX(tx).Where(do.SysGalleryImage{TenantId: owner})
			if name := strings.TrimSpace(in.Name); name != "" {
				m = m.WhereLike("name", pgmodel.LikeContains(name))
			}
			if !editable {
				m = m.Where(do.SysGalleryImage{Status: galleryStatusEnabled})
			} else if in.Status > 0 {
				m = m.Where(do.SysGalleryImage{Status: in.Status})
			}
			return m
		}
		var err error
		if total, totalCapped, err = pgmodel.ListTotal(ctx, query()); err != nil {
			return err
		}
		if err := query().Fields("id,name,attachment_id,status,sort,created_by,updated_by,created_at,updated_at").
			Order("sort ASC, id ASC").Limit((in.Page-1)*in.PageSize, in.PageSize).Scan(&rows); err != nil {
			return err
		}
		// 平台内置图片的操作人属于平台，不向租户展示。
		if !editable {
			return nil
		}
		return audituser.FillTx(ctx, tx, tenant, rows, func(row *galleryRow) *model.AuditInfo { return &row.AuditInfo })
	})
	if err != nil {
		return nil, err
	}
	signed, err := signGalleryAttachments(ctx, owner, galleryAttachmentIDs(rows))
	if err != nil {
		return nil, err
	}
	items := make([]model.GalleryItem, 0, len(rows))
	for _, row := range rows {
		item := model.GalleryItem{Id: row.Id, Name: row.Name, Status: row.Status, Sort: row.Sort, Source: source, Editable: editable}
		if url := signed[row.AttachmentId]; url != nil {
			item.Url, item.ExpiresAt = url.URL, url.ExpiresAt
		}
		if editable {
			item.AuditInfo = row.AuditInfo
		}
		items = append(items, item)
	}
	return &model.GalleryListOutput{Items: items, Total: total, TotalCapped: totalCapped}, nil
}

func galleryAttachmentIDs(rows []galleryRow) []int64 {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.AttachmentId)
	}
	return ids
}

// validateGalleryImageFile 只接受 50 MB 以内的 jpg、png、webp、gif，扩展名与文件内容必须一致；动态 webp、gif 会在锁屏上播放。
func validateGalleryImageFile(file *multipart.FileHeader) error {
	if file == nil {
		return inputerror.Invalid("gallery.upload_required")
	}
	want, ok := galleryImageTypes[strings.ToLower(filepath.Ext(file.Filename))]
	if !ok {
		return inputerror.Invalid("gallery.type_unsupported")
	}
	if file.Size <= 0 || file.Size > galleryImageMaxBytes {
		return inputerror.Invalid("gallery.too_large")
	}
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	head := make([]byte, gallerySniffBytes)
	n, err := io.ReadFull(reader, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return err
	}
	if http.DetectContentType(head[:n]) != want {
		return inputerror.Invalid("gallery.content_mismatch")
	}
	return nil
}

// Create 上传图片到本租户的文件存储并加入图库；上传沿用租户的上传大小、后缀与存储配额限制。
func (s *GalleryService) Create(ctx context.Context, in *model.GalleryCreateInput) (int64, error) {
	if err := validateGalleryImageFile(in.File); err != nil {
		return 0, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	// 上传前校验上限，避免排序值无效时已占用存储配额。
	var position any
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		position, err = pgmodel.ManualOrder(dao.SysGalleryImage.Ctx(ctx).TX(tx).Where(do.SysGalleryImage{TenantId: tenant}), in.Sort, true, 9999)
		return err
	}); err != nil {
		return 0, err
	}
	attachmentID, err := s.attachmentSvc.Upload(ctx, &model.AttachmentUploadInput{File: in.File})
	if err != nil {
		return 0, err
	}
	id := snowflake.GenID()
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysGalleryImage.Ctx(ctx).TX(tx).Data(do.SysGalleryImage{
			Id: id, TenantId: tenant, Name: strings.TrimSpace(in.Name), AttachmentId: attachmentID,
			Status: in.Status, Sort: position, CreatedBy: bizctx.UserID(ctx), UpdatedBy: bizctx.UserID(ctx),
		}).Insert()
		return err
	})
	return id, err
}

// Update 修改本租户图片的名称、排序和状态；平台内置图片只能由平台修改。
func (s *GalleryService) Update(ctx context.Context, in *model.GalleryUpdateInput) error {
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		position, orderErr := pgmodel.ManualOrder(dao.SysGalleryImage.Ctx(ctx).TX(tx).Where(do.SysGalleryImage{TenantId: tenant}), in.Sort, false, 9999)
		if orderErr != nil {
			return orderErr
		}
		result, err := dao.SysGalleryImage.Ctx(ctx).TX(tx).
			Where(do.SysGalleryImage{Id: in.Id, TenantId: tenant}).
			Data(do.SysGalleryImage{Name: strings.TrimSpace(in.Name), Sort: position, Status: in.Status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return pgmodel.RequireAffected(result, err, 1, "gallery.not_editable")
	})
}

// Delete 从图库移除本租户的图片；图片文件仍保留在文件管理中，不再被引用后可在那里删除。
func (s *GalleryService) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SysGalleryImage.Ctx(ctx).TX(tx).Where(do.SysGalleryImage{TenantId: tenant}).WhereIn("id", ids).Delete()
		return pgmodel.RequireAffected(result, err, len(ids), "gallery.some_not_editable")
	})
}

// lockScreenImageLimit 是锁屏一次取用的图片上限，避免一次签发过多临时地址。
const lockScreenImageLimit = 50

// enabledImages 返回当前租户可用于锁屏的启用图片：先本租户的，再平台内置的，各自按排序。
func (s *GalleryService) enabledImages(ctx context.Context) ([]model.LockScreenImage, error) {
	tenant := bizctx.TenantIDOrDefault(ctx)
	owners := []string{tenant}
	if tenant != consts.DefaultTenantId {
		owners = append(owners, consts.DefaultTenantId)
	}
	images := make([]model.LockScreenImage, 0)
	for _, owner := range owners {
		remaining := lockScreenImageLimit - len(images)
		if remaining <= 0 {
			break
		}
		var rows []galleryRow
		if err := withGalleryReadScope(ctx, owner, func(ctx context.Context, tx gdb.TX) error {
			return dao.SysGalleryImage.Ctx(ctx).TX(tx).
				Where(do.SysGalleryImage{TenantId: owner, Status: galleryStatusEnabled}).
				Fields("id,name,attachment_id").Order("sort ASC, id ASC").Limit(remaining).Scan(&rows)
		}); err != nil {
			return nil, err
		}
		signed, err := signGalleryAttachments(ctx, owner, galleryAttachmentIDs(rows))
		if err != nil {
			return nil, err
		}
		source := model.GallerySourceTenant
		if owner != tenant || tenant == consts.DefaultTenantId {
			source = model.GallerySourcePlatform
		}
		for _, row := range rows {
			url := signed[row.AttachmentId]
			if url == nil {
				continue
			}
			images = append(images, model.LockScreenImage{Id: row.Id, Name: row.Name, Source: source, Url: url.URL, ExpiresAt: url.ExpiresAt})
		}
	}
	return images, nil
}

// findImage 返回 id 对应的图片；不存在时 ok 为 false。
func findImage(images []model.LockScreenImage, id int64) (model.LockScreenImage, bool) {
	index := slices.IndexFunc(images, func(image model.LockScreenImage) bool { return image.Id == id })
	if index < 0 {
		return model.LockScreenImage{}, false
	}
	return images[index], true
}
