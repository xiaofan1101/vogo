package attachment

import (
	"context"
	"io"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/objectstore"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	configservice "vogo/internal/service/system/config"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

type attachmentCreatorAccessChecker func(ctx context.Context, tx gdb.TX, tableName, recordAlias string, id int64) error

type Service struct {
	configSvc        *configservice.Service
	tenantRuntimeSvc *tenantruntime.Service

	checkCreatorAccess attachmentCreatorAccessChecker
	uploadScanner      attachmentUploadScannerFactory
	// newObjectStore、runChunkMerge 为空时用对象存储的 SDK 客户端、在新协程里合并；测试替换成模拟存储和同步执行。
	newObjectStore func(ctx context.Context, locator AttachmentObjectLocator) (objectstore.Store, error)
	runChunkMerge  func(merge func())
}

type StoredAttachmentObject struct {
	Name     string
	Url      string
	Size     int64
	Ext      string
	MimeType string
	Driver   string
	Path     string
}

type AttachmentSignTarget struct {
	ID       int64
	Name     string
	Size     int64
	MimeType string
	Driver   string
	Locator  AttachmentObjectLocator
	Expires  int64
	// Disposition 只有 inline 时预览安全类型，空值和其他值都按下载处理（见 attachmentResponse）。
	Disposition string
}

type attachmentReadStream struct {
	Name     string
	Size     int64
	MimeType string
	Reader   io.ReadCloser
}

var attachmentService = &Service{
	configSvc:          configservice.New(),
	tenantRuntimeSvc:   tenantruntime.New(),
	checkCreatorAccess: systemaccess.CheckCreatorDataScopeAccessTx, uploadScanner: configuredUploadScanner}

func Default() *Service { return attachmentService }

// 字段守卫比对字段前调用的服务层数据范围检查（见 fieldpolicy.RecordAccess），由拥有资源的包登记。
func init() {
	fieldpolicy.RegisterRecordAccess("system:attachment", fieldpolicy.Int64RecordAccess(func(ctx context.Context, tx gdb.TX, id int64) error {
		return Default().authorizeAttachmentTx(ctx, tx, bizctx.TenantID(ctx), id)
	}))
}

// Usage 统计当前租户未删除的附件数量、占用空间和套餐存储配额；占用空间含回收站里的文件，与配额计算一致。
func (s *Service) Usage(ctx context.Context) (*model.AttachmentUsageOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var usage struct {
		FileCount int64 `json:"file_count"`
		TotalSize int64 `json:"total_size"`
	}
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().
			Fields("COUNT(*) FILTER (WHERE deleted_at IS NULL) AS file_count, COALESCE(SUM(size), 0) AS total_size").
			Where(do.SysAttachment{TenantId: tenantId}).
			Scan(&usage)
	}); err != nil {
		return nil, err
	}
	quota, err := s.tenantRuntimeSvc.QuotaLimit(ctx, tenantId, "max_storage")
	if err != nil {
		return nil, err
	}
	maxSizeMb, err := attachmentRuntimeInt64Strict(ctx, "upload.maxSizeMb", 100)
	if err != nil {
		return nil, err
	}
	allowedExt, err := uploadAllowedExtensionsStrict(ctx)
	if err != nil {
		return nil, err
	}
	return &model.AttachmentUsageOutput{
		FileCount: usage.FileCount, TotalSize: usage.TotalSize, QuotaMb: quota,
		MaxSizeMb: maxSizeMb, AllowedExt: allowedExt,
	}, nil
}

// List 获取附件分页列表；后缀筛选不区分大小写、可带点，图片附带短期预览链接。
// 列表在短事务内读出，预览签名可能访问云凭据服务，放在事务结束后进行。
func (s *Service) List(ctx context.Context, input *model.AttachmentListInput) (*model.AttachmentListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantID(ctx)
	var (
		result      []model.AttachmentItem
		total       int
		totalCapped bool
	)
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequired, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, total, totalCapped, err = s.listAttachmentsTx(ctx, tx, tenantId, input)
		return err
	}); err != nil {
		return nil, err
	}
	imageIds := make([]int64, 0, len(result))
	for _, item := range result {
		if strings.HasPrefix(item.MimeType, "image/") && isAttachmentPreviewType(item.MimeType) {
			imageIds = append(imageIds, item.Id)
		}
	}
	previews := s.signAttachmentPreviews(ctx, tenantId, imageIds)
	for index := range result {
		result[index].ThumbnailUrl = previews[result[index].Id]
	}

	return &model.AttachmentListOutput{Items: result, Total: total, TotalCapped: totalCapped}, nil
}

