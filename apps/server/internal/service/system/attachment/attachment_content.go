package attachment

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"vogo/internal/library/inputerror"
)

// 临时链接打开文件的方式：inline 在浏览器里预览，attachment 下载并保留原文件名。
const (
	attachmentDispositionInline   = "inline"
	AttachmentDispositionDownload = "attachment"
)

// AttachmentDownloadContentType 是不能在浏览器里直接打开的文件对外使用的类型，浏览器只会下载，不按网页或脚本渲染。
const AttachmentDownloadContentType = "application/octet-stream"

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
		return "", inputerror.Invalid("upload.content_mismatch")
	}
	return detected, nil
}

func isAttachmentPreviewType(mimeType string) bool {
	mediaType, _, err := mime.ParseMediaType(mimeType)
	return err == nil && slices.Contains(attachmentPreviewTypes, mediaType)
}

// normalizeAttachmentDisposition 只有明确要求 inline 才预览；空值和未知值一律按下载处理。
func normalizeAttachmentDisposition(disposition string) string {
	if disposition == attachmentDispositionInline {
		return attachmentDispositionInline
	}
	return AttachmentDispositionDownload
}

// attachmentServedContentType 返回对外提供文件（临时链接响应、写入对象存储）使用的类型：
// 只有可预览的安全类型保留原类型，其余一律 application/octet-stream，不让浏览器按网页或脚本渲染。
func attachmentServedContentType(mimeType string) string {
	if isAttachmentPreviewType(mimeType) {
		return mimeType
	}
	return AttachmentDownloadContentType
}

// attachmentResponse 返回临时链接应使用的 Content-Disposition 与 Content-Type，两者总是给出。
// 只有明确要求预览的安全类型内联打开；其余（包括头像等没有指定打开方式的内部签名）一律下载并保留原文件名。
func attachmentResponse(target AttachmentSignTarget) (disposition, contentType string) {
	contentType = attachmentServedContentType(target.MimeType)
	if normalizeAttachmentDisposition(target.Disposition) == attachmentDispositionInline && isAttachmentPreviewType(target.MimeType) {
		return mime.FormatMediaType(attachmentDispositionInline, map[string]string{"filename": target.Name}), contentType
	}
	return mime.FormatMediaType(AttachmentDispositionDownload, map[string]string{"filename": target.Name}), contentType
}

// attachmentResponseQuery 把响应头覆盖转换成对象存储预签名链接的 response-* 参数；
// 总是同时覆盖 Content-Disposition 和 Content-Type，不依赖对象上传时登记的类型。
func attachmentResponseQuery(target AttachmentSignTarget) url.Values {
	disposition, contentType := attachmentResponse(target)
	return url.Values{"response-content-disposition": {disposition}, "response-content-type": {contentType}}
}

// sniffAttachmentSource 读取上传文件开头识别真实类型。
func sniffAttachmentSource(source AttachmentUploadSource) (string, error) {
	reader, err := source.Open()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	head := make([]byte, attachmentSniffBytes)
	n, err := io.ReadFull(reader, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	return detectAttachmentContent(source.Name, head[:n])
}
