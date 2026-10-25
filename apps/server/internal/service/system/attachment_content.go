package system

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"vogo/internal/inputerror"
)

// 临时链接打开文件的方式：inline 在浏览器里预览，attachment 下载并保留原文件名。
const (
	attachmentDispositionInline   = "inline"
	attachmentDispositionDownload = "attachment"
)

// attachmentSniffBytes 是识别文件类型需要读取的开头字节数。
const attachmentSniffBytes = 512

// attachmentContentFamilies 登记常见扩展名允许的真实内容类型；未登记的扩展名不比对。
var attachmentContentFamilies = map[string][]string{
	"jpg": {"image/jpeg"}, "jpeg": {"image/jpeg"}, "png": {"image/png"}, "gif": {"image/gif"},
	"webp": {"image/webp"}, "bmp": {"image/bmp"}, "pdf": {"application/pdf"},
	"txt":  {"text/plain"},
	"zip":  {"application/zip", "application/x-zip-compressed"},
	"docx": {"application/zip"}, "xlsx": {"application/zip"}, "pptx": {"application/zip"},
}

// attachmentPreviewTypes 是可以在浏览器里直接打开的类型；SVG、HTML 等可能执行脚本，只能下载。
var attachmentPreviewTypes = []string{"image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp", "application/pdf"}

// detectAttachmentContent 按文件开头的内容识别类型，并确认与扩展名一致，避免把网页伪装成图片上传。
func detectAttachmentContent(name string, head []byte) (string, error) {
	detected := http.DetectContentType(head)
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	families, known := attachmentContentFamilies[ext]
	if !known {
		return detected, nil
	}
	mediaType, _, err := mime.ParseMediaType(detected)
	if err != nil || !slices.Contains(families, mediaType) {
		return "", inputerror.Invalid("文件内容与扩展名不符")
	}
	return detected, nil
}

func isAttachmentPreviewType(mimeType string) bool {
	mediaType, _, err := mime.ParseMediaType(mimeType)
	return err == nil && slices.Contains(attachmentPreviewTypes, mediaType)
}

// attachmentResponse 返回临时链接应使用的 Content-Disposition 与 Content-Type。
// 没有指定打开方式时不覆盖（供头像等内部签名使用）；预览只对安全类型生效，其余一律下载并保留原文件名。
func attachmentResponse(target attachmentSignTarget) (disposition, contentType string) {
	switch target.Disposition {
	case "":
		return "", ""
	case attachmentDispositionInline:
		if isAttachmentPreviewType(target.MimeType) {
			return mime.FormatMediaType(attachmentDispositionInline, map[string]string{"filename": target.Name}), target.MimeType
		}
	}
	return mime.FormatMediaType(attachmentDispositionDownload, map[string]string{"filename": target.Name}), ""
}

// attachmentResponseQuery 把响应头覆盖转换成对象存储预签名链接的 response-* 参数。
func attachmentResponseQuery(target attachmentSignTarget) url.Values {
	disposition, contentType := attachmentResponse(target)
	if disposition == "" {
		return nil
	}
	query := url.Values{"response-content-disposition": {disposition}}
	if contentType != "" {
		query.Set("response-content-type", contentType)
	}
	return query
}

// sniffAttachmentSource 读取上传文件开头识别真实类型。
func sniffAttachmentSource(source attachmentUploadSource) (string, error) {
	reader, err := source.open()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	head := make([]byte, attachmentSniffBytes)
	n, err := io.ReadFull(reader, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	return detectAttachmentContent(source.name, head[:n])
}