func (s *Service) listAttachmentsTx(ctx context.Context, tx gdb.TX, tenantId string, input *model.AttachmentListInput) ([]model.AttachmentItem, int, bool, error) {
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, 0, false, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, 0, false, err
	}
	// 存储配置是平台的部署信息，只在平台租户显示文件所在的配置。
	platform := tenantId == consts.DefaultTenantId

	buildModel := func() *gdb.Model {
		// 上传人的「未删除」已在连接条件里，不要 GoFrame 再在 WHERE 里给连表补一遍（恒为真，却让规划器不能在没有上传人条件时
		// 去掉这张连表：数总数要逐行连账号表，关键字命中 1% 时 1 万条约 87 毫秒，去掉后约 26 毫秒）；文件自己的未删除条件显式写出。
		model := dao.SysAttachment.Ctx(ctx).TX(tx).
			As("a").
			LeftJoin("admin_user creator", attachmentCreatorJoin).
			Where("a.tenant_id", tenantId).
			Unscoped().WhereNull("a.deleted_at").
			Where(systemGeneratedAttachmentExcludedSQL, SystemAttachmentDeleterID)
		if input.Name != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "a.name ILIKE ?"), pgmodel.LikeContains(input.Name))
		}
		if ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(input.Ext), ".")); ext != "" {
			model = model.Where("a.ext", ext)
		}
		if input.Driver != "" {
			model = model.Where("a.driver", input.Driver)
		}
		if uploader := strings.TrimSpace(input.Uploader); uploader != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(creator.username ILIKE ? OR creator.real_name ILIKE ?)"), pgmodel.LikeContains(uploader), pgmodel.LikeContains(uploader))
		}
		model = createdRange.Apply(model, "a.created_at")
		if platform {
			model = model.LeftJoin("public.sys_storage_config storage", "storage.id = a.storage_config_id")
		}
		return systemaccess.ApplyDataScopeModelCondition(model, attachmentCreatorScope, dataScope)
	}

	// 带上传时间下限时按上传时间倒序数：命中都在最新的文件里，不带顺序时数据库常从最旧的文件顺序扫起（见 ListTotalInOrder）。
	countOrder := ""
	if createdRange.HasStart() {
		countOrder = "a.created_at DESC"
	}
	total, totalCapped, err := pgmodel.ListTotalInOrder(ctx, buildModel(), countOrder)
	if err != nil {
		return nil, 0, false, err
	}

	offset := (input.Page - 1) * input.PageSize
	var result []model.AttachmentItem
	if err := buildModel().
		Fields("a.id, a.name, a.size, a.ext, a.mime_type, a.driver, a.status, a.created_by, a.created_at, COALESCE(NULLIF(creator.real_name, ''), creator.username, '') AS created_by_name, "+
			map[bool]string{true: "COALESCE(storage.name, '')", false: "''"}[platform]+" AS storage_config_name").
		Order(listfilter.Order(ctx, "attachment", "a.", "a.created_at DESC, a.id DESC")).
		Limit(offset, input.PageSize).
		Scan(&result); err != nil {
		return nil, 0, false, err
	}
	if result == nil {
		result = []model.AttachmentItem{}
	}
	return result, total, totalCapped, nil
}

// signAttachmentPreviews 为列表中的图片生成预览链接；签名失败只影响缩略图，不影响列表。
func (s *Service) signAttachmentPreviews(ctx context.Context, tenantId string, ids []int64) map[int64]string {
	if len(ids) == 0 {
		return nil
	}
	var targets []AttachmentSignTarget
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		targets, err = s.loadAttachmentSignTargetsTx(ctx, tx, tenantId, ids)
		return err
	}); err != nil {
		g.Log().Warningf(ctx, "读取附件预览信息失败 error=%s", safelog.DiagnosticError(err))
		return nil
	}
	for index := range targets {
		targets[index].Disposition = attachmentDispositionInline
	}
	outputs, err := signAttachmentSignTargets(ctx, tenantId, targets, ResolveStorageCredentials)
	if err != nil {
		g.Log().Warningf(ctx, "生成附件预览链接失败 error=%s", safelog.DiagnosticError(err))
	}
	previews := make(map[int64]string, len(outputs))
	for id, output := range outputs {
		previews[id] = output.URL
	}
	return previews
}
