package attachment

import (
	"context"
	"errors"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/antivirus"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	systemconfig "vogo/internal/service/system/config"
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

// scanUploadedSource 在写入存储之前扫描用户上传的文件。系统生成的文件（导出）和迁移复制的已有附件不扫描。
// 扫描器不可用、超时或文件超过扫描上限时拒绝上传（fail-closed）；返回的错误是给用户看的提示，原因记在服务端日志。
func (s *Service) scanUploadedSource(ctx context.Context, source AttachmentUploadSource) error {
	if source.GeneratedByServer || source.Relocating {
		return nil
	}
	scanner, err := s.uploadScanner(ctx)
	if err != nil {
		g.Log().Errorf(ctx, "上传文件病毒扫描配置无效，已拒绝上传 error=%s", safelog.DiagnosticError(err))
		return errUploadScanUnavailable
	}
	if scanner == nil {
		return nil
	}
	verdict, err := scanAttachmentSource(ctx, scanner, source)
	switch {
	case errors.Is(err, antivirus.ErrTooLarge):
		g.Log().Errorf(ctx, "上传文件超过病毒扫描大小上限，已拒绝上传 fileName=%q size=%d", sanitizeUploadFilename(source.Name), source.Size)
		return errUploadScanTooLarge
	case err != nil:
		g.Log().Errorf(ctx, "上传文件病毒扫描失败，已拒绝上传 fileName=%q size=%d error=%s", sanitizeUploadFilename(source.Name), source.Size, safelog.DiagnosticError(err))
		return errUploadScanUnavailable
	case verdict.Infected:
		requestContext := bizctx.Current(ctx)
		// 安全事件只记录文件的元数据和签名名称，不记录文件内容。
		g.Log().Warningf(ctx, "安全事件：上传文件检出病毒，已拒绝上传 tenantId=%s userId=%d fileName=%q size=%d signature=%q",
			requestContext.TenantID, requestContext.UserID, sanitizeUploadFilename(source.Name), source.Size, verdict.Signature)
		return errUploadInfected
	}
	return nil
}

func scanAttachmentSource(ctx context.Context, scanner antivirus.Scanner, source AttachmentUploadSource) (antivirus.Verdict, error) {
	reader, err := source.Open()
	if err != nil {
		return antivirus.Verdict{}, gerror.Wrap(err, "打开待扫描的上传文件失败")
	}
	defer reader.Close()
	return scanner.Scan(ctx, reader, source.Size)
}

var configSvc = systemconfig.New()
