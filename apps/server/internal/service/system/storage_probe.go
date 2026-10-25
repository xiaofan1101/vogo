package system

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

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
		return storageProbeError("写入探测文件失败", err)
	}
	if err := deleteProbeObject(ctx, config, locator.Path); err != nil {
		return storageProbeError("删除探测文件失败", err)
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

// storageConnectivityError 把探测失败整理成「连通性测试未通过：原因」。
func storageConnectivityError(ctx context.Context, err error) error {
	message, ok := inputerror.ClientMessage(err)
	if !ok {
		g.Log().Warningf(ctx, "存储连通性测试失败 error=%s", safelog.DiagnosticError(err))
		message = "无法访问存储"
	}
	return inputerror.Invalid("连通性测试未通过：" + message)
}

const storageProbeErrorMaxRunes = 200

var (
	storageErrorCodePattern    = regexp.MustCompile(`<Code>([^<]*)</Code>`)
	storageErrorMessagePattern = regexp.MustCompile(`<Message>([^<]*)</Message>`)
	storageErrorXMLPattern     = regexp.MustCompile(`(?s)<\?xml.*`)
)

// storageProbeError 把存储服务返回的 XML 错误整理成一行「错误码: 说明」，
// 多行或过长的信息会被响应层替换成通用提示，连通性测试就看不到失败原因。
func storageProbeError(action string, err error) error {
	reason := err.Error()
	if code := storageErrorCodePattern.FindStringSubmatch(reason); code != nil {
		detail := code[1]
		if message := storageErrorMessagePattern.FindStringSubmatch(reason); message != nil {
			detail += ": " + message[1]
		}
		reason = storageErrorXMLPattern.ReplaceAllString(reason, detail)
	}
	reason = strings.Join(strings.Fields(reason), " ")
	message := []rune(action + "：" + reason)
	if len(message) > storageProbeErrorMaxRunes {
		message = message[:storageProbeErrorMaxRunes]
	}
	return inputerror.Invalid(string(message))
}

func probeLocalStorage(config storageConfig, key string, source attachmentUploadSource) error {
	root, err := canonicalAttachmentPath(config.LocalPath)
	if err != nil {
		return err
	}
	if filepath.Dir(root) == root {
		return inputerror.Invalid("本地附件存储目录不能是文件系统根目录")
	}
	dir := filepath.Join(root, storageProbeDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return inputerror.Invalid("存储目录不可用：" + err.Error())
	}
	file := filepath.Join(root, filepath.FromSlash(key))
	if err := saveAttachmentSource(source, file); err != nil {
		return inputerror.Invalid("写入探测文件失败：" + err.Error())
	}
	if err := os.Remove(file); err != nil {
		return inputerror.Invalid("删除探测文件失败：" + err.Error())
	}
	// 探测目录为空时一并删除；目录里还有其他探测文件时保留。
	_ = os.Remove(dir)
	return nil
}
