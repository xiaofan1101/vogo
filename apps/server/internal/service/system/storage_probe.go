package system

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/security/safelog"
)

// storageProbeDir 是连通性测试写入探测文件的目录，测试结束即删除探测文件。
const storageProbeDir = ".vogo-probe"

// probeStorage 写入并删除一个探测文件，确认存储目录或对象存储可写、可删。
func probeStorage(ctx context.Context, config storageConfig) error {
	content := []byte("vogo storage probe")
	key := fmt.Sprintf("%s/%d-%d.txt", storageProbeDir, config.Id, time.Now().UnixNano())
	source := attachmentUploadSource{
		name: path.Base(key), size: int64(len(content)), mimeType: "text/plain", generatedByServer: true,
		open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(content)), nil },
	}
	if config.Driver == "local" {
		return probeLocalStorage(config, key, source)
	}
	driver, err := attachmentDriverFor(config)
	if err != nil {
		return err
	}
	locator := AttachmentObjectLocator{
		Version: attachmentLocatorVersion, Driver: config.Driver, Path: key, Endpoint: config.Endpoint,
		Bucket: config.Bucket, Region: config.Region, CredentialRef: storageCredentialRef(config.Id),
	}
	object := &storedAttachmentObject{Name: source.name, Size: source.size, MimeType: source.mimeType, Driver: config.Driver, Path: key}
	if err := driver.Save(ctx, object, locator, source); err != nil {
		return storageProbeError("storage.probe_write_failed", err)
	}
	if err := deleteProbeObject(ctx, config, locator.Path); err != nil {
		return storageProbeError("storage.probe_delete_failed", err)
	}
	return nil
}

// deleteProbeObject 用被测配置自己的凭据删除探测文件，修改默认配置时测试的是尚未保存的新凭据。
func deleteProbeObject(ctx context.Context, config storageConfig, key string) error {
	creds, err := credentialsForStorage(ctx, config)
	if err != nil {
		return err
	}
	if config.Driver == "oss" {
		return executeOssDelete(ctx, config.Endpoint, config.Bucket, key, creds.AccessKey, creds.SecretKey)
	}
	return executeS3Delete(ctx, config.Endpoint, config.Bucket, config.Region, key, creds)
}

// storageConnectivityError 把探测失败整理成「连通性测试未通过：原因」。原因是能告诉调用方的报错时用它的编码和参数，
// 按请求语言翻译；内部错误只写服务端日志，提示改为「无法访问存储」。
func storageConnectivityError(ctx context.Context, err error) error {
	if !inputerror.IsClientErrorCode(gerror.Code(err).Code()) {
		g.Log().Warningf(ctx, "存储连通性测试失败 error=%s", safelog.DiagnosticError(err))
		return inputerror.Invalid("storage.connectivity_failed", i18n.Params{"reason": i18n.M("storage.unreachable")})
	}
	return inputerror.Invalid("storage.connectivity_failed", i18n.Params{"reason": safelog.PublicMessage(err, storageProbeReasonMaxRunes)})
}

// storageProbeReasonMaxRunes 是探测失败原因里原文（系统、网络或存储服务返回的、没有登记编码的文字）的最大长度。
const storageProbeReasonMaxRunes = 180

// storageResponseBodyLimit 是读取存储服务失败响应的最大字节数。
const storageResponseBodyLimit = 2048

var (
	storageErrorCodePattern    = regexp.MustCompile(`<Code>([^<]*)</Code>`)
	storageErrorMessagePattern = regexp.MustCompile(`<Message>([^<]*)</Message>`)
)

// storageResponseSummary 把存储服务的失败响应整理成一行摘要：XML 错误取「错误码: 说明」，其余原样；
// 去掉凭据和 URL 的查询串、合并空白并截断，避免把存储服务的长篇响应（AccessKeyId、桶地址等）原样带出。
func storageResponseSummary(raw []byte) string {
	text := string(raw)
	if code := storageErrorCodePattern.FindStringSubmatch(text); code != nil {
		summary := storageXMLText(code[1])
		if message := storageErrorMessagePattern.FindStringSubmatch(text); message != nil {
			summary += ": " + storageXMLText(message[1])
		}
		text = summary
	}
	return safelog.PublicText(text, storageProbeReasonMaxRunes)
}

// storageXMLText 把 XML 错误里的文本还原成原文（&quot;、&amp; 等），页面上不显示转义符。转义的单引号写成双引号：
// 脱敏规则把单引号里的内容当成可能的凭据隐藏，转义前它们本来就会显示（只是带着转义符），这样显示的内容不变、可读；
// 响应里原样的单引号照常按规则隐藏。
func storageXMLText(text string) string {
	text = strings.NewReplacer("&apos;", `"`, "&#39;", `"`, "&#x27;", `"`).Replace(text)
	return html.UnescapeString(text)
}

// storageRejectedError 把对象存储返回的失败响应转成按编码创建的内部报错（key 区分上传、删除），
// HTTP 状态码和响应摘要作为参数：连通性测试把它作为原因返回给平台管理员，业务队列只取状态码。
func storageRejectedError(key string, resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, storageResponseBodyLimit))
	return inputerror.Internal(key, i18n.Params{"status": resp.StatusCode, "detail": storageResponseSummary(raw)})
}

// storageProbeError 在失败的步骤（stepKey 是步骤的编码）后面附上原因：按编码创建的报错用它的编码和参数，按请求语言翻译；
// 系统、网络返回的原文不翻译，去掉凭据、合并成一行并截断，避免把长篇响应原样返回。
func storageProbeError(stepKey string, err error) error {
	return inputerror.Invalid("storage.probe_step_failed", i18n.Params{"step": i18n.M(stepKey), "reason": safelog.PublicMessage(err, storageProbeReasonMaxRunes)})
}

func probeLocalStorage(config storageConfig, key string, source attachmentUploadSource) error {
	root, err := canonicalAttachmentPath(config.LocalPath)
	if err != nil {
		return err
	}
	if filepath.Dir(root) == root {
		return inputerror.Invalid("storage.local_root_forbidden")
	}
	dir := filepath.Join(root, storageProbeDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return storageProbeError("storage.probe_directory_unavailable", err)
	}
	file := filepath.Join(root, filepath.FromSlash(key))
	if err := saveAttachmentSource(source, file); err != nil {
		return storageProbeError("storage.probe_write_failed", err)
	}
	if err := os.Remove(file); err != nil {
		return storageProbeError("storage.probe_delete_failed", err)
	}
	// 探测目录为空时一并删除；目录里还有其他探测文件时保留。
	_ = os.Remove(dir)
	return nil
}
