package attachment

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"sync"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/antivirus"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	systemconfig "vogo/internal/service/system/config"
	systemcsvio "vogo/internal/service/system/csvio"
	"vogo/utility/tenantslots"
)

// attachmentUploadScannerFactory 返回本次上传使用的病毒扫描器；未启用扫描时返回 nil。
type attachmentUploadScannerFactory func(ctx context.Context) (antivirus.Scanner, error)

var (
	errUploadInfected        = inputerror.Invalid("upload.infected")
	errUploadScanTooLarge    = inputerror.Invalid("upload.scan_too_large")
	errUploadScanUnavailable = inputerror.New(gcode.CodeServerBusy.Code(), "upload.scan_unavailable")
)

// configuredUploadScanner 按系统配置里的病毒扫描设置（平台级）创建 clamd 扫描器；每次上传时读取，改了立即生效。
func configuredUploadScanner(ctx context.Context) (antivirus.Scanner, error) {
	config, err := configSvc.AntivirusConfig(ctx)
	if err != nil || !config.Enabled {
		return nil, err
	}
	client, err := antivirus.NewClamd(config)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// 单节点最多同时扫描 8 份文件，每租户 4 份，对应管理端批量上传的并发数。
// 名额不足立即拒绝，避免请求在进程内排队并占用存储连接。
var uploadScanSlots = tenantslots.New(8, 4)

// OpenScannedImport 按表单解析出的实际文件大小校验，不能把请求体预留的表单余量用来扩大文件上限。
// 只有扫描通过后才从头交给 CSV 解析器。调用方关闭返回的文件。
func (s *Service) OpenScannedImport(ctx context.Context, file *multipart.FileHeader) (io.ReadCloser, error) {
	limit := min(s.configSvc.RequestBodyLimits(ctx).UploadBytes, systemcsvio.MaxCSVImportBytes)
	if file.Size > limit {
		return nil, inputerror.New(consts.CodeBodyTooLarge, "validation.body_too_large", i18n.Params{"max": limit >> 20})
	}
	source := multipartFileUploadSource(file)
	if err := s.scanUploadedSource(ctx, source); err != nil {
		return nil, err
	}
	return source.Open()
}

// scanUploadedSource 在写入存储之前扫描用户上传的文件。系统生成的文件（导出）和迁移复制的已有附件不扫描。
// 扫描器不可用、超时或文件超过扫描上限时拒绝上传（fail-closed）；返回的错误是给用户看的提示，原因记在服务端日志。
func (s *Service) scanUploadedSource(ctx context.Context, source AttachmentUploadSource) error {
	if source.GeneratedByServer || source.Relocating {
		return nil
	}
	return s.scanFile(ctx, source.Name, source.Size, func(context.Context) (io.ReadCloser, error) {
		return source.Open()
	})
}

func (s *Service) scanFile(ctx context.Context, name string, size int64, open func(context.Context) (io.ReadCloser, error)) error {
	scanner, err := s.uploadScanner(ctx)
	if err != nil {
		g.Log().Errorf(ctx, "上传文件病毒扫描配置无效，已拒绝上传 error=%s", safelog.DiagnosticError(err))
		return errUploadScanUnavailable
	}
	if scanner == nil {
		return nil
	}
	release, err := uploadScanSlots.Acquire(bizctx.TenantIDOrDefault(ctx), "")
	if err != nil {
		return inputerror.New(consts.CodeTooManyRequests, "access.too_many_requests")
	}
	defer release()
	verdict, err := scanAttachmentSource(ctx, scanner, size, open)
	switch {
	case errors.Is(err, antivirus.ErrTooLarge):
		g.Log().Errorf(ctx, "上传文件超过病毒扫描大小上限，已拒绝上传 fileName=%q size=%d", sanitizeUploadFilename(name), size)
		return errUploadScanTooLarge
	case err != nil:
		g.Log().Errorf(ctx, "上传文件病毒扫描失败，已拒绝上传 fileName=%q size=%d error=%s", sanitizeUploadFilename(name), size, safelog.DiagnosticError(err))
		return errUploadScanUnavailable
	case verdict.Infected:
		requestContext := bizctx.Current(ctx)
		// 安全事件只记录文件的元数据和签名名称，不记录文件内容。
		g.Log().Warningf(ctx, "安全事件：上传文件检出病毒，已拒绝上传 tenantId=%s userId=%d fileName=%q size=%d signature=%q",
			requestContext.TenantID, requestContext.UserID, sanitizeUploadFilename(name), size, verdict.Signature)
		return errUploadInfected
	}
	return nil
}

// 扫描时限从打开来源开始。取消时同时关闭输入流，打断正在等待对象正文的读取。
func scanAttachmentSource(ctx context.Context, scanner antivirus.Scanner, size int64, open func(context.Context) (io.ReadCloser, error)) (antivirus.Verdict, error) {
	ctx, cancel := context.WithTimeout(ctx, scanner.Timeout())
	defer cancel()
	reader, err := open(ctx)
	if err != nil {
		return antivirus.Verdict{}, gerror.Wrap(err, "打开待扫描的上传文件失败")
	}
	closeSource := sync.OnceFunc(func() { _ = reader.Close() })
	defer closeSource()
	stop := context.AfterFunc(ctx, closeSource)
	defer stop()
	// 只多读一个字节就能发现远端响应长于元数据。登记前也要确认扫描器确实消费了完整内容。
	input := &io.LimitedReader{R: reader, N: size + 1}
	verdict, err := scanner.Scan(ctx, input, size)
	if err != nil {
		return antivirus.Verdict{}, err
	}
	if err := ctx.Err(); err != nil {
		return antivirus.Verdict{}, err
	}
	if input.N != 1 {
		return antivirus.Verdict{}, gerror.Wrap(antivirus.ErrUnavailable, "扫描内容长度与附件大小不一致")
	}
	return verdict, nil
}

var configSvc = systemconfig.New()
